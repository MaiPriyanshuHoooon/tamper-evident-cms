package auditor_test

// Finding C1 of the code review of the whole system: a line that the main server sends again is the same line when
// what came from the log is the same. What the Auditor works out itself can differ after an update.

import (
	"database/sql"
	"io/fs"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

func TestC1_ALineSentAgainAfterAnUpdateIsNoAlert_FR_ALR_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	s.openWindow(t)
	migration, err := fs.ReadFile(db.Migrations, "0028_hold_lists.sql")
	if err != nil {
		t.Fatal(err)
	}
	const block = `DO $$ BEGIN EXECUTE 'GRANT TRUNCATE ON receipts TO cms_app'; END $$`
	s.byEmergency(t, "e.1", string(migration), block)
	// As a line kept before the marks were: the defaults of the columns.
	asReplica(t, s.admin, func(tx *sql.Tx) {
		if _, err := tx.Exec(`UPDATE public.db_log SET migration = false, touches = '', unreadable = false, not_full = false`); err != nil {
			t.Fatal(err)
		}
	})
	s.byEmergency(t, "e.1", string(migration), block)
	if got := ofKind(s.alerts(t), auditor.AlertLog); len(got) != 0 {
		t.Fatalf("alerts %+v, want none for the same lines", got)
	}
	s.byEmergency(t, "e.1", "SELECT 1")
	if got := ofKind(s.alerts(t), auditor.AlertLog); len(got) != 1 {
		t.Fatalf("alerts %+v, want one for another content", got)
	}
}
