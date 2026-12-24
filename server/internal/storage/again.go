package storage

// The row of a file that a restored database lacks while the record names the file (NFR-AVL-01, ADR-043). The
// file itself is not touched: the storage is write-once.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"time"
)

// RecordAgain reads the file of sha and, when files has no row for it, writes one in tx. good is false when the
// storage does not hold the file with this content.
//
// The row of such a file takes its size from the copy in the folder second, when that is good, and else 0.
// limit: a row with size 0 cannot be corrected, as files is add-only; such a file is in neither store.
//
// The type is read from the first bytes of the file, and at is the time of the first record that names it: what the
// upload said is in no record.
func (s *Store) RecordAgain(ctx context.Context, tx *sql.Tx, second string, sha [32]byte, at time.Time) (good bool, err error) {
	size, mediaType, good, err := s.look(ctx, s.pathOf(sha), sha)
	if err == nil && !good && second != "" {
		size, mediaType, _, err = s.look(ctx, (&Store{Dir: second}).pathOf(sha), sha)
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, insertFile, sha[:], size, mediaType, fmt.Sprintf("%x", sha), at.UTC()); err != nil {
		return false, fmt.Errorf("storage: the row of file %x: %w", sha, err)
	}
	return good, nil
}

// look reads the file at path. For one that is not there or does not hold sha, size is 0.
func (s *Store) look(ctx context.Context, path string, sha [32]byte) (size int64, mediaType string, good bool, err error) {
	mediaType = "application/octet-stream"
	err = s.check(ctx, path, sha)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrMismatch) {
		return 0, mediaType, false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, "", false, err
	}
	defer f.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, "", false, err
	}
	if t := http.DetectContentType(head[:n]); Allowed(t) {
		mediaType = t
	}
	info, err := f.Stat()
	if err != nil {
		return 0, "", false, err
	}
	return info.Size(), mediaType, true, nil
}
