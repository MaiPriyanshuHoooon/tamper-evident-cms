package main_test

// The key that opens backups is a secret: a file that others may use is refused (M7 security audit, C1;
// NFR-SEC-01).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupOpen_RefusesAKeyThatOthersCanRead_NFR_SEC_01(t *testing.T) {
	b := newBackupSite(t)
	ok(t, "backup", "-config", b.config)
	in := filepath.Join(b.dir, names(t, b.dir)[0])
	if err := os.Chmod(b.key, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "dump")
	code, msg := run(t, "backup-open", "-key", b.key, "-in", in, "-out", out)
	if code == 0 || !strings.Contains(msg, "only its owner") {
		t.Fatalf("exit code %d: %s", code, msg)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a dump was written: %v", err)
	}
}
