// Package storage keeps evidence files on disk, named by their SHA-256, and
// records each in the add-only files table (FR-ITEM-03, NFR-PERF-03).
//
// limit: the application refuses to replace a stored file, but true
// write-once storage is the NAS (ADR-012 row 4). The 10 GB streaming test of
// NFR-PERF-03 is run by hand before a release; make test uses 256 MiB.
package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"time"
)

var (
	ErrTooLarge = errors.New("storage: file larger than the allowed size")
	ErrType     = errors.New("storage: media type not allowed")
	ErrNotFound = errors.New("storage: file not found")
	ErrMismatch = errors.New("storage: stored file does not match its fingerprint")
)

// noType is the media type of a file of which no type is stated.
const noType = "application/octet-stream"

// allowedTypes lists the media types accepted for evidence.
var allowedTypes = map[string]bool{
	"application/pdf": true,
	"image/jpeg":      true,
	"image/png":       true,
	noType:            true,
}

// Allowed reports whether mediaType is accepted for evidence.
func Allowed(mediaType string) bool { return allowedTypes[mediaType] }

// MarkName is the file that says that a folder is a store of evidence files. The Auditor asks for it when the
// folder holds none of the files that the records name: without it the folder is a disk that is not mounted.
const MarkName = ".cms-evidence-store"

