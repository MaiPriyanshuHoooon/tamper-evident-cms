package workflow_test

// F6.17: while a maintenance window is open, the main server saves no case action (ADR-013 #7, ADR-041). It learns
// of the window from the Auditor's signed answer. The window's two texts are saved as blocks of no case.

import (
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// window agrees a maintenance window from one minute ahead for an hour.
func (w watched) window() {
	w.t.Helper()
	from := w.clock.Now().Truncate(time.Second).Add(time.Minute)
	content, err := w.aud.PrepareWindow(w.ctx, auditor.WindowPlan{What: "Update", Workers: "R. Nair",
		From: from, Until: from.Add(time.Hour)}, au.ID)
	if err != nil {
		w.t.Fatalf("PrepareWindow: %v", err)
	}
	if err := w.aud.Sign(w.ctx, content, sign(w.t, au.Cert, au.ID, content)); err != nil {
		w.t.Fatalf("the Auditor's signature: %v", err)
	}
	if err := w.labManagerSigns(content); err != nil {
		w.t.Fatalf("the Lab Manager's signature: %v", err)
	}
}

// forward moves the clock of both servers.
func (w watched) forward(d time.Duration) {
	*w.at = w.at.Add(d)
	w.clock.T = w.clock.T.Add(d)
}

func TestGuard_NoCaseActionIsSavedInAMaintenanceWindow_FR_AUD_10(t *testing.T) {
	w := watchOver(t, releasable(t))
	w.window()
	// Agreed and not yet open: work goes on.
	if err := w.comment(recvA, "before"); err != nil {
		t.Fatalf("before the window: %v", err)
	}
	w.deliver()
	w.forward(2 * time.Minute)
	n := w.countBlocks()
	if err := w.comment(recvA, "inside"); !errors.Is(err, workflow.ErrWindow) {
		t.Fatalf("inside the window: %v, want ErrWindow", err)
	}
	if w.countBlocks() != n {
		t.Fatal("a refused action saved a block")
	}
	// The record of the window itself is saved.
	w.sync(1)
	w.deliver()
	// Also while the Auditor cannot be reached, by the stored answer, until the planned end.
	w.network(true)
	restarted := w.g
	restarted.Auditor = feed.Offline(&w.key.PublicKey)
	if _, err := restarted.Apply(w.ctx, sess(t, io, recvA, "comment.added", comment("y")), *w.at); !errors.Is(err, workflow.ErrWindow) {
		t.Fatalf("with no Auditor: %v, want ErrWindow", err)
	}
	w.network(false)
	w.forward(time.Hour)
	// Signed now: an hour has passed since the other contents of this test.
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	later, err := ledger.Content{Action: "comment.added", Actor: io.ID, Case: recvA, Data: comment("after"), ID: id,
		Role: string(io.Role), Time: w.at.Truncate(time.Second)}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.g.Apply(w.ctx, w.signedIn(ledger.Signed{Content: later, Session: sessPlaceholder}, *w.at), *w.at); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}
