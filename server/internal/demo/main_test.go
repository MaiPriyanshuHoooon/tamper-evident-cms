package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The demo is never started on a computer that holds an installation of the system (M10 F10.9).
func TestDemo_RefusesARealInstallation(t *testing.T) {
	root := t.TempDir()
	if err := notAnInstallation(root); err != nil {
		t.Fatalf("an empty computer is refused: %v", err)
	}
	for _, folder := range []string{"opt/cms", "etc/cms", "etc/cms-auditor", "etc/cms-dblog", "etc/cms-backup"} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := notAnInstallation(root); err == nil {
			t.Errorf("a computer with /%s is not refused", folder)
		}
	}
}

// Pages without the places for the band are refused, not served without it.
func TestDemo_EveryPageGetsTheBandOrNothingIsServed(t *testing.T) {
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "web")
	if err := os.WriteFile(filepath.Join(from, "index.html"), []byte("<p>no body end</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := demoPages(from, to); err == nil {
		t.Fatal("pages that cannot show the band were taken")
	}
}
