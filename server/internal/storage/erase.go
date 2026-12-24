package storage

// The removal of the files of erased cases (FR-RET-02). Which file may go is for package workflow to say; this file
// removes one, and keeps a list so that the nightly copy does not report what was removed.

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// ErrBusy refuses an erasure while another one is running.
var ErrBusy = errors.New("storage: another erasure is running; run this again later")

// lockErase is the advisory lock of the database that one erasure takes alone. The ledger lock is 1.
// It stays beside the lock on the mark file (cmd/cms-server): that one holds on one server only, this one also
// for two computers that run the command on the same database.
const lockErase = 2

// LockErasure keeps every other erasure out until release is called. It does not keep the nightly copy out: the
// database account of the copy may take no lock. The two commands do that themselves (cmd/cms-server).
func (s *Store) LockErasure(ctx context.Context) (release func(), err error) {
	c, err := s.DB.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("storage: lock: %w", err)
	}
	var got bool
	if err := c.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, lockErase).Scan(&got); err != nil {
		c.Close()
		return nil, fmt.Errorf("storage: lock: %w", err)
	}
	if !got {
		c.Close()
		return nil, ErrBusy
	}
	return func() {
		// A lock that cannot be released ends with the connection, when the program ends.
		if _, err := c.ExecContext(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, lockErase); err != nil {
			slog.Error("storage: the lock of the erasure was not released", "err", err)
		}
		c.Close()
	}, nil
}

// Erase removes the file of sha from the folder second, when one is given, and then from the storage. The second
// store goes first, so that a file that is still anywhere is still in the storage. The row that says it is to be
// removed is written before either. A file already gone is no error; removed says that this call removed one.
//
// Its names are made from the fingerprint only, so that no record can point it at another file.
func (s *Store) Erase(ctx context.Context, second string, sha [32]byte, now time.Time) (removed bool, err error) {
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO erased_files (sha256, alg, removed_at) VALUES ($1, 'SHA-256', $2)
		ON CONFLICT (sha256) DO NOTHING`, sha[:], now.UTC()); err != nil {
		return false, fmt.Errorf("storage: record the erasure of %x: %w", sha, err)
	}
	dirs := []string{s.Dir}
	if second != "" {
		dirs = []string{second, s.Dir}
	}
	for _, dir := range dirs {
		switch err := os.Remove(filepath.Join(dir, hex.EncodeToString(sha[:]))); {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return removed, fmt.Errorf("storage: file %x was not removed: %w", sha, err)
		}
		removed = true
		if err := syncDir(dir); err != nil {
			return removed, fmt.Errorf("storage: file %x: %w", sha, err)
		}
	}
	return removed, nil
}

// Here reports whether the storage has something under the name of sha.
func (s *Store) Here(sha [32]byte) (bool, error) {
	_, err := os.Lstat(s.pathOf(sha))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Erased lists the files that an erasure has set out to remove.
func (s *Store) Erased(ctx context.Context) (map[[32]byte]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT sha256 FROM erased_files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[32]byte]bool{}
	for rows.Next() {
		var sha []byte
		if err := rows.Scan(&sha); err != nil {
			return nil, err
		}
		if len(sha) != 32 {
			return nil, errors.New("a fingerprint of the wrong length")
		}
		out[[32]byte(sha)] = true
	}
	return out, rows.Err()
}
