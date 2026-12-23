package workflow_test

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// Finding B4 of the code review of M6: one hold block that the main server refuses must not stop the blocks of
// the other holds.
func TestSyncHolds_ARefusedBlockDoesNotStopTheOtherHolds_FR_ALR_03(t *testing.T) {
	h := releasable(t)
	h.ready(recvB, an, an)
	h.deliver()
	w := watchOver(t, h)
	alert := w.hold(recvA)
	content := w.signRelease(alert)
	if err := w.labManagerSigns(content); err != nil {
		t.Fatalf("SignRelease: %v", err)
	}
	w.fullCheck()
	w.hold(recvB)
	w.fullCheck()
	// The Auditor officer is switched off on the main server before the release of case A is saved there. The
	// Auditor has not yet received that.
	w.deactivate(au, "Auditor")

	n := w.countBlocks()
	saved, err := w.g.SyncHolds(w.ctx)
	if err == nil {
		t.Fatal("the refused release was not reported")
	}
	// hold.placed of both cases; the release of case A is refused.
	if saved != 2 || w.countBlocks() != n+2 {
		t.Fatalf("SyncHolds saved %d blocks (%v), want hold.placed of both cases", saved, err)
	}
	held, err := workflow.Held(w.ctx, w.app)
	if err != nil || !held[recvA] || !held[recvB] {
		t.Fatalf("Held = %v (%v), want both cases", held, err)
	}
}
