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

// AllowedTypes lists the media types accepted for evidence.
var AllowedTypes = map[string]bool{
	"application/pdf":          true,
	"image/jpeg":               true,
	"image/png":                true,
	"application/octet-stream": true,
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
	if !AllowedTypes[mediaType] {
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
		if err := s.check(target, sum); err != nil {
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
	return s.row(ctx, sum)
}

// Open returns the stored content and its row. The caller closes the reader.
func (s *Store) Open(ctx context.Context, sha [32]byte) (io.ReadCloser, File, error) {
	f, err := s.row(ctx, sha)
	if err != nil {
		return nil, File{}, err
	}
	rc, err := os.Open(filepath.Join(s.Dir, f.Path))
	if errors.Is(err, os.ErrNotExist) {
		return nil, File{}, ErrNotFound
	}
	if err != nil {
		return nil, File{}, err
	}
	return rc, f, nil
}

// Verify re-hashes the stored file and reports ErrMismatch if it has changed.
func (s *Store) Verify(ctx context.Context, sha [32]byte) error {
	f, err := s.row(ctx, sha)
	if err != nil {
		return err
	}
	err = s.check(filepath.Join(s.Dir, f.Path), sha)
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
func (s *Store) check(path string, want [32]byte) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.Copy(h, fh); err != nil {
		return err
	}
	var got [32]byte
	h.Sum(got[:0])
	if got != want {
		return fmt.Errorf("%w: %s", ErrMismatch, filepath.Base(path))
	}
	return nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
