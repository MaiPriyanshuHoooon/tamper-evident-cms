package api_test

// Preparing a new user checks the certificate against the list of cancelled DSCs while the records are read. It
// must not wait for a second connection while it holds one (M7 security audit, A2).

import (
	"context"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestUserChange_PreparingANewUserNeedsOneConnectionOnly_NFR_AVL(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.newOfficer("u-new", "New Analyst", auth.Analyst)
	w.as(uSA)
	w.app.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	w.ctx = ctx
	// Waited for apart: a request that waits for a second connection may never give up.
	answered := make(chan int, 1)
	go func() {
		answered <- w.tryPrepareUser(uSA, propose("u-new", "New Analyst", auth.Analyst, w.chain("u-new"), true)).Code
	}()
	select {
	case code := <-answered:
		if code != 200 {
			t.Fatalf("status %d, want 200", code)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("no answer with one connection: the request waits for a second one")
	}
}
