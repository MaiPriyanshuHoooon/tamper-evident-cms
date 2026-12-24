package api_test

// F11.2 (FR-RET-02): what the officers see before, during and after the erasure job.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestErasure_TheJobIsFollowedOnTheCaseAndAnErasedFileIsNotGivenOrNamed_FR_RET_02(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.apply(caseA, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
		map[string]any{"mark": "M-1", "reason": "Kept by court order."},
		map[string]any{"mark": "M-2", "reason": "Kept by court order."}}}, uLM)
	typ, body := multipartBody(t, "order.pdf", "application/pdf", []byte(textOrder), nil)
	if rec := w.serveReq(request(w.as(uLM), "POST", "/api/files", typ, bytes.NewReader(body))); rec.Code != 200 {
		t.Fatalf("upload the order: %d %s", rec.Code, rec.Body)
	}
	data := map[string]any{"ground": "court_order", "reason": "The court ordered it.", "method": "destroy",
		"media_by": "Storage officer R. Singh", "team_lead": uTL, "order_no": "CJM/45/2027", "order": photo(shaOrder)}
	p := w.prepare(uLM, "erasure.ordered", caseA, data)
	w.commit(uLM, w.sig(uLM, p))
	waiting := w.waitingFor(uTL).ToSign
	if rec := w.commit(uTL, w.sig(uTL, prepared{ID: waiting[0].ID, Content: waiting[0].Content})); rec.Code != 200 {
		t.Fatalf("second signature: %d %s", rec.Code, rec.Body)
	}
	a := w.oneAuditor()
	a.deliver()
	remaining := func() int {
		var r erasureRecord
		w.get(uLM, "/api/cases/record"+q(caseA), "record", &r)
		if r.Erasure == nil {
			t.Fatal("no erasure on the record")
		}
		return r.Erasure.FilesRemaining
	}
	due := remaining()

	guard := workflow.Guard{DB: w.app, Auditor: a.sender, Files: w.store, Roots: w.roots, Lists: w.lists,
		Now: func() time.Time { return w.now }}
	// A run that cannot remove one file: the case shows it, and the audit log has it.
	stuck := filepath.Join(w.dir, shaABC)
	if err := os.Remove(stuck); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stuck, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := guard.Erase(w.ctx, ""); err == nil {
		t.Fatal("the run reported success")
	}
	if got := remaining(); got != 1 || due < 2 {
		t.Errorf("files remaining %d of %d, want 1", got, due)
	}
	if n := w.count(`SELECT count(*) FROM audit_queue WHERE convert_from(event, 'UTF8') LIKE '%case.erase%failed%'`); n != 1 {
		t.Errorf("%d audit events of a run that did not finish, want 1", n)
	}
	if err := os.RemoveAll(stuck); err != nil {
		t.Fatal(err)
	}
	if _, err := guard.Erase(w.ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got := remaining(); got != 0 {
		t.Errorf("files remaining %d after the run", got)
	}

	rec := w.call(uIO, "GET", reportPath(caseA, "M-1"), nil)
	w.wantError(rec, 409, "out_of_order", "the report of an erased case")
	if !strings.Contains(rec.Body.String(), "ordered to be erased") {
		t.Errorf("%q, want the words that the files are ordered to be erased", rec.Body)
	}
	reopen := map[string]any{"items": []any{"M-1"}, "reason": "A new report."}
	w.wantError(w.tryPrepare(uLM, "case.reopened", caseA, reopen), 409, "out_of_order", "reopening an erased case")

	// The fingerprint keeps its row, so a new case could name it: the file has to be there again.
	if rec := w.registerWith(uIO, caseB, shaABC); rec.Code == 200 {
		t.Errorf("a case was registered with an erased file that was not uploaded again")
	}
	if rec := w.upload(uIO, "application/pdf", []byte("abc"), nil); rec.Code != 200 {
		t.Fatalf("upload again: %d %s", rec.Code, rec.Body)
	}
	if rec := w.registerWith(uIO, caseB, shaABC); rec.Code != 200 {
		t.Fatalf("register with the file uploaded again: %d %s", rec.Code, rec.Body)
	}
	a.deliver()
	if _, err := guard.Erase(w.ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stuck); err != nil {
		t.Errorf("the file that the new case names: %v", err)
	}
}
