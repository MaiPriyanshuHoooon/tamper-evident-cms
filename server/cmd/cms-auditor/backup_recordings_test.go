package main_test

// The recordings of the access gateway (FR-GW-01) are in the Auditor's backup and come back from it (D-58).

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestBackup_HoldsTheGatewaysRecordings_FR_ADM_05_FR_GW_01(t *testing.T) {
	s := newCopySite(t)
	if _, err := dbtest.As(t, s.url, "cms_auditor").Exec(`INSERT INTO public.gateway_parts
		(received_at, session, number, file, at, data, sha256, ended) VALUES
		(now(), '1800000000-000001', 1, 'ttyout', 0, 'whoami', sha256('whoami'), false),
		(now(), '1800000000-000001', 1, '', 0, '', sha256(''), true)`); err != nil {
		t.Fatal(err)
	}
	want := contents(t, s.admin)
	dump := write(t, filepath.Join(t.TempDir(), "auditor.dump"), openDump(t, s.key, s.take(t)))
	target, restored := emptyDatabase(t)
	if out, err := exec.Command("pg_restore", "--exit-on-error", "-d", target, dump).CombinedOutput(); err != nil {
		t.Fatalf("pg_restore: %v\n%s", err, out)
	}
	same(t, "restored", want, contents(t, restored))
	if got := list(t, restored, `SELECT count(*)::text FROM public.gateway_parts`); len(got) != 1 || got[0] != "2" {
		t.Errorf("%v parts of recordings in the restored database, want 2", got)
	}
}
