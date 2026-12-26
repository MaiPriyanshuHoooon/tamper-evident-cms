// Package partial keeps files that are on their way in parts (F5.20, ADR-050). They are not evidence: they are in a
// folder of their own, can be removed at any time, and no address reads them. A file leaves it only through the
// write-once store, once it is complete and its fingerprint is checked.
//
// Each upload is two files, named by the upload's ID: <id>.json says whose it is and how much has arrived, and
// <id>.part holds the bytes. The ID is worked out from the officer, the case and the file, so no name from a
// browser is ever a path.
//
// limit: the locks and the counts are of one process; one cms-server serves one folder.
package partial

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// PartSize is the size of every part but the last.
	PartSize = 8 << 20
	// MaxPerUser is how many unfinished uploads one officer may have, MaxPerOfficer how large they may be together
	// (two of the largest files, so that one officer cannot take the room of all), MaxTotal how large all uploads
	// of all officers may be, each by the stated sizes. MaxAge after its last part an upload is removed; one of which nothing has
	// arrived already after EmptyAge, as it takes room from everybody by a stated size alone.
	// limit: fixed ceilings; raise them here if the laboratory needs more.
	MaxPerUser    = 5
	MaxPerOfficer = 40 << 30
	MaxTotal      = 100 << 30
	MaxAge        = 24 * time.Hour
	EmptyAge      = time.Hour
)

var (
	ErrGone   = errors.New("partial: there is no such upload")
	ErrBusy   = errors.New("partial: the upload is in use")
	ErrOffset = errors.New("partial: the part does not start where the upload stands")
	ErrShort  = errors.New("partial: the part is shorter than it must be")
	ErrLong   = errors.New("partial: the part is longer than it may be")
	ErrMany   = errors.New("partial: the officer has too many unfinished uploads")
	ErrFull   = errors.New("partial: the unfinished uploads are too large together")
	ErrLarge  = errors.New("partial: the officer's unfinished uploads are too large together")
)

// Info says which upload it is. SHA256 is what the officer's side states; the store proves it at the end.
type Info struct {
	User   string `json:"user"`
	Case   string `json:"case"` // the case or draft of the page; "" for a case not yet saved
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Type   string `json:"type"`
}

// ID is the name of the upload: the same officer, case and file give the same one. A draft is left out, so that
// saving a new case as a draft does not begin its file again. No hold is passed by this: a draft is never on hold,
// and the reference of a case holds a "/", which the name of a draft never does.
func (i Info) ID() string {
	ref := i.Case
	if len(ref) == 32 && strings.Trim(ref, "0123456789abcdef") == "" { // a draft (ledger.NewID)
		ref = ""
	}
	b, _ := json.Marshal([]any{i.User, ref, i.Name, i.Size, i.SHA256}) // strings and a number always marshal
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Upload is an unfinished upload. Received bytes of it are safe on disk.
type Upload struct {
	Info
	Received int64     `json:"received"`
	Touched  time.Time `json:"touched"`
}

// Store is the folder of unfinished uploads. It is made when first needed, for its owner only.
type Store struct {
	Dir string

	mu   sync.Mutex // guards busy, and the counts while an upload is started or removed
	busy map[string]bool
}

func (s *Store) meta(id string) string { return filepath.Join(s.Dir, id+".json") }

// data is where the bytes of the upload are.
func (s *Store) data(id string) string { return filepath.Join(s.Dir, id+".part") }

// Usable reports why the folder cannot be written, or, while there is none yet, why it cannot be made. It leaves
// nothing behind.
func (s *Store) Usable() error {
	dir := s.Dir
	for _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) && dir != filepath.Dir(dir); _, err = os.Stat(dir) {
		dir = filepath.Dir(dir) // Start makes what is missing
	}
	f, err := os.CreateTemp(dir, ".usable-*")
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

// Lock takes the upload for one request at a time. A second one gets ErrBusy at once.
func (s *Store) Lock(id string) (unlock func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lock(id)
}

func (s *Store) lock(id string) (func(), error) {
	if s.busy[id] {
		return nil, ErrBusy
	}
	if s.busy == nil {
		s.busy = map[string]bool{}
	}
	s.busy[id] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, id)
	}, nil
}

