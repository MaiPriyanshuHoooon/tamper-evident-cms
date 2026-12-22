package main_test

// The configuration of "cms-server dblog" (FR-ALR-02, SDS §11): a file of its
// own with six entries, all required.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// dblogConfig is a complete configuration. Nothing listens at the Auditor's
// address: the program starts and sends later.
func dblogConfig(t *testing.T) (dir string, config map[string]any) {
	t.Helper()
	dir = t.TempDir()
	file := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cert, leaf := tlsCert(t, nil)
	fp := sha256.Sum256(leaf.Raw)
	return dir, map[string]any{
		"log_dir":             t.TempDir(),
		"place":               filepath.Join(dir, "place"),
		"auditor_url":         "https://" + freeAddress(t),
		"auditor_fingerprint": hex.EncodeToString(fp[:]),
		"tls_cert":            file("tls.crt", pemBytes("CERTIFICATE", leaf.Raw)),
		"tls_key":             file("tls.key", privatePEM(t, cert.PrivateKey)),
	}
}

func writeConfig(t *testing.T, dir string, config map[string]any, mode os.FileMode) string {
	t.Helper()
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "dblog.json")
	if err := os.WriteFile(p, raw, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDblog_StartsAndStops_FR_ALR_02(t *testing.T) {
	dir, config := dblogConfig(t)
	p := &process{cmd: exec.Command(binary, "dblog", "-config", writeConfig(t, dir, config, 0o600)),
		out: &output{}, done: make(chan struct{})}
	p.cmd.Stdout, p.cmd.Stderr = p.out, p.out
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() { _ = p.cmd.Process.Kill(); <-p.done })
	eventually(t, 15*time.Second, "it says that it sends the log", func() bool {
		return p.out.lines("sending the database log") == 1
	})
	p.signal(t)
	p.wantStopped(t, 20*time.Second)
}

func TestDblog_ConfigurationIsRefused_FR_ALR_02(t *testing.T) {
	refused := func(t *testing.T, path, names string) {
		t.Helper()
		code, out := run(t, "dblog", "-config", path)
		if code != 1 || !strings.Contains(out, names) {
			t.Fatalf("exit code %d, want 1 and a message that names %q:\n%s", code, names, out)
		}
	}
	for _, entry := range []string{"log_dir", "place", "auditor_url", "auditor_fingerprint", "tls_cert", "tls_key"} {
		t.Run("no "+entry, func(t *testing.T) {
			dir, config := dblogConfig(t)
			delete(config, entry)
			refused(t, writeConfig(t, dir, config, 0o600), entry)
		})
	}
	for name, tc := range map[string]struct{ entry, value, names string }{
		"a database password is not taken": {"database", "postgres://cms_app:x@/cms", "database"},
		"a short fingerprint":              {"auditor_fingerprint", "abcd", "auditor_fingerprint"},
		"an address without TLS":           {"auditor_url", "http://127.0.0.1:8443", "https"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, config := dblogConfig(t)
			config[tc.entry] = tc.value
			refused(t, writeConfig(t, dir, config, 0o600), tc.names)
		})
	}
	t.Run("a key that others can read", func(t *testing.T) {
		dir, config := dblogConfig(t)
		if err := os.Chmod(config["tls_key"].(string), 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, writeConfig(t, dir, config, 0o600), "tls_key")
	})
	t.Run("a configuration that others can read", func(t *testing.T) {
		dir, config := dblogConfig(t)
		refused(t, writeConfig(t, dir, config, 0o644), "dblog.json")
	})
}
