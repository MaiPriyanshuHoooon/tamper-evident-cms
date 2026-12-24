package storage

// The second write-once store (NFR-AVL-02): the nightly copy of the evidence files, and putting one lost file
// back. Nothing here replaces or removes a file; only an erasure removes one (erase.go).
//
// limit: a copy is read back through the operating system, which may answer from its memory and not from the
// disk of the second store. The Auditor's own reading of the second store is the later check.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// CheckSecond refuses a second store that is not there, or that is the storage itself, a folder inside it or a
// folder around it. A folder that is not there is not made: it can be a store that is not mounted.
func CheckSecond(dir, second string) error {
	var path [2]string
	var info [2]os.FileInfo
	for i, p := range []string{dir, second} {
		fi, err := os.Stat(p)
		if err != nil || !fi.IsDir() {
			return fmt.Errorf("storage: the folder %q is not there", p)
		}
		if p, err = filepath.EvalSymlinks(p); err != nil {
			return err
		}
		if path[i], err = filepath.Abs(p); err != nil {
			return err
		}
		info[i] = fi
	}
	within := func(a, b string) bool {
		rel, err := filepath.Rel(a, b)
		return err == nil && filepath.IsLocal(rel)
	}
	if os.SameFile(info[0], info[1]) || within(path[0], path[1]) || within(path[1], path[0]) {
		return fmt.Errorf("storage: the second store %q must be another folder than the storage, not inside it or around it", second)
	}
	return nil
}

// Copied is what one run of CopyTo gave.
type Copied struct {
	Files  int // in the table files
	New    int // copied by this run
	Faults int // files that are not in both stores as the record says
	// Erased is the files left out: an erasure set out to remove them, and neither store has them.
	//
	// limit: a file that was erased, taken in again for a new case and then lost from both stores is counted here
	// too. The Auditor's check of the files names it.
	Erased int
}

// CopyTo copies to the folder second each file of the table files that it does not have. One bad file does not
// stop the others: fault is told of each. The error is for a run that could not go through the list.
func (s *Store) CopyTo(ctx context.Context, second string, fault func(sha string, err error)) (Copied, error) {
	var out Copied
	if err := CheckSecond(s.Dir, second); err != nil {
		return out, err
	}
	if _, err := os.Lstat(filepath.Join(s.Dir, MarkName)); err == nil {
		if err := writeMark(second); err != nil {
			return out, err
		}
	}
	erased, err := s.Erased(ctx)
	if err != nil {
		return out, fmt.Errorf("storage: read the list of erased files: %w", err)
	}
	// The list is read whole, so that no transaction is open while files are copied.
	files, err := s.list(ctx)
	if err != nil {
		return out, fmt.Errorf("storage: read the list of files: %w", err)
	}
	out.Files = len(files)
	pace := NewPace(ctx)
	for _, f := range files {
		if erased[f.SHA256] && s.gone(f.SHA256, second) {
			out.Erased++
			continue
		}
		copied, err := s.copyOne(pace, f, second)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if err != nil {
			out.Faults++
			fault(hex.EncodeToString(f.SHA256[:]), err)
		} else if copied {
			out.New++
		}
	}
	return out, nil
}

func (s *Store) list(ctx context.Context) (files []File, err error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT sha256, size FROM files ORDER BY stored_at, sha256`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f File
		var sha []byte
		if err := rows.Scan(&sha, &f.Size); err != nil {
			return nil, err
		}
		if len(sha) != len(f.SHA256) {
			return nil, errors.New("a fingerprint of the wrong length")
		}
		copy(f.SHA256[:], sha)
		files = append(files, f)
	}
	return files, rows.Err()
}

// gone reports that neither store has anything under the name of sha.
func (s *Store) gone(sha [32]byte, second string) bool {
	for _, p := range []string{s.pathOf(sha), filepath.Join(second, hex.EncodeToString(sha[:]))} {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	return true
}

// copyOne sees to it that one file is in both stores, by name and size, and copies it when the second has none.
func (s *Store) copyOne(pace *Pace, f File, second string) (copied bool, err error) {
	name := hex.EncodeToString(f.SHA256[:])
	source := sameSize(s.pathOf(f.SHA256), f.Size)
	if source != nil {
		source = fmt.Errorf("in the storage: %w", source)
	}
	switch there := sameSize(filepath.Join(second, name), f.Size); {
	case there == nil:
		return false, source
	case !errors.Is(there, fs.ErrNotExist):
		return false, errors.Join(source, fmt.Errorf("in the second store, where it is not replaced: %w", there))
	}
	if source != nil {
		return false, source
	}
	if err := copyChecked(pace, s.pathOf(f.SHA256), second, f.SHA256); err != nil {
		return false, fmt.Errorf("not copied: %w", err)
	}
	return true, nil
}

func sameSize(path string, size int64) error {
	fi, err := os.Lstat(path)
	switch {
	case err != nil:
		return err
	case !fi.Mode().IsRegular():
		return errors.New("not a file")
	case fi.Size() != size:
		return fmt.Errorf("%d bytes, and the record says %d", fi.Size(), size)
	}
	return nil
}

// Restore puts one file that is missing from dir back from the second store, after checking it against its
// fingerprint. It never replaces a file.
func Restore(ctx context.Context, second, dir string, sha [32]byte) error {
	if err := CheckSecond(dir, second); err != nil {
		return err
	}
	s := &Store{Dir: dir}
	if _, err := os.Lstat(s.pathOf(sha)); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("storage: the file is in the storage, or cannot be looked at: it is never replaced")
	}
	return copyChecked(NewPace(ctx), filepath.Join(second, hex.EncodeToString(sha[:])), dir, sha)
}

// copyChecked writes the file at from into dir under its fingerprint sha, read-only. It takes the name only after
// the source and what was written have both been found to have that fingerprint, and it replaces nothing.
func copyChecked(pace *Pace, from, dir string, sha [32]byte) error {
	fi, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() { // opening a pipe would wait for ever
		return fmt.Errorf("%s is not a file", from)
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(dir, ".copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	h := sha256.New()
	if _, err := io.Copy(tmp, io.TeeReader(pace.Reader(src), h)); err != nil {
		return err
	}
	if [32]byte(h.Sum(nil)) != sha {
		return fmt.Errorf("%w: what %s holds has changed", ErrMismatch, from)
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Chmod(0o444); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	back, err := os.Open(tmp.Name())
	if err != nil {
		return err
	}
	defer back.Close()
	h.Reset()
	if _, err := io.Copy(h, pace.Reader(back)); err != nil {
		return err
	}
	if [32]byte(h.Sum(nil)) != sha {
		return fmt.Errorf("%w: what was written to %s reads back differently", ErrMismatch, dir)
	}
	// os.Link fails if the name is taken, so nothing is replaced.
	if err := os.Link(tmp.Name(), filepath.Join(dir, hex.EncodeToString(sha[:]))); err != nil {
		return err
	}
	return syncDir(dir)
}
