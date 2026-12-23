package main_test

// The job says the SHA-256 of the backup it made. Kept away from the server, it shows later whether a file is the
// one that was made there (M7 security audit, B1): the file alone does not show who made it.

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestBackup_SaysTheSHA256OfTheFile_NFR_AVL_01(t *testing.T) {
	b := newBackupSite(t)
	code, out := run(t, "backup", "-config", b.config)
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	files := names(t, b.dir)
	if len(files) != 1 {
		t.Fatalf("files %v, want one", files)
	}
	data, err := os.ReadFile(b.dir + "/" + files[0])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if want := "SHA-256 " + hex.EncodeToString(sum[:]); !strings.Contains(out, want) {
		t.Fatalf("output does not say %q:\n%s", want, out)
	}
}
