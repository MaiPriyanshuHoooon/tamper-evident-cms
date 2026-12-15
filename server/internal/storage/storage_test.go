package storage_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

var t0 = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

// FIPS 180-2 Appendix A.1: SHA-256("abc"). Independent of this code base.
const abcHex = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// newStore returns a Store on a fresh migrated database (as cms_app) and an
// empty directory, plus the superuser connection for inspection.
func newStore(t *testing.T) (*storage.Store, *sql.DB, string) {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	return &storage.Store{Dir: dir, DB: dbtest.As(t, u, "cms_app")}, super, dir
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

func TestPut_HashMatchesKnownVector_FR_ITEM_03(t *testing.T) {
	s, _, _ := newStore(t)
	f, err := s.Put(context.Background(), strings.NewReader("abc"), "application/pdf", 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(f.SHA256[:]); got != abcHex {
		t.Errorf("SHA256 = %s, want %s (FIPS 180-2)", got, abcHex)
	}
	if f.Alg != "SHA-256" || f.Size != 3 || f.MediaType != "application/pdf" {
		t.Errorf("file = %+v", f)
	}
	if f.Path != abcHex {
		t.Errorf("Path = %q, want the hex fingerprint (relative, no directory)", f.Path)
	}
	if !f.StoredAt.Equal(t0) || f.StoredAt.Location() != time.UTC {
		t.Errorf("StoredAt = %v, want %v in UTC", f.StoredAt, t0)
	}
}

func TestPut_HashMatchesCryptoSHA256OnLargerInput_FR_ITEM_03(t *testing.T) {
	s, _, _ := newStore(t)
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<16) // 1 MiB, several read buffers
	want := sha256.Sum256(data)
	f, err := s.Put(context.Background(), bytes.NewReader(data), "application/octet-stream", 1<<30, t0)
	if err != nil {
		t.Fatal(err)
	}
	if f.SHA256 != want || f.Size != int64(len(data)) {
		t.Errorf("SHA256 %x size %d, want %x size %d", f.SHA256, f.Size, want, len(data))
	}
}

func TestPut_NamedByFingerprintDirectlyUnderDir_ReadOnly_FR_ITEM_03(t *testing.T) {
	s, _, dir := newStore(t)
	if _, err := s.Put(context.Background(), strings.NewReader("abc"), "image/png", 1<<20, t0); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, dir); len(got) != 1 || got[0] != abcHex {
		t.Fatalf("Dir holds %v, want exactly [%s] (no temp file, no sub-directory)", got, abcHex)
	}
	fi, err := os.Stat(filepath.Join(dir, abcHex))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o444 || !fi.Mode().IsRegular() {
		t.Errorf("mode = %v, want regular 0444", fi.Mode())
	}
	b, _ := os.ReadFile(filepath.Join(dir, abcHex))
	if string(b) != "abc" {
		t.Errorf("stored content = %q", b)
	}
}

func TestPut_RecordsRowInFiles_FR_ITEM_03(t *testing.T) {
	s, super, _ := newStore(t)
	if _, err := s.Put(context.Background(), strings.NewReader("abc"), "image/jpeg", 1<<20, t0); err != nil {
		t.Fatal(err)
	}
	var (
		sum              []byte
		alg, media, path string
		size             int64
		storedAt         time.Time
		n                int
	)
	if err := super.QueryRow(`SELECT count(*) FROM files`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, err %v", n, err)
	}
	if err := super.QueryRow(`SELECT sha256, alg, size, media_type, path, stored_at FROM files`).Scan(&sum, &alg, &size, &media, &path, &storedAt); err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(sum) != abcHex || alg != "SHA-256" || size != 3 || media != "image/jpeg" || path != abcHex || !storedAt.Equal(t0) {
		t.Errorf("row = %x %s %d %s %s %v", sum, alg, size, media, path, storedAt)
	}
}

func TestPut_SameBytesAgainReturnsExistingAndTouchesNothing_FR_ITEM_03(t *testing.T) {
	s, super, dir := newStore(t)
	ctx := context.Background()
	first, err := s.Put(ctx, strings.NewReader("abc"), "application/pdf", 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, abcHex)
	before, _ := os.Stat(p)
	time.Sleep(20 * time.Millisecond) // a rewrite would move mtime

	second, err := s.Put(ctx, strings.NewReader("abc"), "application/pdf", 1<<20, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if second.SHA256 != first.SHA256 || !second.StoredAt.Equal(t0) {
		t.Errorf("second = %+v, want the original %+v", second, first)
	}
	after, _ := os.Stat(p)
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Error("the stored file was replaced or touched by the second Put")
	}
	if got := entries(t, dir); len(got) != 1 {
		t.Errorf("Dir holds %v after the second Put, want one file", got)
	}
	var n int
	if err := super.QueryRow(`SELECT count(*) FROM files`).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows = %d, err %v; want 1", n, err)
	}
}

