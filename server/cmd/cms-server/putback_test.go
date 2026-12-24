package main_test

// F9.5 (NFR-AVL-01): putting records back is a command of its own, run by hand while cms-server is stopped.
//
//	cms-server put-back -config <file> -in <file>     the configuration of serve; -in is the Auditor's copy
//
// What it does is pinned in internal/auditor.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPutBack_IsACommandOfTheMainServer_NFR_AVL_01(t *testing.T) {
	code, out := runEnv(t, nil, "", "put-back")
	if code == 0 || !strings.Contains(out, "cms-server put-back -config <file> -in <file>") {
		t.Errorf("exit code %d, want a refusal that shows how put-back is run:\n%s", code, out)
	}
}

func TestPutBack_RefusedWhileTheServerRuns_NFR_AVL_01(t *testing.T) {
	s := newSite(t)
	s.start(t)
	code, out := run(t, "put-back", "-config", s.write(t), "-in", filepath.Join(t.TempDir(), "none"))
	if code == 0 || !strings.Contains(out, "stop it first") {
		t.Errorf("exit code %d, want a refusal that says to stop cms-server:\n%s", code, out)
	}
}

// A row of a file cannot be corrected later, so a disk that is not mounted must not look like lost files.
func TestPutBack_RefusedWithoutTheMarkOfTheStore_NFR_AVL_01(t *testing.T) {
	s := newSite(t)
	code, out := run(t, "put-back", "-config", s.write(t), "-in", filepath.Join(t.TempDir(), "none"))
	if code == 0 || !strings.Contains(out, "is the disk mounted") {
		t.Errorf("exit code %d, want a refusal that asks about the disk:\n%s", code, out)
	}
}
