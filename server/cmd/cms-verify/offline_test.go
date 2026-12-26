package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// FR-VER-01: the verifier checks a package without network access. The built program is watched (strace) while
// it checks a whole package: it must open no connection and send nothing to any address, this machine's included.
func TestVerify_UsesNoNetworkWhileItChecksAPackage_FR_VER_01(t *testing.T) {
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Fatalf("strace is needed for the network test (Linux): %v", err)
	}
	x := export(t)
	dir := t.TempDir()
	bin, trace := filepath.Join(dir, "cms-verify"), filepath.Join(dir, "trace.log")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cmd := exec.Command(strace, "-f", "-qq", "-e", "trace=execve,connect,sendto,sendmsg,sendmmsg", "-o", trace, "--",
		bin, "-auditor", x.auditor, "-root", x.root, x.f.Zip(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	passed(t, cmd.ProcessState.ExitCode(), string(out), "the traced program")
	log, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "execve(") {
		t.Fatalf("nothing was watched:\n%s", log)
	}
	for _, line := range strings.Split(string(log), "\n") {
		if strings.Contains(line, "AF_INET") || strings.Contains(line, "AF_UNIX") {
			t.Errorf("the verifier used a socket: %s", line)
		}
	}
}
