package main_test

// Putting a lost file back reads no database, so it asks for no database password (M7 security audit, C3;
// NFR-AVL-02).

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileRestore_NeedsNoDatabaseEntry_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	sha := c.put(t, []byte("abc"))
	c.copied(t)
	if err := os.Remove(filepath.Join(c.storage, sha)); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, c.config, map[string]any{"storage": c.storage, "second_storage": c.second})
	ok(t, "filerestore", "-config", c.config, "-sha256", sha)
	if got := hashOf(t, filepath.Join(c.storage, sha)); got != sha {
		t.Fatalf("the restored file: %s", got)
	}
	// The nightly copy still needs it.
	if code, out := run(t, "filecopy", "-config", c.config); code == 0 {
		t.Fatalf("filecopy without a database: exit code 0: %s", out)
	}
}
