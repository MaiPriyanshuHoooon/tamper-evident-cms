package api_test

// Reading an acting appointment reads lists of cancelled certificates too. It must not wait for a second
// connection while it holds one (M7 security audit, A2).

import (
	"context"
	"testing"
	"time"
)

func TestActing_ReadingAnAppointmentNeedsOneConnectionOnly_NFR_AVL(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.appoint(uAN2, uTL)
	from, _ := w.actingTimes(w.now)
	w.at(from)
	w.as(uAN2)
	w.app.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	w.ctx = ctx
	// Waited for apart: a request that waits for a second connection may never give up.
	answered := make(chan meActing, 1)
	go func() { answered <- w.me(uAN2) }()
	select {
	case got := <-answered:
		if a := got.Acting; a == nil || a.For != uTL {
			t.Fatalf("me says acting %+v", a)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("no answer with one connection: the request waits for a second one")
	}
}
