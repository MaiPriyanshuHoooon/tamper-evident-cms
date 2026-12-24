package auditor_test

// The findings A1 to A11 of the security audit of M6 (docs/08-reviews/M6-auditor.md).

import (
	"context"
	"database/sql"
	"testing"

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
