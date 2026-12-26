package main_test

// Finding M4 of the security audit of M9: a forged backup must not pass the restore drill. The job records the
// SHA-256, the drill is given it, and the drill also looks at the add-only protection and compares the case, item
// and user rows with the ledger.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (d *drillSite) drillExpecting(t *testing.T, sum string) (int, string, string) {
	t.Helper()
	config := filepath.Join(t.TempDir(), "drill.json")
	writeJSON(t, config, d.config)
	code, out := runEnv(t, nil, "", "restore-drill", "-config", config, "-key", d.key, "-in", d.backup,
		"-report", d.report, "-sha256", sum)
	report := ""
	if raw, err := os.ReadFile(d.report); err == nil {
		report = string(raw)
	}
	return code, out, report
}

func TestRestoreDrill_ComparesTheSHA256ThatIsGiven_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 0)
	d.backup = d.take(t)
	sum := sha256.Sum256(read(t, d.backup))

	report := d.passes(t, nil)
	wantLines(t, report, `^Expected SHA-256: none given`,
		`^Rows against the ledger: compared`)

	d.newTarget(t)
	d.report += ".same"
	code, out, report := d.drillExpecting(t, strings.ToUpper(hex.EncodeToString(sum[:])))
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	wantLines(t, report, `^Result: PASSED$`, `^Expected SHA-256: the same$`)

	d.newTarget(t)
	d.report += ".other"
	code, out, report = d.drillExpecting(t, strings.Repeat("0", 64))
	if code != 1 {
		t.Fatalf("exit code %d, want 1:\n%s", code, out)
	}
	wantLines(t, report, `^Result: FAILED$`, `^Reason: .*SHA-256`)
	if n := tableNames(t, d.restored); n != 0 {
		t.Errorf("a file that is not the one expected was restored: %d tables", n)
	}
}

func TestRestoreDrill_FailsOnRowsThatTheLedgerDoesNotGive_FR_LED_04(t *testing.T) {
	for name, c := range map[string]struct{ change, names string }{
		"a case":     {`UPDATE cases SET court = 'another court' WHERE case_ref = '9/2026'`, `cases`},
		"an item":    {`UPDATE items SET seal_no = 'S-FORGED' WHERE case_ref = '12/2026'`, `items`},
		"an officer": {`UPDATE users SET role = 'lab_manager' WHERE user_id = (SELECT min(user_id) FROM users WHERE role <> 'lab_manager')`, `users`},
		"no trigger": {`ALTER TABLE files DISABLE TRIGGER files_add_only`, `add-only.*files`},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDrillSite(t, 0)
			res, err := d.super.Exec(c.change)
			if err != nil {
				t.Fatal(err)
			}
			if name != "no trigger" {
				if n, err := res.RowsAffected(); err != nil || n == 0 {
					t.Fatalf("the change touched %d rows: %v", n, err)
				}
			}
			d.backup = d.take(t)
			d.fails(t, nil, c.names)
		})
	}
}

func TestJobRecord_TheBackupNamesTheFileItsSizeAndSHA256_NFR_AVL_01(t *testing.T) {
	b := newBackupSite(t)
	state := t.TempDir()
	if code, out := runEnv(t, []string{"STATE_DIRECTORY=" + state}, "umask 077", "backup", "-config", b.config); code != 0 {
		t.Fatalf("backup: %d:\n%s", code, out)
	}
	var r struct {
		File   string `json:"file"`
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(read(t, filepath.Join(state, "backup.json")), &r); err != nil {
		t.Fatal(err)
	}
	made := names(t, b.dir)
	if len(made) != 1 || r.File != made[0] {
		t.Fatalf("record names %q, the folder holds %v", r.File, made)
	}
	content := read(t, filepath.Join(b.dir, r.File))
	sum := sha256.Sum256(content)
	if r.Size != int64(len(content)) || r.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("record %+v, the file has %d bytes, SHA-256 %x", r, len(content), sum)
	}
}