// Mark writes the mark while the store has never held a file, which is when it is made. Later it writes nothing:
// an empty folder that stands where the files were must not look like the store.
func (s *Store) Mark(ctx context.Context) error {
	var held bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files)`).Scan(&held); err != nil {
		return fmt.Errorf("storage: mark the store: %w", err)
	}
	if held {
		return nil
	}
	return writeMark(s.Dir)
}

// writeMark puts the mark into dir, unless it is there.
func writeMark(dir string) error {
	f, err := os.OpenFile(filepath.Join(dir, MarkName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err == nil {
		_, err = f.WriteString("A store of evidence files of the case management system. Do not remove this file.\n")
		err = errors.Join(err, f.Sync(), f.Close())
	}
	if err == nil {
		err = syncDir(dir)
	}
	if err != nil {
		return fmt.Errorf("storage: mark the store: %w", err)
	}
	return nil
}

// File is one stored evidence file.
type File struct {
	SHA256    [32]byte
	Alg       string
	Size      int64
	MediaType string
	Path      string // relative to Store.Dir: the hex fingerprint
	StoredAt  time.Time
}

// Store writes files under Dir and records them through DB.
type Store struct {
	Dir string
	DB  *sql.DB
}

const insertFile = `INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
	VALUES ($1, 'SHA-256', $2, $3, $4, $5) ON CONFLICT (sha256) DO NOTHING`

const selectFile = `SELECT alg, size, media_type, path, stored_at FROM files WHERE sha256 = $1`

// Put streams r to disk, hashing as it goes. It never replaces a stored file.
func (s *Store) Put(ctx context.Context, r io.Reader, mediaType string, maxSize int64, now time.Time) (File, error) {
	if !Allowed(mediaType) {
		return File{}, ErrType
	}
	tmp, err := os.CreateTemp(s.Dir, ".put-*")
	if err != nil {
		return File{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, maxSize+1))
	if err != nil {
		return File{}, err
	}
	if n > maxSize {
		return File{}, ErrTooLarge
	}
	if err := tmp.Sync(); err != nil {
		return File{}, err
	}
	if err := tmp.Chmod(0o444); err != nil {
		return File{}, err
	}
	var sum [32]byte
	h.Sum(sum[:0])
	name := hex.EncodeToString(sum[:])
	target := filepath.Join(s.Dir, name)

	// os.Link fails if the target exists, so a stored file is never replaced.
	if err := os.Link(tmp.Name(), target); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return File{}, err
		}
		if err := s.check(ctx, target, sum); err != nil {
			return File{}, err
		}
	}
	if err := syncDir(s.Dir); err != nil {
		return File{}, err
	}
	f := File{SHA256: sum, Alg: "SHA-256", Size: n, MediaType: mediaType, Path: name, StoredAt: now.UTC()}
	if _, err := s.DB.ExecContext(ctx, insertFile, sum[:], f.Size, f.MediaType, f.Path, f.StoredAt); err != nil {
		return File{}, err
	}
	got, err := s.row(ctx, sum)
	if err != nil {
		return File{}, err
	}
	// An older row for the same fingerprint stays (add-only); it must say what this call wrote. A type of
	// application/octet-stream on either side states no type: the signing program sends none, and put-back reads
	// the type from the file. The fingerprint has proved the content.
	otherType := got.MediaType != f.MediaType && got.MediaType != noType && f.MediaType != noType
	if got.Alg != f.Alg || got.Size != f.Size || otherType || got.Path != f.Path {
		return File{}, fmt.Errorf("%w: %s: the stored record differs from the file", ErrMismatch, name)
	}
	return got, nil
}

// Open returns the stored content and its row. The path comes from the fingerprint, never from the
// row. The reader hashes as it streams and returns ErrMismatch at the end if the bytes have changed.
// The caller closes the reader.
func (s *Store) Open(ctx context.Context, sha [32]byte) (io.ReadCloser, File, error) {
	f, err := s.row(ctx, sha)
	if err != nil {
		return nil, File{}, err
	}
	fh, err := os.Open(s.pathOf(sha))
	if errors.Is(err, os.ErrNotExist) {
		return nil, File{}, ErrNotFound
	}
	if err != nil {
		return nil, File{}, err
	}
	return &verifyReader{f: fh, h: sha256.New(), want: sha}, f, nil
}

// verifyReader hashes what it reads. It reports ErrMismatch at EOF when the hash is not want, and Close
// does the same for whatever was not read, so a caller that stops early still gets the check.
type verifyReader struct {
	f       *os.File
	h       hash.Hash
	want    [32]byte
	checked bool // the whole file has been hashed and compared once
}

func (v *verifyReader) Read(p []byte) (int, error) {
	n, err := v.f.Read(p)
	v.h.Write(p[:n]) // hash.Hash.Write never fails
	if err == io.EOF {
		if cerr := v.compare(); cerr != nil {
			return n, cerr
		}
	}
	return n, err
}

// compare checks the hash of everything read so far against want, once.
func (v *verifyReader) compare() error {
	if v.checked {
		return nil
	}
	v.checked = true
	var got [32]byte
	v.h.Sum(got[:0])
	if got != v.want {
		return fmt.Errorf("%w: %s", ErrMismatch, hex.EncodeToString(v.want[:]))
	}
	return nil
}

// Close hashes the rest of the file (streaming) and returns ErrMismatch unless the whole content matched.
func (v *verifyReader) Close() error {
	var err error
	if !v.checked {
		if _, err = io.Copy(v.h, v.f); err == nil {
			err = v.compare()
		}
	}
	if cerr := v.f.Close(); err == nil {
		err = cerr
	}
	return err
}

// pathOf is where the file with this fingerprint lives: Dir and the hex fingerprint, nothing else.
func (s *Store) pathOf(sha [32]byte) string {
	return filepath.Join(s.Dir, hex.EncodeToString(sha[:]))
}

// Verify re-hashes the stored file and reports ErrMismatch if it has changed. It stops when ctx ends.
func (s *Store) Verify(ctx context.Context, sha [32]byte) error {
	if _, err := s.row(ctx, sha); err != nil {
		return err
	}
	err := s.check(ctx, s.pathOf(sha), sha)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

func (s *Store) row(ctx context.Context, sha [32]byte) (File, error) {
	f := File{SHA256: sha}
	err := s.DB.QueryRowContext(ctx, selectFile, sha[:]).Scan(&f.Alg, &f.Size, &f.MediaType, &f.Path, &f.StoredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, err
	}
	f.StoredAt = f.StoredAt.UTC()
	return f, nil
}

// check hashes the file at path (streaming) and compares it with want.
func (s *Store) check(ctx context.Context, path string, want [32]byte) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.Copy(h, untilDone{ctx, fh}); err != nil {
		return err
	}
	var got [32]byte
	h.Sum(got[:0])
	if got != want {
		return fmt.Errorf("%w: %s", ErrMismatch, filepath.Base(path))
	}
	return nil
}

// untilDone is a reader that stops when its context ends, so that a large file is not read for a caller who has
// gone.
type untilDone struct {
	ctx context.Context
	r   io.Reader
}

func (u untilDone) Read(p []byte) (int, error) {
	if err := u.ctx.Err(); err != nil {
		return 0, err
	}
	return u.r.Read(p)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
