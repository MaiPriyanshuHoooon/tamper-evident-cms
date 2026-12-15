package storage_test

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// M3 security audit, finding S1 (docs/08-reviews/M3-intake.md): a files row added first must not
// send a fingerprint to another file, and a changed file must not be read as evidence.
//
// API specified here:
//
//	func Allowed(mediaType string) bool   // read-only; replaces the exported map AllowedTypes
//
// Behaviour specified:
//   - the files table refuses a row whose path is not the lowercase hex of its sha256 (new migration);
//   - Put returns ErrMismatch when the row it gets back differs from what it wrote;
//   - Open and Verify build the path from the fingerprint, never from the row;
//   - the reader from Open hashes as it streams and ends in ErrMismatch at EOF when the bytes changed.

// FIPS 180-2 A.1: SHA-256("abc") is abcHex (see storage_test.go).

func abcSum(t *testing.T) []byte {
	t.Helper()
	b, err := hex.DecodeString(abcHex)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

const rawInsert = `INSERT INTO files (sha256, alg, size, media_type, path, stored_at) VALUES ($1, 'SHA-256', $2, $3, $4, $5)`

func TestFilesTable_RefusesPathThatIsNotTheFingerprint_S1(t *testing.T) {
	for _, path := range []string{"../outside.bin", "outside.bin", strings.ToUpper(abcHex), abcHex + "/", "/" + abcHex, abcHex[:63], ""} {
		t.Run(path, func(t *testing.T) {
			s, super, _ := newStore(t)
			_, err := s.DB.Exec(rawInsert, abcSum(t), 1, "image/png", path, t0) // as cms_app
			var pgErr *pgconn.PgError
			if err == nil {
				t.Fatalf("row with path %q accepted", path)
			}
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" { // check_violation
				t.Errorf("err = %v, want a check violation (23514)", err)
			}
			var n int
			if err := super.QueryRow(`SELECT count(*) FROM files`).Scan(&n); err != nil || n != 0 {
				t.Errorf("rows = %d, err %v; want 0", n, err)
			}
		})
	}
}

func TestFilesTable_AcceptsPathThatIsTheFingerprint_S1(t *testing.T) {
	s, _, _ := newStore(t)
	if _, err := s.DB.Exec(rawInsert, abcSum(t), 3, "application/pdf", abcHex, t0); err != nil {
		t.Fatalf("control: a row whose path is the hex fingerprint was refused: %v", err)
	}
}

func TestPut_RefusesExistingRowThatDiffersFromWhatItWrote_S1(t *testing.T) {
	tcs := []struct {
		name      string
		size      int64
		mediaType string
	}{
		{"other size", 1, "application/pdf"},
		{"other media type", 3, "image/png"},
		{"other size and media type", 1, "image/png"},
	}
	for _, c := range tcs {
		t.Run(c.name, func(t *testing.T) {
			s, super, _ := newStore(t)
			// A row for SHA-256("abc") with the right path but a wrong size or type, added first.
			if _, err := s.DB.Exec(rawInsert, abcSum(t), c.size, c.mediaType, abcHex, t0); err != nil {
				t.Fatal(err)
			}
			_, err := s.Put(context.Background(), strings.NewReader("abc"), "application/pdf", 1<<20, t0)
			if !errors.Is(err, storage.ErrMismatch) {
				t.Fatalf("Put err = %v, want ErrMismatch", err)
			}
			var n int
			if err := super.QueryRow(`SELECT count(*) FROM files`).Scan(&n); err != nil || n != 1 {
				t.Errorf("rows = %d, err %v; the bad row stays (add-only) and no second row appears", n, err)
			}
		})
	}
}

