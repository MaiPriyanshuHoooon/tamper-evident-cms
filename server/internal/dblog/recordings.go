package dblog

// The copy of the access gateway's recordings (FR-GW-01, ADR-038). sudo writes one folder for each session,
// NN/NN/NN/, and only adds to the files in it. Every new byte is sent to the Auditor server, which keeps it;
// this side judges nothing but what happened to the files here.

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
)

// RecordingFiles are the files of one session, as sudo names them.
var RecordingFiles = []string{"log", "log.json", "timing", "ttyin", "ttyout", "stdin", "stdout", "stderr"}

// Recording is the body of POST /gateway. An empty one says only that the sender runs.
type Recording struct {
	Parts   []Part   `json:"parts,omitempty"`
	Reports []string `json:"reports,omitempty"` // what is wrong with the files on the gateway
}

// Part is bytes of one file of one session, from Offset on. A session is named by the time it began and its
// number: "<seconds>-<NNNNNN>". So a number that is used again names another session.
type Part struct {
	Session string `json:"session"`
	File    string `json:"file,omitempty"`
	Offset  int64  `json:"offset,omitempty"`
	Data    []byte `json:"data,omitempty"`
	Ended   bool   `json:"ended,omitempty"` // in place of a file: the recorder has closed the session
}

// The bytes of a file sent in one request.
const partSize = 1 << 20

// errUnreadable marks a fault in the files of one recording. The other recordings are still sent.
var errUnreadable = errors.New("dblog: a recording cannot be read")

func unreadable(err error) error { return fmt.Errorf("%w: %w", errUnreadable, err) }

var sessionDir = regexp.MustCompile(`^[0-9A-Z]{2}/[0-9A-Z]{2}/[0-9A-Z]{2}$`)

// Recorder sends one folder of recordings to one Auditor.
type Recorder struct {
	dir, placeFile, url string
	client              *http.Client
	sessions            map[string]*session // by the folder of the session
}

type session struct {
	Name  string            `json:"name"`
	Done  bool              `json:"done"` // ended, and all of it stored by the Auditor
	Files map[string]*place `json:"files"`
}

// NewRecorder returns a Recorder for sudo's folder ioDir; the other arguments are those of New.
func NewRecorder(ioDir, placeFile, auditorURL string, tlsCfg *tls.Config) (*Recorder, error) {
	client, address, err := toAuditor(auditorURL, "gateway", tlsCfg)
	if err != nil {
		return nil, err
	}
	r := &Recorder{dir: ioDir, placeFile: placeFile, url: address, client: client, sessions: map[string]*session{}}
	// Without a stored place everything is sent again; the Auditor keeps each byte once.
	if err := load(placeFile, &r.sessions); err != nil {
		return nil, err
	}
	return r, nil
}

// Forward sends everything new, and posts also when there is nothing: the Auditor takes silence as a fault.
// The place moves only past what the Auditor has stored. A recording that cannot be read is reported to the
// Auditor by name and returned as an error, after all the others have been sent.
func (r *Recorder) Forward(ctx context.Context) error {
	var dirs []string
	all, err := filepath.Glob(filepath.Join(r.dir, "??", "??", "??"))
	if err != nil {
		return fmt.Errorf("dblog: %w", err)
	}
	for _, path := range all {
		rel, err := filepath.Rel(r.dir, path)
		if err != nil {
			return fmt.Errorf("dblog: %w", err)
		}
		if sessionDir.MatchString(filepath.ToSlash(rel)) {
			dirs = append(dirs, filepath.ToSlash(rel))
		}
	}
	// Glob passes over a folder that cannot be read, which would look like a gateway with no recordings.
	if _, err := os.ReadDir(r.dir); err != nil {
		return fmt.Errorf("dblog: %w", err)
	}
	var gone Recording
	for _, dir := range slices.Sorted(maps.Keys(r.sessions)) {
		if _, there := slices.BinarySearch(dirs, dir); !there {
			if s := r.sessions[dir]; !s.Done {
				gone.Reports = append(gone.Reports,
					fmt.Sprintf("the recording %s was removed before it ended", s.Name))
			}
		}
	}
	if err := r.send(ctx, gone); err != nil {
		return err
	}
	maps.DeleteFunc(r.sessions, func(dir string, _ *session) bool {
		_, there := slices.BinarySearch(dirs, dir)
		return !there
	})
	// limit: every folder is looked at in every pass. Clear finished ones away when they are many.
	var faults []error
	for _, dir := range dirs {
		err := r.session(ctx, dir)
		if errors.Is(err, errUnreadable) {
			faults = append(faults, fmt.Errorf("the folder %s: %w", dir, err))
			name := "in the folder " + dir // its log, which names it, was never read
			if s := r.sessions[dir]; s != nil {
				name = s.Name
			}
			// The same words in every pass: the Auditor alerts them once.
			err = r.send(ctx, Recording{Reports: []string{fmt.Sprintf("the recording %s cannot be read", name)}})
		}
		if err != nil {
			return errors.Join(append(faults, err)...)
		}
	}
	return errors.Join(append(faults, save(r.placeFile, r.sessions))...)
}

