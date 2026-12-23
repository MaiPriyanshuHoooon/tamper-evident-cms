package api_test

// The server holds a limited number of connections, so no save may hold one while it waits for a second: with
// every other one taken, that waits for ever. A pool of one connection shows it. And a refusal that could not be
// recorded is answered 500, whatever the method (M7 security audit, A2; FR-LOG-01).

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestSaves_NeedOneConnectionOnly_NFR_AVL(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.app.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	w.ctx = ctx
	p := w.userBlock("user.proposed", uSA, w.userRecord(uIO2))
	w.userBlock("user.confirmed", uLM, map[string]any{"proposal": p})
	w.register("71/2026", uIO, caseOpts{})
	w.accept("71/2026", "urgent")
}

func TestAuditLog_ARefusalThatCannotBeRecordedIsAnswered500_FR_LOG_01(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	l := w.as(uSA)
	if _, err := w.super.Exec(`REVOKE INSERT ON audit_queue FROM cms_app`); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "POST", "PUT"} {
		rec := w.serveReq(request(l, method, "/api/nothing", "", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500", method, rec.Code)
		}
	}
}
