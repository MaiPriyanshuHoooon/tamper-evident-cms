package workflow_test

// F9.6 (D-74, FR-ALR-04): the main server takes a hold.ended block from the Auditor server alone. Its own workflow
// never makes one, and one written into its ledger lifts nothing.

import (
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestOpen_AnEndOfAHoldWrittenByTheMainServerLiftsNothing_FR_ALR_04(t *testing.T) {
	w := watchOver(t, releasable(t))
	w.hold(recvA)
	n := w.countBlocks()
	if _, err := w.g.Apply(w.ctx, w.signedIn(sess(t, au, recvA, "hold.ended", map[string]any{}), *w.at), *w.at); err == nil ||
		w.countBlocks() != n {
		t.Fatalf("the workflow made a hold.ended: %v, %d new blocks", err, w.countBlocks()-n)
	}
	// It names the Auditor server, as the real one does; only the key that signed it is another.
	server := au
	server.ID, server.Role = users.ServerName, "auditor_server"
	w.seedAssigned(holdSigned(t, recvA, "hold.ended", server))
	w.deliverMayFail()
	n = w.countBlocks()
	err := w.comment(recvA, "x")
	if !errors.Is(err, workflow.ErrHeld) && !errors.Is(err, workflow.ErrCheckFailed) {
		t.Fatalf("comment = %v, want ErrHeld or ErrCheckFailed", err)
	}
	if w.countBlocks() != n || !w.auditorHolds(recvA) {
		t.Fatal("the forged end lifted the hold")
	}
	w.failsOpen()
}
