package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// S4 of the code review of M6: a copy of a checkpoint is never written over an existing file.
func TestWriteNew_NeverWritesOverAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoint.json")
	if err := writeNew(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := writeNew(path, []byte("second")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("a second write = %v, want: the file exists", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "first" {
		t.Fatalf("the file holds %q (%v)", got, err)
	}
}
