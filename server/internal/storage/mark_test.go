package storage_test

// The mark of a store (docs/08-reviews/M6-auditor.md, B2): a file that is written once, while the store has never
// held a file. The Auditor asks for it to tell the store from the empty folder of a disk that is not mounted.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

func TestMark_IsWrittenOnlyWhileTheStoreHasNeverHeldAFile(t *testing.T) {
	ctx := context.Background()
	s, _, dir := newStore(t)
	for range 2 {
		if err := s.Mark(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := entries(t, dir); !slices.Equal(got, []string{storage.MarkName}) {
		t.Fatalf("the new store holds %q, want its mark", got)
	}
	if _, err := s.Put(ctx, strings.NewReader("abc"), "application/pdf", 1<<20, t0); err != nil {
		t.Fatal(err)
	}
	// A disk that is not mounted: an empty folder in the place of a store with files gets no mark.
	away := &storage.Store{Dir: t.TempDir(), DB: s.DB}
	if err := away.Mark(ctx); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, away.Dir); len(got) != 0 {
		t.Fatalf("an empty folder was marked: %q", got)
	}
}

func TestMark_GoesToTheSecondStoreWithTheCopies(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newStore(t)
	if err := s.Mark(ctx); err != nil {
		t.Fatal(err)
	}
	second := t.TempDir()
	for range 2 {
		if _, err := s.CopyTo(ctx, second, func(sha string, err error) { t.Error(sha, err) }); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(second, storage.MarkName)); err != nil {
		t.Fatalf("the second store has no mark: %v", err)
	}
}