func TestPut_SameBytesTwiceStillSucceeds_S1(t *testing.T) {
	s, _, _ := newStore(t)
	ctx := context.Background()
	first, err := s.Put(ctx, strings.NewReader("abc"), "application/pdf", 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Put(ctx, strings.NewReader("abc"), "application/pdf", 1<<20, t0.Add(3600e9))
	if err != nil {
		t.Fatalf("control: the same bytes with the same type must be accepted again: %v", err)
	}
	if second != first {
		t.Errorf("second = %+v, want the first row %+v", second, first)
	}
}

// dropPathCheck removes the path CHECK as the superuser, so a row with a foreign path can be built the
// way a tampered or pre-migration database could hold it. It does nothing when no such check exists.
func dropPathCheck(t *testing.T, super *sql.DB) {
	t.Helper()
	rows, err := super.Query(`SELECT conname FROM pg_constraint WHERE conrelid = 'files'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%path%'`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	rows.Close()
	for _, n := range names {
		if _, err := super.Exec(`ALTER TABLE files DROP CONSTRAINT "` + n + `"`); err != nil {
			t.Fatal(err)
		}
	}
}

// foreignRow builds the audit's scenario: a row for SHA-256("abc") whose path leads outside the store,
// and a file there that is not the evidence.
func foreignRow(t *testing.T) (*storage.Store, string) {
	t.Helper()
	s, super, dir := newStore(t)
	dropPathCheck(t, super)
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "outside.bin"), []byte("NOT THE EVIDENCE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := super.Exec(rawInsert, abcSum(t), 16, "image/png", "../outside.bin", t0); err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func TestOpen_BuildsPathFromFingerprintNotFromRow_S1(t *testing.T) {
	s, _ := foreignRow(t)
	var sha [32]byte
	copy(sha[:], abcSum(t))
	rc, _, err := s.Open(context.Background(), sha)
	if err == nil {
		got, _ := io.ReadAll(rc)
		rc.Close()
		t.Fatalf("Open followed the row's path and returned %q", got)
	}
	if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound (no file named by the fingerprint is in the store)", err)
	}
}

func TestVerify_BuildsPathFromFingerprintNotFromRow_S1(t *testing.T) {
	s, dir := foreignRow(t)
	// Put the right bytes where the ROW points: Verify must still look in the store, under the fingerprint.
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "outside.bin"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	var sha [32]byte
	copy(sha[:], abcSum(t))
	if err := s.Verify(context.Background(), sha); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Verify err = %v, want ErrNotFound (nothing under the fingerprint in the store)", err)
	}
}

func putABC(t *testing.T) (*storage.Store, string, [32]byte) {
	t.Helper()
	s, _, dir := newStore(t)
	f, err := s.Put(context.Background(), strings.NewReader("abc"), "application/pdf", 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	return s, filepath.Join(dir, f.Path), f.SHA256
}

func TestOpen_UnchangedFileReadsToEOFWithoutError_S1(t *testing.T) {
	s, _, sha := putABC(t)
	rc, _, err := s.Open(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil || string(got) != "abc" {
		t.Errorf("read %q, err %v; want abc and no error", got, err)
	}
}

func TestOpen_ChangedFileEndsInErrMismatchAtEOF_S1(t *testing.T) {
	tcs := []struct {
		name string
		to   string
	}{
		{"same length, one byte changed", "abd"},
		{"shorter", "ab"},
		{"longer", "abcd"},
		{"empty", ""},
	}
	for _, c := range tcs {
		t.Run(c.name, func(t *testing.T) {
			s, path, sha := putABC(t)
			if err := os.Chmod(path, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(c.to), 0o644); err != nil {
				t.Fatal(err)
			}
			rc, _, err := s.Open(context.Background(), sha)
			if err != nil {
				if !errors.Is(err, storage.ErrMismatch) {
					t.Fatalf("Open err = %v, want nil or ErrMismatch", err)
				}
				return // refusing at Open is also acceptable
			}
			defer rc.Close()
			_, err = io.ReadAll(rc)
			if !errors.Is(err, storage.ErrMismatch) {
				t.Errorf("read to EOF err = %v, want ErrMismatch", err)
			}
		})
	}
}

func TestAllowed_AcceptsListedTypeRefusesOthers_S1(t *testing.T) {
	for _, mt := range []string{"application/pdf", "image/jpeg", "image/png", "application/octet-stream"} {
		if !storage.Allowed(mt) {
			t.Errorf("Allowed(%q) = false, want true", mt)
		}
	}
	for _, mt := range []string{"text/html", "application/x-sh", "", "IMAGE/PNG", "image/png; charset=x"} {
		if storage.Allowed(mt) {
			t.Errorf("Allowed(%q) = true, want false", mt)
		}
	}
}
