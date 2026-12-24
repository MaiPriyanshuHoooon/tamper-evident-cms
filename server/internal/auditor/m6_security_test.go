package auditor_test

// The findings A1 to A11 of the security audit of M6 (docs/08-reviews/M6-auditor.md).

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// poisoned is a user whose name no database can store.
var poisoned = audittest.Actor{ID: "u-new", Role: auth.Analyst, Cert: 90}

// poison adds a proposal and a confirmation of such a user to the chain, and gives the two blocks.
func (s *site) poison() []ledger.Block {
	s.c.At = s.clk.Now()
	n := len(s.c.Blocks)
	s.c.Confirm(audittest.LM, s.c.Propose(audittest.SA, poisoned, "A\x00B", true))
	return s.c.Blocks[n:]
}

// A1: a signed record that cannot be stored, put into the main database, is a difference. The comparison still
// finds what else was changed, and once it is put right the holds can end.
func TestCompare_ASignedRecordThatCannotBeStoredDoesNotEndTheComparison_M6_A1(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	n := len(s.c.Blocks)
	for _, b := range s.poison() {
		insertMainBlock(t, s.main, b)
	}
	s.tamper(t, changeSeal, caseA)
	res, err := s.aud.Compare(context.Background(), s.ro)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if !inTable(res, "ledger_blocks") || !inTable(res, "items") {
		t.Fatalf("differences %+v, want the added blocks and the changed item", res.Differences)
	}
	s.wantHeld(t, "", caseA)
	restore()
	s.c.Blocks = s.c.Blocks[:n] // the officers' next blocks follow what both servers hold
	s.clean(t)
	s.check(t)
	alert := s.holds(t)[0].Alert
	s.writeRecord(t, alert)
	s.release(t, alert)
	s.release(t, alert)
	s.wantHeld(t)
}

// A1: such a record already in the Auditor's own copy (taken before the rule) is a difference that holds the
// whole ledger once. The rest is still compared, and after a full check the officers can end the hold.
func TestCompare_AStoredRecordWhoseRowsCannotBeWrittenHoldsAndCanBeReleased_M6_A1(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for _, b := range s.poison() {
		insertMainBlock(t, s.main, b)
		asReplica(t, s.admin, func(tx *sql.Tx) {
			if _, err := tx.Exec(`INSERT INTO blocks (n, alg, code, envelope, received_at, action_id) VALUES ($1, $2, $3, $4, $5, $6)`,
				b.N, b.Alg, b.Code[:], b.Envelope, s.clk.Now(), b.ActionID); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`INSERT INTO receipts (n, alg, code, received_at, late, sig) VALUES ($1, $2, $3, $4, false, $3)`,
				b.N, b.Alg, b.Code[:], s.clk.Now()); err != nil {
				t.Fatal(err)
			}
		})
	}
	s.compare(t)
	s.wholeHeld(t)
	s.wantHeld(t, "")
	if res := s.check(t); len(res.Differences) != 1 {
		t.Fatalf("full check: %+v, want only the record that cannot be worked out", res.Differences)
	}
	// The rest is still compared.
	restore := s.backup(t)
	s.tamper(t, changeSeal, caseA)
	if res := s.compare(t); !inTable(res, "items") {
		t.Fatalf("differences %+v, want the changed item", res.Differences)
	}
	s.wantHeld(t, "", caseA)
	restore()
	s.check(t)
	for _, h := range s.holds(t) {
		s.writeRecord(t, h.Alert)
		s.release(t, h.Alert)
	}
	s.wantHeld(t)
	// It holds nothing again.
	s.check(t)
	s.compare(t)
	s.wantHeld(t)
}

// takeBlock puts a block straight into the Auditor's copy, as one stored before the rule of its texts was.
func (s *site) takeBlock(t *testing.T, b ledger.Block, received time.Time) {
	t.Helper()
	asReplica(t, s.admin, func(tx *sql.Tx) {
		if _, err := tx.Exec(`INSERT INTO blocks (n, alg, code, envelope, received_at, action_id) VALUES ($1, $2, $3, $4, $5, $6)`,
			b.N, b.Alg, b.Code[:], b.Envelope, received, b.ActionID); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO receipts (n, alg, code, received_at, late, sig) VALUES ($1, $2, $3, $4, false, $3)`,
			b.N, b.Alg, b.Code[:], received); err != nil {
			t.Fatal(err)
		}
	})
}

// A2: a stored record that the database cannot read as JSON does not stop the audit log on its way.
func TestPostEvents_AStoredRecordWithANULDoesNotStopTheAuditLog_M6_A2(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := linkTo(t, s.aud)
	n := len(s.c.Blocks)
	l.stored(t, overdueEvent(1, n)) // the first alert of an outage
	s.c.At = s.clk.Now()
	s.c.Propose(audittest.SA, poisoned, "A\x00B", true)
	s.takeBlock(t, s.c.Blocks[n], s.clk.Now())
	// The next entry looks at the records since that alert, the proposal among them.
	l.stored(t, overdueEvent(2, n+2))
	if got := len(auditLog(t, s.aud)); got != 2 {
		t.Fatalf("%d entries in the audit log, want 2", got)
	}
	// That record arrived in time, so the outage had ended.
	if got := ofKind(s.alerts(t), auditor.AlertReceiptOverdue); len(got) != 2 {
		t.Fatalf("alerts %+v, want a second one", got)
	}
}

// A2: an alert about a late record that cannot be made does not refuse the entries, and is not silent.
func TestPostEvents_AnOverdueAlertThatFailsKeepsTheEntriesAndIsAlerted_M6_A2(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if _, err := s.admin.Exec(`ALTER TABLE alerts ADD CONSTRAINT no_overdue CHECK (kind <> 'receipt_overdue') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	l := linkTo(t, s.aud)
	l.stored(t, overdueEvent(1, len(s.c.Blocks)+1))
	if got := len(auditLog(t, s.aud)); got != 1 {
		t.Fatalf("%d entries in the audit log, want 1", got)
	}
	got := ofKind(s.alerts(t), auditor.AlertAuditLog)
	if len(got) != 1 || !strings.Contains(got[0].Reason, "waited") {
		t.Fatalf("alerts %+v, want one that says the alert about the late record could not be made", got)
	}
}

// A2: an alert that names text the database cannot read as JSON does not stop the later checks.
func TestCompare_AnAlertThatNamesANULDoesNotStopTheNextCheck_M6_A2(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t) // a check that a later one is judged against
	if _, err := s.admin.Exec(`INSERT INTO alerts (time, kind, detail, after_check) VALUES ($1, 'mismatch', $2, 0)`,
		s.clk.Now(), `[{"table":"ledger_blocks","case":"1\u0000","what":"added"}]`); err != nil {
		t.Fatal(err)
	}
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	s.wantHeld(t, caseA)
	s.check(t)
}
