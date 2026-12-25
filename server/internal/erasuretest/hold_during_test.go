package erasuretest

// FR-RET-02, FR-WF-10 (M11 audit S2): a hold placed after the run has asked the Auditor, while it reads the ledger
// or while it removes files, stops the removal.

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// heldAfter connects the run to the Auditor through a line on which a hold of case A is placed just after the
// Auditor has answered the question number n about the holds.
func heldAfter(t *testing.T, s *courttest.Site, n int32) {
	t.Helper()
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	handler := s.Auditor.Handler()
	var asked atomic.Int32
	ts := audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r) // the answer is signed before the hold, and leaves after it
		if r.URL.Path == "/holds" && asked.Add(1) == n {
			s.Hold(t, caseA)
		}
	}), auditor.ServerTLS(server.TLS, main.FP))
	sender, err := feed.New(s.App, ts.URL, feed.ClientTLS(main.TLS, server.FP), &s.Key.PublicKey,
		func() time.Time { return s.Clock.T })
	if err != nil {
		t.Fatal(err)
	}
	s.Guard.Auditor = sender
}

func TestErase_AHoldPlacedAfterTheAuditorWasAskedStopsTheRemoval_FR_RET_02_FR_WF_10(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		asked   int32 // the hold comes after this question about the holds
		removed int
	}{
		"while the run reads the ledger": {asked: 1},
		"after the first removal":        {asked: 2, removed: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := erasedBoth(t)
			heldAfter(t, s, c.asked)
			done, err := s.Guard.Erase(context.Background(), "")
			if !errors.Is(err, workflow.ErrHeld) {
				t.Errorf("err = %v, want one that says what is on hold", err)
			}
			// Both cases name every file, so the hold of one keeps them all.
			if got := len(courttest.Erased) - len(left(t, s.Dir)); got != c.removed {
				t.Errorf("%d files removed, want %d", got, c.removed)
			}
			for _, e := range done {
				if e.Removed != c.removed || e.Removed+e.Left != len(courttest.Erased) {
					t.Errorf("case %s: %d removed and %d still to remove, want %d of %d", e.CaseRef, e.Removed, e.Left,
						c.removed, len(courttest.Erased))
				}
			}
		})
	}
}
