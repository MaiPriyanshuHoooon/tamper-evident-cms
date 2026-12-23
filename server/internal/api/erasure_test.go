package api_test

// F11.2 (FR-RET-02, FR-WF-09): an erasure order is one block with two signatures, made with the addresses that
// every signed action uses.
//
// INTERFACE UNDER TEST
//
//	POST /api/actions/prepare   erasure.ordered by the Lab Manager names two signers, the Lab Manager and then the
//	                            Team Lead of the data; the Team Lead finds it in GET /api/waiting
//	GET /api/cases/record       for the Lab Manager on a closed case "team_leads": [{user_id, name}].
//	                            After the order "status": "erased" and "erasure": {"block", "ground", "order_no"?,
//	                            "method", "media_by", "reason", "files_remaining": files of the case that only
//	                            erased cases name and that are still in the storage}
//	GET /api/cases/report       409 out_of_order after the order
//
// Saving the order removes no file (cms-server erase does, internal/erasuretest).

import (
	"bytes"
	"os"
	"testing"
)

const (
	textOrder = "Court order: erase the files of the case."
	// printf '%s' 'Court order: erase the files of the case.' | sha256sum
	shaOrder = "3524a60ed168f6e6626c6f2ef5b0a302fe81af0660b9c4056ca444abcb6a62dd"
)

type erasureRecord struct {
	Status    string
	TeamLeads []struct {
		UserID string `json:"user_id"`
		Name   string
	} `json:"team_leads"`
	Erasure *struct {
		Block          int64
		Ground, Method string
		OrderNo        string `json:"order_no"`
		MediaBy        string `json:"media_by"`
		Reason         string
		FilesRemaining int `json:"files_remaining"`
	}
}

func TestErasure_TwoSignaturesMakeTheCaseErasedAndOneDoesNot_FR_RET_02_FR_WF_09(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.apply(caseA, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
		map[string]any{"mark": "M-1", "reason": "Kept by court order."},
		map[string]any{"mark": "M-2", "reason": "Kept by court order."}}}, uLM)
	read := func() (r erasureRecord) {
		w.get(uLM, "/api/cases/record"+q(caseA), "record", &r)
		return r
	}
	if r := read(); len(r.TeamLeads) != 1 || r.TeamLeads[0].UserID != uTL {
		t.Errorf("Team Leads offered to the Lab Manager: %+v", r.TeamLeads)
	}

	typ, body := multipartBody(t, "order.pdf", "application/pdf", []byte(textOrder), nil)
	if rec := w.serveReq(request(w.as(uLM), "POST", "/api/files", typ, bytes.NewReader(body))); rec.Code != 200 {
		t.Fatalf("upload the order: %d %s", rec.Code, rec.Body)
	}
	stored := func() int {
		t.Helper()
		list, err := os.ReadDir(w.store.Dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	files := stored()

	data := map[string]any{"ground": "court_order", "reason": "The court ordered it.", "method": "destroy",
		"media_by": "Storage officer R. Singh", "team_lead": uTL, "order_no": "CJM/45/2027", "order": photo(shaOrder)}
	p := w.prepare(uLM, "erasure.ordered", caseA, data)
	before := w.blocks()
	if rec := w.commit(uLM, w.sig(uLM, p)); rec.Code != 200 {
		t.Fatalf("first signature: %d %s", rec.Code, rec.Body)
	}
	if r := read(); w.blocks() != before || r.Status != "closed" || r.Erasure != nil {
		t.Fatalf("after one signature: %d blocks, status %q, erasure %+v", w.blocks()-before, r.Status, r.Erasure)
	}
	waiting := w.waitingFor(uTL).ToSign
	if len(waiting) != 1 || waiting[0].Action != "erasure.ordered" {
		t.Fatalf("waiting for the Team Lead: %+v", waiting)
	}
	if rec := w.commit(uTL, w.sig(uTL, prepared{ID: waiting[0].ID, Content: waiting[0].Content})); rec.Code != 200 {
		t.Fatalf("second signature: %d %s", rec.Code, rec.Body)
	}

	r := read()
	if w.blocks() != before+1 || r.Status != "erased" || r.Erasure == nil {
		t.Fatalf("after two signatures: %d blocks, status %q, erasure %+v", w.blocks()-before, r.Status, r.Erasure)
	}
	e := r.Erasure
	if e.Block == 0 || e.Ground != "court_order" || e.OrderNo != "CJM/45/2027" || e.Method != "destroy" ||
		e.MediaBy != "Storage officer R. Singh" || e.Reason != "The court ordered it." || e.FilesRemaining == 0 {
		t.Errorf("erasure: %+v", e)
	}
	if got := stored(); got != files {
		t.Errorf("saving the order changed the storage: %d files, were %d", got, files)
	}
	w.oneAuditor().deliver()
	w.wantError(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), 409, "out_of_order", "the report of an erased case")
}