// session sends what is new of one session.
func (r *Recorder) session(ctx context.Context, dir string) error {
	path := filepath.Join(r.dir, dir)
	s := r.sessions[dir]
	name, err := sessionName(path, dir)
	if err != nil {
		return err
	}
	if name == "" {
		if s == nil || s.Done {
			return nil // a session that sudo is only now making, or a finished one cleared of its files
		}
		name = s.Name // its log file is gone or emptied, which is reported below
	}
	// The same folder with another start is another session: the numbering was set back.
	if s == nil || s.Name != name {
		s = &session{Name: name, Files: map[string]*place{}}
		r.sessions[dir] = s
	}
	if s.Done {
		return nil
	}
	// Asked before the files are read: what is read afterwards is then the whole of an ended session.
	// sudo takes the write permission from the timing file when it closes a session.
	timing, err := os.Stat(filepath.Join(path, "timing"))
	ended := err == nil && timing.Mode().Perm()&0o222 == 0
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return unreadable(err)
	}
	for _, file := range RecordingFiles {
		if err := r.file(ctx, s, path, file); err != nil {
			return err
		}
	}
	if ended {
		if err := r.send(ctx, Recording{Parts: []Part{{Session: s.Name, Ended: true}}}); err != nil {
			return err
		}
		s.Done = true
		return save(r.placeFile, r.sessions)
	}
	return nil
}

// sessionName reads the time the session began from its log file, which begins "<seconds>:".
func sessionName(path, dir string) (string, error) {
	number := dir[0:2] + dir[3:5] + dir[6:8]
	f, err := os.Open(filepath.Join(path, "log"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", unreadable(err)
	}
	defer f.Close()
	head := make([]byte, 20)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", unreadable(err)
	}
	stamp, _, found := bytes.Cut(head[:n], []byte(":"))
	if !found {
		return "", nil
	}
	seconds, err := strconv.ParseUint(string(stamp), 10, 40)
	if err != nil {
		seconds = 0 // not as sudo writes it: the recording is still sent
	}
	return strconv.FormatUint(seconds, 10) + "-" + number, nil
}

// file sends what is new in one file of a session.
func (r *Recorder) file(ctx context.Context, s *session, path, name string) error {
	p := s.Files[name]
	f, err := os.Open(filepath.Join(path, name))
	if errors.Is(err, fs.ErrNotExist) {
		if p == nil {
			return nil
		}
		delete(s.Files, name)
		return r.send(ctx, Recording{Reports: []string{
			fmt.Sprintf("the file %s of the recording %s was removed before it ended", name, s.Name)}})
	}
	if err != nil {
		return unreadable(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return unreadable(err)
	}
	size := info.Size()
	if p == nil {
		p = &place{}
		s.Files[name] = p
	}
	if p.Offset > 0 {
		same := size >= p.Offset
		if same {
			sum, err := tail(f, p.Offset)
			if err != nil {
				return unreadable(err)
			}
			same = bytes.Equal(sum, p.Tail)
		}
		if !same {
			if err := r.send(ctx, Recording{Reports: []string{fmt.Sprintf(
				"the file %s of the recording %s was cut short or replaced after byte %d", name, s.Name, p.Offset)}}); err != nil {
				return err
			}
			*p = place{} // sent again from the start; the Auditor keeps what it has
		}
	}
	data := make([]byte, partSize)
	for p.Offset < size {
		n, err := f.ReadAt(data[:min(partSize, size-p.Offset)], p.Offset)
		if n == 0 {
			return unreadable(fmt.Errorf("read %s of %s: %w", name, s.Name, err))
		}
		if err := r.send(ctx, Recording{Parts: []Part{{Session: s.Name, File: name, Offset: p.Offset, Data: data[:n]}}}); err != nil {
			return err
		}
		sum, err := tail(f, p.Offset+int64(n))
		if err != nil {
			return unreadable(err)
		}
		*p = place{Offset: p.Offset + int64(n), Tail: sum}
		if err := save(r.placeFile, r.sessions); err != nil {
			return err
		}
	}
	return nil
}

func (r *Recorder) send(ctx context.Context, m Recording) error {
	body, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("dblog: %w", err)
	}
	return post(ctx, r.client, r.url, "application/json", body)
}
