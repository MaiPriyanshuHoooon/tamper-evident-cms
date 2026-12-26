package main_test

// Finding M10 of the security audit of M9: a release is made of a commit, so nothing is built from a folder with
// changes that are in no commit.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelease_IsNotMadeWithChangesThatAreInNoCommit_NFR_MNT_01(t *testing.T) {
	makefile, err := os.ReadFile("../../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	put := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	put("Makefile", makefile)
	for _, args := range [][]string{{"init", "-q"}, {"add", "Makefile"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "one"}} {
		if out, err := run("git", args...); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	put("changed-by-hand.go", []byte("package x\n"))
	// -o: the packages of the web pages are taken as there.
	out, err := run("make", "-o", "web/node_modules", "release")
	if err == nil || !strings.Contains(out, "no commit") || !strings.Contains(out, "changed-by-hand.go") {
		t.Errorf("%v:\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "dist")); err == nil {
		t.Error("dist was made")
	}
}
