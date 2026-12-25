package main_test

// The sign-ins on the Auditor's own pages (public.page_sessions) are not records and do not leave the server: the
// account that makes the backup sees none of their rows, and a backup holds none (D-58).

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestBackup_HoldsNoSignInOfTheAuditorsPages_FR_ADM_05(t *testing.T) {
	s := newCopySite(t)
	app := dbtest.As(t, s.url, "cms_auditor")
	if _, err := app.Exec(`INSERT INTO public.page_sessions (id_hash, user_id, created, last_seen, csrf, user_block)
		VALUES (decode(repeat('ab', 32), 'hex'), 'fictional', now(), now(), 'fictional-csrf', 1)`); err != nil {
		t.Fatal(err)
	}
	const count = `SELECT count(*)::text FROM public.page_sessions`
	if got := list(t, app, count); !slices.Equal(got, []string{"1"}) {
		t.Fatalf("the server itself reads %v sessions, want 1", got)
	}
	if got := list(t, dbtest.As(t, s.url, backupRole), count); !slices.Equal(got, []string{"0"}) {
		t.Errorf("the backup account reads %v sessions, want none", got)
	}
	path := s.take(t)
	dump := openDump(t, s.key, path)
	toc := exec.Command("pg_restore", "-l")
	toc.Stdin = strings.NewReader(string(dump))
	out, err := toc.CombinedOutput()
	if err != nil {
		t.Fatalf("pg_restore -l: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "TABLE DATA public page_sessions ") {
		t.Error("the backup holds the data of page_sessions")
	}
	target, restored := emptyDatabase(t)
	if b, err := exec.Command("pg_restore", "--exit-on-error", "-d", target,
		write(t, t.TempDir()+"/auditor.dump", dump)).CombinedOutput(); err != nil {
		t.Fatalf("pg_restore: %v\n%s", err, b)
	}
	if got := list(t, restored, count); !slices.Equal(got, []string{"0"}) {
		t.Errorf("the restored database holds %v sessions, want the empty table", got)
	}
}
