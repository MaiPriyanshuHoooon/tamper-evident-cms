package api_test

// An IO removes a draft of his or her own, with the lock PIN it holds. No ledger record is made; the audit log
// has the request, as for a save (FR-CASE-01, D-35; M5 C22).

import (
	"net/http"
	"testing"
)

func TestDraft_ItsOwnerCanDeleteIt_FR_CASE_01(t *testing.T) {
	w := newWorld(t)
	keep := w.newDraft(uIO, draftOf(w, "77/2026"))
	gone, _ := w.lockedDraft(uIO, devicePIN)
	drafts := func() (n int) {
		if err := w.app.QueryRowContext(w.ctx, `SELECT count(*) FROM drafts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := w.blocks()

	w.wantError(w.call(uIO2, "POST", "/api/drafts/"+gone+"/delete", nil), http.StatusNotFound, "not_found", "another IO")
	if drafts() != 2 {
		t.Fatal("another IO removed a draft")
	}
	rec, e := w.oneEntry(request(w.as(uIO), "POST", "/api/drafts/"+gone+"/delete", "", nil), "delete a draft")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if e != nil && (e["target"] != caseA || e["result"] != "ok" || e["user_id"] != uIO) {
		t.Errorf("audit entry %v", e)
	}
	if drafts() != 1 || w.blocks() != before {
		t.Errorf("%d drafts and %d blocks, want 1 and %d", drafts(), w.blocks(), before)
	}
	w.wantError(w.call(uIO, "GET", "/api/drafts/"+gone, nil), http.StatusNotFound, "not_found", "the removed draft")
	w.wantError(w.call(uIO, "POST", "/api/drafts/"+gone+"/delete", nil), http.StatusNotFound, "not_found", "delete it again")
	if rec := w.call(uIO, "GET", "/api/drafts/"+keep, nil); rec.Code != http.StatusOK {
		t.Errorf("the other draft: %d", rec.Code)
	}
}
