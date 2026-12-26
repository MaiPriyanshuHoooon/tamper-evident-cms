package auditor_test

// Finding M2 of the security audit of M9: the Auditor looks at the add-only protection of the main database at
// each comparison and at the full check that closes a window.

import (
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

func TestM2_ProtectionTakenFromTheMainDatabaseIsAlertedAndHeld_FR_AUD_02(t *testing.T) {
	for name, c := range map[string]struct{ change, table, want string }{
		"a right given":   {`GRANT UPDATE, DELETE ON ledger_blocks TO cms_app`, "ledger_blocks", "cms_app"},
		"a trigger off":   {`ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only`, "ledger_blocks", "UPDATE or DELETE"},
		"of a file table": {`ALTER TABLE case_files DISABLE TRIGGER case_files_no_truncate`, "case_files", "TRUNCATE"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.clean(t)
			if _, err := s.main.Exec(c.change); err != nil {
				t.Fatal(err)
			}
			res := s.compare(t)
			if len(res.Differences) != 1 {
				t.Fatalf("differences %+v, want one", res.Differences)
			}
			if d := res.Differences[0]; d.Table != c.table || d.Field != "protection" || !strings.Contains(d.Found, c.want) {
				t.Errorf("difference %+v", d)
			}
			if got := ofKind(s.alerts(t), auditor.AlertMismatch); len(got) != 1 {
				t.Fatalf("alerts %+v, want one", got)
			}
			s.wantHeld(t, "")
		})
	}
}

func TestM2_AWindowIsNotClosedWhileARightStands_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.openWindow(t)
	if _, err := s.main.Exec(`GRANT UPDATE ON ledger_blocks TO cms_app`); err != nil {
		t.Fatal(err)
	}
	s.clk.advance(2 * time.Hour)
	s.end(t)
	s.check(t)
	s.wantHeld(t, "")
	if w := s.windows(t)[0]; !w.Matched.IsZero() {
		t.Fatalf("window %+v, closed with a right given inside it", w)
	}
}
