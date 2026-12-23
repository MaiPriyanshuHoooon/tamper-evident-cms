package main_test

// The restore drill checks the restored audit log against the signed checkpoints (M7 security audit, B2).

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// signedLog puts one entry into the Auditor's audit log and signs a checkpoint that states it.
func signedLog(t *testing.T, s *copySite) {
	t.Helper()
	key, err := auditor.LoadKey(s.signingKey)
	if err != nil {
		t.Fatal(err)
	}
	aud := auditor.New(dbtest.As(t, s.url, "cms_auditor"), key, (&audittest.Clock{T: audittest.Time}).Now, nil)
	rec := httptest.NewRecorder()
	aud.Officers().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/releases/1%2F2026", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("a call without a certificate: %d", rec.Code)
	}
	mainURL, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	// The main database here is empty, so the check finds differences; the checkpoint is signed all the same.
	if _, err := aud.Check(context.Background(), dbtest.As(t, mainURL, "cms_auditor_ro")); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreDrill_ChecksTheAuditLogAgainstTheCheckpoint_NFR_AVL_01(t *testing.T) {
	d := newDrill(t)
	signedLog(t, d.copySite)
	d.backup = d.take(t)
	if code, out := d.run(t, nil); code != 0 {
		t.Fatalf("an honest backup: exit code %d:\n%s", code, out)
	}
	wantLines(t, string(read(t, d.reportTo)), `^Audit log: 1 entries; the newest checkpoint that states it names 1$`)

	forged := newDrill(t)
	signedLog(t, forged.copySite)
	tx, err := forged.admin.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, q := range []string{`SET LOCAL session_replication_role = replica`, `DELETE FROM audit_log`, `DELETE FROM audit_heads`} {
		if _, err := tx.ExecContext(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	forged.backup = forged.take(t)
	code, out := forged.run(t, nil)
	if code == 0 {
		t.Fatalf("the drill passed an emptied audit log:\n%s", out)
	}
	wantLines(t, string(read(t, forged.reportTo)), `^Result: FAILED$`, `^Reason: .*audit log`)
}
