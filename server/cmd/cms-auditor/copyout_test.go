package main_test

// F9.5 (NFR-AVL-01): the copy of the ledger is written by a command of its own. What it holds is pinned in
// internal/auditor.

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A file that is not the whole copy must not stay behind: here the Auditor holds no block.
func TestCopyOut_LeavesNoFileWhenItFails_NFR_AVL_01(t *testing.T) {
	s := newInstall(t)
	file := filepath.Join(t.TempDir(), "copy.jsonl")
	out, err := exec.Command(binary, "copy-out", "-config", s.file(t), file).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "holds no block") {
		t.Fatalf("copy-out = %v:\n%s", err, out)
	}
	if _, err := os.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is left behind: %v", err)
	}
}

func TestCopyOut_NeverWritesOverAFile_NFR_AVL_01(t *testing.T) {
	s := newInstall(t)
	file := write(t, filepath.Join(t.TempDir(), "copy.jsonl"), []byte("kept"))
	out, err := exec.Command(binary, "copy-out", "-config", s.file(t), file).CombinedOutput()
	if raw, _ := os.ReadFile(file); err == nil || string(raw) != "kept" {
		t.Errorf("copy-out over a file = %v, the file holds %q:\n%s", err, raw, out)
	}
}
