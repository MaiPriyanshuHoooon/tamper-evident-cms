package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// M3 re-audit, finding R1 (docs/08-reviews/M3-intake.md, "Security re-audit"): the reader from Open checked the
// hash only when the caller read to EOF. A caller that reads exactly the file's size (io.ReadFull, io.CopyN, a
// Content-Length loop) and then closes got changed bytes and no error.
//
// Behaviour specified (no new API; Close of the reader from Open changes):
//   - Close reads and hashes whatever is left of the file, and returns ErrMismatch unless the whole content matched;
//   - an unchanged file gives a nil Close however much was read before (all, part, or none);
//   - a changed file gives ErrMismatch at Close whether the change was in the part already read or not.
// Read to EOF still returns ErrMismatch as before (audit_s1_test.go).

// bigBytes is 300 000 bytes (larger than any read buffer here) whose bytes vary, so a change at the end is far from the start.
func bigBytes() []byte {
	b := make([]byte, 300_000)
	for i := range b {
		b[i] = byte(i % 251)
	}
	return b
}

// putBig stores bigBytes and returns the store, the path on disk and the fingerprint.
func putBig(t *testing.T) (*storage.Store, string, [32]byte) {
	t.Helper()
	s, _, dir := newStore(t)
	f, err := s.Put(context.Background(), bytes.NewReader(bigBytes()), "application/octet-stream", 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	return s, filepath.Join(dir, f.Path), f.SHA256
}

// change overwrites the byte at offset off of the stored file with another value; the length stays the same.
func change(t *testing.T, path string, off int64) {
	t.Helper()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	fh, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	var b [1]byte
	if _, err := fh.ReadAt(b[:], off); err != nil {
		t.Fatal(err)
	}
	b[0] ^= 0xff
	if _, err := fh.WriteAt(b[:], off); err != nil {
		t.Fatal(err)
	}
}

func TestOpen_CloseAfterReadingExactlyTheSizeOfAChangedFileReturnsErrMismatch_R1(t *testing.T) {
	s, path, sha := putABC(t) // "abc", 3 bytes
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("xyz"), 0o644); err != nil { // same length
		t.Fatal(err)
	}
	rc, f, err := s.Open(context.Background(), sha)
	if err != nil {
		if !errors.Is(err, storage.ErrMismatch) {
			t.Fatalf("Open err = %v, want nil or ErrMismatch", err)
		}
		return // refusing at Open would also close the gap
	}
	buf := make([]byte, f.Size)
	if _, err := io.ReadFull(rc, buf); err != nil && !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("ReadFull: %v", err)
	}
	if err := rc.Close(); !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("Close = %v, want ErrMismatch (the caller read the size and never saw EOF)", err)
	}
}

func TestOpen_CloseAfterReadingExactlyTheSizeOfAnUnchangedFileIsNil_R1(t *testing.T) {
	s, _, sha := putABC(t)
	rc, f, err := s.Open(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, f.Size)
	if _, err := io.ReadFull(rc, buf); err != nil || string(buf) != "abc" {
		t.Fatalf("read %q, err %v", buf, err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
}

func TestOpen_CloseAfterAPartialReadOfAnUnchangedFileChecksTheRestAndIsNil_R1(t *testing.T) {
	s, _, sha := putBig(t)
	rc, _, err := s.Open(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 10)
	if _, err := io.ReadFull(rc, head); err != nil || !bytes.Equal(head, bigBytes()[:10]) {
		t.Fatalf("read %v, err %v", head, err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
}

func TestOpen_CloseAfterAPartialReadReturnsErrMismatchWhenTheChangeIsInTheUnreadPart_R1(t *testing.T) {
	s, path, sha := putBig(t)
	change(t, path, int64(len(bigBytes())-1)) // the last byte
	rc, _, err := s.Open(context.Background(), sha)
	if err != nil {
		if !errors.Is(err, storage.ErrMismatch) {
			t.Fatalf("Open err = %v, want nil or ErrMismatch", err)
		}
		return
	}
	head := make([]byte, 10) // the unchanged start: this read is clean
	if _, err := io.ReadFull(rc, head); err != nil || !bytes.Equal(head, bigBytes()[:10]) {
		t.Fatalf("read %v, err %v", head, err)
	}
	if err := rc.Close(); !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("Close = %v, want ErrMismatch (the change is in the part nobody read)", err)
	}
}

func TestOpen_CloseAfterAPartialReadReturnsErrMismatchWhenTheChangeIsInTheReadPart_R1(t *testing.T) {
	s, path, sha := putBig(t)
	change(t, path, 3)
	rc, _, err := s.Open(context.Background(), sha)
	if err != nil {
		if !errors.Is(err, storage.ErrMismatch) {
			t.Fatalf("Open err = %v, want nil or ErrMismatch", err)
		}
		return
	}
	if _, err := io.ReadFull(rc, make([]byte, 10)); err != nil {
		t.Fatalf("ReadFull: %v", err)
	}
	if err := rc.Close(); !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("Close = %v, want ErrMismatch", err)
	}
}

func TestOpen_CloseWithoutReadingChecksTheWholeFile_R1(t *testing.T) {
	t.Run("unchanged", func(t *testing.T) {
		s, _, sha := putBig(t)
		rc, _, err := s.Open(context.Background(), sha)
		if err != nil {
			t.Fatal(err)
		}
		if err := rc.Close(); err != nil {
			t.Fatalf("Close = %v, want nil", err)
		}
	})
	t.Run("changed", func(t *testing.T) {
		s, path, sha := putBig(t)
		change(t, path, 150_000)
		rc, _, err := s.Open(context.Background(), sha)
		if err != nil {
			if !errors.Is(err, storage.ErrMismatch) {
				t.Fatalf("Open err = %v, want nil or ErrMismatch", err)
			}
			return
		}
		if err := rc.Close(); !errors.Is(err, storage.ErrMismatch) {
			t.Fatalf("Close = %v, want ErrMismatch", err)
		}
	})
}
