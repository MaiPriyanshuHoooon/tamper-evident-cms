package main_test

// The job says the SHA-256 of the backup it made, and the drill refuses an account that could run programs while it
// restores a file that was tampered with (M7 security audit, B1).

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestBackup_SaysTheSHA256OfTheFile_NFR_AVL_01(t *testing.T) {
	s := newCopySite(t)
	code, out := exe(t, nil, "backup", "-config", s.config)
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	files := names(t, s.dir)
	if len(files) != 1 {
		t.Fatalf("files %v, want one", files)
	}
	data, err := os.ReadFile(s.dir + "/" + files[0])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if want := "SHA-256 " + hex.EncodeToString(sum[:]); !strings.Contains(out, want) {
		t.Fatalf("output does not say %q:\n%s", want, out)
	}
}

func TestRestoreDrill_RefusesAnAccountThatCanRunProgramsOrReadFiles_NFR_SEC_01(t *testing.T) {
	for _, power := range []string{"pg_execute_server_program", "pg_read_server_files", "pg_write_server_files"} {
		t.Run(power, func(t *testing.T) {
			d := newDrill(t)
			d.backup = d.take(t)
			dbtest.LockServer(t) // accounts belong to the whole server
			var random [6]byte
			if _, err := rand.Read(random[:]); err != nil {
				t.Fatal(err)
			}
			role := "drill_test_" + hex.EncodeToString(random[:])
			if _, err := d.restored.Exec(`CREATE ROLE ` + role + ` LOGIN IN ROLE ` + power); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := d.restored.Exec(`REASSIGN OWNED BY ` + role + ` TO postgres; DROP OWNED BY ` + role + `; DROP ROLE ` + role); err != nil {
					t.Error(err)
				}
			})
			if _, err := d.restored.Exec(`GRANT CREATE ON SCHEMA public TO ` + role +
				`; DO $$ BEGIN EXECUTE format('GRANT CREATE, CONNECT ON DATABASE %I TO ` + role + `', current_database()); END $$`); err != nil {
				t.Fatal(err)
			}
			d.config = writeJSON(t, d.reports+"/refused.json",
				map[string]any{"database": urlAs(t, d.target, role), "auditor_key": d.publicKey})
			code, out := d.run(t, nil)
			if code == 0 {
				t.Fatalf("the drill passed:\n%s", out)
			}
			wantLines(t, string(read(t, d.reportTo)), `^Result: FAILED$`, `^Reason: .*`+power)
			if got := tables(t, d.restored); len(got) != 0 {
				t.Fatalf("something was restored: %v", got)
			}
		})
	}
}
