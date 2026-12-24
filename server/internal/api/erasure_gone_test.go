package api_test

// F11.2 (FR-RET-02): a file that was erased with another case is refused in plain words, before anybody signs.

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestErasure_AFileThatIsNoLongerStoredIsRefusedAtPrepareInPlainWords_FR_RET_02(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.apply(caseA, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
		map[string]any{"mark": "M-1", "reason": "Kept by court order."},
		map[string]any{"mark": "M-2", "reason": "Kept by court order."}}}, uLM)
	if _, err := w.store.Put(context.Background(), strings.NewReader(textOrder), "application/pdf", 1<<20, w.now); err != nil {
		t.Fatal(err)
	}
	w.apply(caseA, "erasure.ordered", map[string]any{"ground": "court_order", "reason": "The court ordered it.",
		"method": "destroy", "media_by": "Storage officer R. Singh", "team_lead": uTL, "order_no": "CJM/45/2027",
		"order": photo(shaOrder)}, uLM, uTL)
	// The officer attaches the file again, so that it is one of their own, and prepares before the run.
	if rec := w.upload(uIO, "application/pdf", []byte("abc"), nil); rec.Code != 200 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	early := w.prepare(uIO, "case.registered", caseB, w.registration(caseOpts{photo: shaABC}))
	a := w.oneAuditor()
	a.deliver()
	guard := workflow.Guard{DB: w.app, Auditor: a.sender, Files: w.store, Roots: w.roots, Lists: w.lists,
		Now: func() time.Time { return w.now }}
	if _, err := guard.Erase(w.ctx, ""); err != nil {
		t.Fatal(err)
	}

	refused := func(what string, rec *httptest.ResponseRecorder) {
		t.Helper()
		w.wantError(rec, 422, "file", what)
		for _, words := range []string{"no longer stored", "Attach the file again"} {
			if !strings.Contains(rec.Body.String(), words) {
				t.Errorf("%s: %q does not say %q", what, rec.Body, words)
			}
		}
	}
	refused("prepare", w.tryPrepare(uIO, "case.registered", caseB, w.registration(caseOpts{photo: shaABC})))
	refused("commit of what was prepared before the run", w.commit(uIO, w.sig(uIO, early)))
}
