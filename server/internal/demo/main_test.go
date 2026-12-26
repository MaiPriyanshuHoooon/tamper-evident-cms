package main

import (
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

// Waiting for a database to start makes no connection to it. The main database keeps a command log, and a question
// asked while it starts is refused there with the account of the demo, which the Auditor then alerts.
func TestDemo_WaitingForADatabaseLeavesNothingInItsLog(t *testing.T) {
	pgBin, err := postgresBin()
	if err != nil {
		t.Skip(err)
	}
	dir, err := os.MkdirTemp("", "demo-wait-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	lock, err := os.Create(filepath.Join(dir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	r := &running{dir: dir, pgBin: pgBin, lock: lock, failed: func(err error) { t.Log(err) }}
	if os.Getuid() == 0 { // as in serve
		u, err := user.Lookup("postgres")
		if err != nil {
			t.Fatal(err)
		}
		uid, _ := strconv.Atoi(u.Uid)
		gid, _ := strconv.Atoi(u.Gid)
		r.owner = &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
		if err := os.Chmod(dir, 0o711); err != nil {
			t.Fatal(err)
		}
	}
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	c, err := r.newCluster(t.Context(), "database", port)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.stop(); err != nil {
			t.Error(err)
		}
	}()
	if err := c.start(t.Context(), "logging_collector=on", "log_destination=csvlog", "log_connections=on",
		"log_directory="+c.logs()); err != nil {
		t.Fatal(err)
	}
	if err := r.stop(); err != nil { // the log is whole after this
		t.Fatal(err)
	}
	logs, err := filepath.Glob(filepath.Join(c.logs(), "*.csv"))
	if err != nil || len(logs) == 0 {
		t.Fatalf("no command log: %v", err)
	}
	for _, name := range logs {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "connection received") {
			t.Errorf("waiting connected to the database:\n%s", b)
		}
	}
}