func TestPut_NeverReplacesExistingFile_FR_ITEM_03(t *testing.T) {
	s, super, dir := newStore(t)
	// A file already sits at the name "abc" would get, but holds other bytes.
	target := filepath.Join(dir, abcHex)
	if err := os.WriteFile(target, []byte("planted"), 0o444); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(target)
	_, err := s.Put(context.Background(), strings.NewReader("abc"), "application/pdf", 1<<20, t0)
	if !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("Put over a different file: err = %v, want ErrMismatch", err)
	}
	b, _ := os.ReadFile(target)
	after, _ := os.Stat(target)
	if string(b) != "planted" || !os.SameFile(before, after) {
		t.Error("the existing file was changed or replaced")
	}
	if got := entries(t, dir); len(got) != 1 {
		t.Errorf("Dir holds %v, want only the planted file (no temp leftover)", got)
	}
	var n int
	if err := super.QueryRow(`SELECT count(*) FROM files`).Scan(&n); err != nil || n != 0 {
		t.Errorf("rows = %d, err %v; want none recorded for a refused Put", n, err)
	}
}

func TestPut_TooLargeRefusedNoLeftovers_FR_ITEM_03(t *testing.T) {
	s, super, dir := newStore(t)
	_, err := s.Put(context.Background(), bytes.NewReader(make([]byte, 101)), "application/pdf", 100, t0)
	if !errors.Is(err, storage.ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if got := entries(t, dir); len(got) != 0 {
		t.Errorf("Dir holds %v after a refused Put, want nothing", got)
	}
	var n int
	if err := super.QueryRow(`SELECT count(*) FROM files`).Scan(&n); err != nil || n != 0 {
		t.Errorf("rows = %d, err %v; want 0", n, err)
	}
}

func TestPut_ExactlyMaxSizeAccepted_FR_ITEM_03(t *testing.T) {
	s, _, _ := newStore(t)
	f, err := s.Put(context.Background(), bytes.NewReader(make([]byte, 100)), "application/pdf", 100, t0)
	if err != nil || f.Size != 100 {
		t.Fatalf("file %+v, err %v; a file of exactly maxSize is allowed", f, err)
	}
}

func TestPut_TypeRefused_FR_ITEM_03(t *testing.T) {
	s, super, dir := newStore(t)
	for _, mt := range []string{"", "text/html", "application/x-msdownload", "../../etc/passwd"} {
		_, err := s.Put(context.Background(), strings.NewReader("abc"), mt, 1<<20, t0)
		if !errors.Is(err, storage.ErrType) {
			t.Errorf("media type %q: err = %v, want ErrType", mt, err)
		}
	}
	if got := entries(t, dir); len(got) != 0 {
		t.Errorf("Dir holds %v after refused types, want nothing", got)
	}
	var n int
	if err := super.QueryRow(`SELECT count(*) FROM files`).Scan(&n); err != nil || n != 0 {
		t.Errorf("rows = %d, err %v; want 0", n, err)
	}
}

func TestAllowedTypes_IncludeBasics_FR_ITEM_03(t *testing.T) {
	for _, mt := range []string{"application/pdf", "image/jpeg", "image/png", "application/octet-stream"} {
		if !storage.AllowedTypes[mt] {
			t.Errorf("%s is not in AllowedTypes", mt)
		}
	}
}

func TestOpen_ReturnsContentAndFile_FR_ITEM_03(t *testing.T) {
	s, _, _ := newStore(t)
	ctx := context.Background()
	put, err := s.Put(ctx, strings.NewReader("abc"), "application/pdf", 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	rc, f, err := s.Open(ctx, put.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	if string(b) != "abc" || f.SHA256 != put.SHA256 || f.Size != 3 || f.MediaType != "application/pdf" || !f.StoredAt.Equal(t0) {
		t.Errorf("content %q, file %+v", b, f)
	}
}

func TestOpen_UnknownIsNotFound_FR_ITEM_03(t *testing.T) {
	s, _, _ := newStore(t)
	if _, _, err := s.Open(context.Background(), sha256.Sum256([]byte("never stored"))); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if err := s.Verify(context.Background(), sha256.Sum256([]byte("never stored"))); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Verify err = %v, want ErrNotFound", err)
	}
}

func TestVerify_IntactFileOK_ChangedByteReported_FR_ITEM_03(t *testing.T) {
	s, _, dir := newStore(t)
	ctx := context.Background()
	f, err := s.Put(ctx, strings.NewReader("abc"), "application/pdf", 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(ctx, f.SHA256); err != nil {
		t.Fatalf("intact file: %v", err)
	}
	// Tamper as an outsider with storage access would.
	p := filepath.Join(dir, abcHex)
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("abd"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(ctx, f.SHA256); !errors.Is(err, storage.ErrMismatch) {
		t.Errorf("changed file: err = %v, want ErrMismatch", err)
	}
}

// deterministic reader: produces n bytes on the fly, holds nothing.
type genReader struct{ left, pos int64 }

func (g *genReader) Read(p []byte) (int, error) {
	if g.left == 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > g.left {
		p = p[:g.left]
	}
	for i := range p {
		p[i] = byte((g.pos + int64(i)) * 31)
	}
	g.pos += int64(len(p))
	g.left -= int64(len(p))
	return len(p), nil
}

// NFR-PERF-03: a large file is streamed, never held whole in memory.
// limit: the SRS test uses a 10 GB file; that is too slow for `make test`.
// This test uses 256 MiB and a 16 MiB allocation ceiling, which a
// whole-file buffer would break 16 times over. Run the 10 GB case by hand
// before a release.
func TestPut_StreamsLargeFileInBoundedMemory_NFR_PERF_03(t *testing.T) {
	s, _, dir := newStore(t)
	const size = 256 << 20
	want := sha256.New()
	if _, err := io.Copy(want, &genReader{left: size}); err != nil {
		t.Fatal(err)
	}

	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	f, err := s.Put(context.Background(), &genReader{left: size}, "application/octet-stream", 1<<40, t0)
	runtime.ReadMemStats(&m1)
	if err != nil {
		t.Fatal(err)
	}
	if grew := m1.TotalAlloc - m0.TotalAlloc; grew > 16<<20 {
		t.Errorf("Put allocated %d MiB for a 256 MiB stream, want under 16 MiB", grew>>20)
	}
	if hex.EncodeToString(f.SHA256[:]) != hex.EncodeToString(want.Sum(nil)) || f.Size != size {
		t.Errorf("hash or size wrong: %x size %d", f.SHA256, f.Size)
	}
	if got := entries(t, dir); len(got) != 1 {
		t.Errorf("Dir holds %v, want one file", got)
	}
}

// files is add-only like the ledger tables (migration 0002 pattern).
func TestFilesTable_AddOnly_FR_LED_03(t *testing.T) {
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	if _, err := app.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
		VALUES (decode($1, 'hex'), 'SHA-256', 3, 'application/pdf', $1, now())`, abcHex); err != nil {
		t.Fatalf("cms_app insert: %v", err)
	}
	conns := map[string]*sql.DB{"cms_app": app, "cms_auditor_ro": dbtest.As(t, u, "cms_auditor_ro"), "cms_backup": dbtest.As(t, u, "cms_backup"), "superuser": super}
	for who, conn := range conns {
		for _, q := range []string{
			"UPDATE public.files SET size = 4",
			"DELETE FROM public.files",
			"TRUNCATE public.files CASCADE", // CASCADE passes the case_files foreign key, so only the trigger can refuse
		} {
			_, err := conn.Exec(q)
			var pgErr *pgconn.PgError
			if err == nil {
				t.Errorf("%s: %q succeeded; files is add-only", who, q)
			} else if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
				t.Errorf("%s: %q refused for the wrong reason: %v (want 42501)", who, q, err)
			} else if who == "superuser" && !strings.Contains(pgErr.Message, "table files is add-only") {
				t.Errorf("superuser: %q not refused by the files trigger: %v", q, err)
			}
		}
	}
	rights := map[string]string{"cms_app": "INSERT,SELECT", "cms_auditor_ro": "SELECT", "cms_backup": "SELECT"}
	for who, want := range rights {
		var got string
		if err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants WHERE table_name = 'files' AND grantee = $1`, who).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on files: rights %q, want %q", who, got, want)
		}
	}
	var public int
	if err := super.QueryRow(`SELECT count(*) FROM information_schema.role_table_grants WHERE table_name = 'files' AND grantee = 'PUBLIC'`).Scan(&public); err != nil || public != 0 {
		t.Errorf("PUBLIC holds %d rights on files (err %v), want none", public, err)
	}
}
