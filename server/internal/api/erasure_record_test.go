package api_test

// F11.2 (FR-RET-02, ADR-037): what the case page says about the files of an erased case when another case names
// them too. It reads the blocks of its own case only.

import (
	"context"
	"strings"
	"testing"
)

func TestErasure_ACaseCountsItsOwnFilesThatAreStillStoredAlsoThoseThatAnotherCaseNames_FR_RET_02(t *testing.T) {
	w := newWorld(t)
	for _, ref := range []string{caseA, caseB} {
		w.toFinalReview(ref, uIO)
		w.release(ref)
	}
	w.apply(caseA, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
		map[string]any{"mark": "M-1", "reason": "Kept by court order."},
		map[string]any{"mark": "M-2", "reason": "Kept by court order."}}}, uLM)
	if _, err := w.store.Put(context.Background(), strings.NewReader(textOrder), "application/pdf", 1<<20, w.now); err != nil {
		t.Fatal(err)
	}
	w.apply(caseA, "erasure.ordered", map[string]any{"ground": "court_order", "reason": "The court ordered it.",
		"method": "destroy", "media_by": "Storage officer R. Singh", "team_lead": uTL, "order_no": "CJM/45/2027",
		"order": photo(shaOrder)}, uLM, uTL)
	remaining := func(what string) int {
		t.Helper()
		var r erasureRecord
		w.get(uLM, "/api/cases/record"+q(caseA), "record", &r)
		if r.Erasure == nil {
			t.Fatalf("%s: no erasure on the record", what)
		}
		return r.Erasure.FilesRemaining
	}
	// Every file that case A names is named by case B too, and each is still stored. The court order is not counted.
	named := w.count(`SELECT count(DISTINCT sha256) FROM case_files WHERE case_ref = $1`, caseA)
	if got := remaining("another case names the files"); got < named || got == 0 {
		t.Errorf("files remaining %d, want every file of the case, at least its %d documents", got, named)
	}

	// Nothing of another case is read for the page.
	tx, err := w.super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE ledger_blocks SET envelope = 'x' WHERE case_ref = $1`, caseB); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	remaining("a block of another case cannot be read")
}