// Get reads an upload. An ID that is none is ErrGone, so nothing but an ID ever becomes a path.
func (s *Store) Get(id string) (Upload, error) {
	var u Upload
	if len(id) != 2*sha256.Size || strings.Trim(id, "0123456789abcdef") != "" {
		return u, ErrGone
	}
	b, err := os.ReadFile(s.meta(id))
	if errors.Is(err, os.ErrNotExist) {
		return u, ErrGone
	}
	if err != nil {
		return u, err
	}
	if err := json.Unmarshal(b, &u); err != nil {
		return u, fmt.Errorf("partial: %s: %w", id, err)
	}
	// Bytes that are no longer there are asked for again.
	if fi, err := os.Stat(s.data(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return u, err
	} else if err != nil || fi.Size() < u.Received {
		u.Received = 0
	}
	return u, nil
}

// put writes what is known of an upload, so that a crash leaves the old words or the new.
func (s *Store) put(u Upload) error {
	b, err := json.Marshal(u)
	if err != nil {
		return err
	}
	tmp := s.meta(u.ID()) + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return os.Rename(tmp, s.meta(u.ID()))
}

// Start begins the upload, or finds it where it stopped. Old uploads are removed first.
func (s *Store) Start(info Info, now time.Time) (Upload, error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return Upload{}, err
	}
	if err := s.Sweep(now); err != nil {
		return Upload{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := info.ID()
	if s.busy[id] {
		return Upload{}, ErrBusy
	}
	u, err := s.Get(id)
	switch {
	case errors.Is(err, ErrGone):
		if err := s.room(info); err != nil {
			return Upload{}, err
		}
		u = Upload{Info: info}
	case err != nil:
		return Upload{}, err
	}
	u.Case, u.Type, u.Touched = info.Case, info.Type, now.UTC()
	return u, s.put(u)
}

// room refuses one upload too many. s.mu is held.
func (s *Store) room(info Info) error {
	ids, err := s.ids()
	if err != nil {
		return err
	}
	own, ownSize, total := 0, info.Size, info.Size
	for _, id := range ids {
		u, err := s.Get(id)
		if errors.Is(err, ErrGone) {
			continue // finished just now
		}
		if err != nil {
			return err
		}
		if u.User == info.User {
			own++
			ownSize += u.Size
		}
		total += u.Size
	}
	switch {
	case own >= MaxPerUser:
		return ErrMany
	case ownSize > MaxPerOfficer:
		return ErrLarge
	case total > MaxTotal:
		return ErrFull
	}
	return nil
}

func (s *Store) ids() ([]string, error) {
	names, err := filepath.Glob(filepath.Join(s.Dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for i, n := range names {
		names[i] = strings.TrimSuffix(filepath.Base(n), ".json")
	}
	return names, nil
}

// Append adds the part that starts at offset. The caller holds the lock of the upload. It returns the upload with the
// part counted only when all of it is on disk; of a part that is refused or cut off nothing counts.
func (s *Store) Append(u Upload, offset int64, part io.Reader, now time.Time) (Upload, error) {
	if offset != u.Received || offset >= u.Size {
		return u, ErrOffset
	}
	f, err := os.OpenFile(s.data(u.ID()), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return u, err
	}
	defer f.Close()
	// What a cut part or a crash left behind the last whole part goes.
	if fi, err := f.Stat(); err != nil {
		return u, err
	} else if fi.Size() != offset {
		if err := f.Truncate(offset); err != nil {
			return u, err
		}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return u, err
	}
	want := min(int64(PartSize), u.Size-offset)
	n, err := io.Copy(f, io.LimitReader(part, want))
	switch {
	case err != nil:
	case n < want:
		err = ErrShort
	default:
		if more, rerr := io.ReadFull(part, make([]byte, 1)); more > 0 {
			err = ErrLong
		} else if rerr != io.EOF {
			err = rerr
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		// Gives the room back; the next part cuts it off in any case.
		return u, errors.Join(err, f.Truncate(offset))
	}
	u.Received, u.Touched = offset+want, now.UTC()
	return u, s.put(u)
}

// Open gives the bytes of a complete upload, for the store of evidence files. The caller closes it.
func (s *Store) Open(u Upload) (*os.File, error) { return os.Open(s.data(u.ID())) }

// Remove deletes the upload. The words go last, so that no bytes stay that nothing knows of.
func (s *Store) Remove(id string) error {
	for _, p := range []string{s.data(id), s.meta(id)} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Sweep removes the uploads that no part has reached for MaxAge, or for EmptyAge when nothing has arrived. One that is in use stays.
func (s *Store) Sweep(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.ids()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if s.busy[id] {
			continue
		}
		u, err := s.Get(id)
		var unreadable *json.SyntaxError
		switch {
		case errors.Is(err, ErrGone):
			continue // finished just now
		case errors.As(err, &unreadable):
			// Left by a fault of the disk. It would stop every new upload; the officer sends the file again.
			slog.Warn("partial: an unfinished upload cannot be read and is removed", "id", id)
		case err != nil:
			return err
		}
		age := MaxAge
		if u.Received == 0 {
			age = EmptyAge
		}
		if now.Sub(u.Touched) >= age {
			if err := s.Remove(id); err != nil {
				return err
			}
		}
	}
	return nil
}
