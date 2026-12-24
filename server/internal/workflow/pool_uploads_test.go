package workflow_test

// Receiving an uploaded item reads its file again, and the record of the file is in the database. That must not
// wait for a second connection while one is held (M7 security audit, A2).

import (
	"context"
	"testing"
	"time"
)

func TestReceipt_AnUploadedItemNeedsOneConnectionOnly_NFR_AVL(t *testing.T) {
	e := newEnv(t)
	h := newGuarded(e)
	e.ready(recvA, an, an)
	h.network(true)
	e.app.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(e.ctx, 30*time.Second)
	defer cancel()
	if _, err := h.g.Apply(ctx, dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))), now); err != nil {
		t.Fatalf("items.received: %v", err)
	}
}
