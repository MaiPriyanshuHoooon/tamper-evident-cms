package auditor_test

// The server holds a limited number of connections, so no check may hold one while it waits for a second: with
// every other one taken, that waits for ever (M7 security audit, A2). A pool of one connection shows it.

import (
	"context"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestReceive_NeedsOneConnectionOnly_NFR_AVL(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case("318/2026", audittest.Registered)
	e.svc.SetMaxOpenConns(1)
	for _, b := range c.Blocks {
		en, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		e.clock.T = en.SavedAt
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		_, err = e.a.Receive(ctx, b.Envelope, e.clock.T)
		cancel()
		if err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
}
