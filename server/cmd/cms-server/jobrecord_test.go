package main_test

// F5.14: each nightly job writes when its last run ended and whether it succeeded, into the folder that systemd
// gives it, where cms-server reads it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// jobRecord reads the record of a job and checks that others can read it and that it is of now.
func jobRecord(t *testing.T, dir, job string) (ok bool) {
	t.Helper()
	path := filepath.Join(dir, job+".json")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("%s: mode %v: the server's account must be able to read it", job, fi.Mode().Perm())
	}
	var r struct {
		Ended time.Time `json:"ended"`
		OK    *bool     `json:"ok"`
	}
	if err := json.Unmarshal(read(t, path), &r); err != nil || r.OK == nil {
		t.Fatalf("%s: %v: %s", job, err, read(t, path))
	}
	if time.Since(r.Ended).Abs() > time.Minute {
		t.Errorf("%s: ended %v, want now", job, r.Ended)
	}
	return *r.OK
}

func TestJobRecord_TheBackupSaysHowItEnded_NFR_AVL_01(t *testing.T) {
	b := newBackupSite(t)
	state := t.TempDir()
	env := []string{"STATE_DIRECTORY=" + state}
	if code, out := runEnv(t, env, "umask 077", "backup", "-config", b.config); code != 0 {
		t.Fatalf("backup: %d:\n%s", code, out)
	}
	if !jobRecord(t, state, "backup") {
		t.Error("a backup that was made is recorded as failed")
	}
	b.configure(t, map[string]any{"dir": filepath.Join(t.TempDir(), "not-mounted")})
	if code, _ := runEnv(t, env, "umask 077", "backup", "-config", b.config); code == 0 {
		t.Fatal("the backup succeeded without its folder")
	}
	if jobRecord(t, state, "backup") {
		t.Error("a failed backup is recorded as a success")
	}
	if left := names(t, state); len(left) != 1 {
		t.Errorf("the state folder holds %v", left)
	}
}

func TestJobRecord_TheNightlyCopySaysHowItEnded_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	state := t.TempDir()
	env := []string{"STATE_DIRECTORY=" + state}
	sha := c.put(t, []byte("abc"))
	if code, out := runEnv(t, env, "", "filecopy", "-config", c.config); code != 0 {
		t.Fatalf("filecopy: %d:\n%s", code, out)
	}
	if !jobRecord(t, state, "filecopy") {
		t.Error("a copy that succeeded is recorded as failed")
	}
	// A copy that differs from the record is a fault that the run reports.
	if err := os.Chmod(filepath.Join(c.second, sha), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.second, sha), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := runEnv(t, env, "", "filecopy", "-config", c.config); code == 0 {
		t.Fatal("filecopy succeeded with a changed copy")
	}
	if jobRecord(t, state, "filecopy") {
		t.Error("a failed copy is recorded as a success")
	}
}

// A run whose end cannot be recorded does not end as if all were well: the page would still show the run before.
func TestJobRecord_ARecordThatCannotBeWrittenFailsTheRun_NFR_AVL_01(t *testing.T) {
	b := newBackupSite(t)
	code, out := runEnv(t, []string{"STATE_DIRECTORY=" + filepath.Join(t.TempDir(), "not-there")}, "", "backup", "-config", b.config)
	if code == 0 || !strings.Contains(out, "record") {
		t.Errorf("exit code %d:\n%s", code, out)
	}
}

func TestUnits_TheNightlyRunsKeepTheirRecordWhereTheServerReadsIt_NFR_AVL_01(t *testing.T) {
	for _, unit := range []string{"cms-backup", "cms-filecopy"} {
		text := string(read(t, filepath.Join("..", "..", "..", "deploy", "systemd", unit+".service")))
		// systemd makes /var/lib/cms-jobs from this, which is where cms-server looks (serve.go).
		if !strings.Contains(text, "\nStateDirectory=cms-jobs\n") {
			t.Errorf("%s: no StateDirectory=cms-jobs", unit)
		}
	}
}
