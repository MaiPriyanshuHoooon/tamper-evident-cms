package ledger_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// The whole envelope has a limit, not only the content: the Auditor refuses a
// larger block, so the main server must never save one (FR-AUD-11, SDS §11).
func TestAppend_RefusesBlockLargerThanTheAuditorTakes_FR_AUD_11(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	u, admin := dbtest.New(t)
	if err := db.Migrate(ctx, admin, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	if ledger.MaxEnvelopeBytes != 2<<20 {
		t.Fatalf("MaxEnvelopeBytes = %d, want 2 MiB (SDS §11)", ledger.MaxEnvelopeBytes)
	}

	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	content, err := ledger.Content{Action: "test.note", Actor: "officer-1", ID: id, Role: "io", Time: at}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	// A certificate field padded so that the first block has exactly the size wanted.
	signed := func(size int) ledger.Signed {
		t.Helper()
		sig := ledger.Signature{By: "officer-1", Certs: []string{""}, CRLs: []string{"BBBB"}, Sig: "CCCC"}
		empty, err := ledger.Envelope{N: 1, Content: content, SavedAt: at, Signatures: []ledger.Signature{sig}}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		sig.Certs = []string{strings.Repeat("A", size-len(empty))}
		return ledger.Signed{Content: content, Signatures: []ledger.Signature{sig}}
	}

	// Refused before the check, which is the slow work done under the ledger lock.
	_, err = ledger.AppendChecked(ctx, app, signed(ledger.MaxEnvelopeBytes+1), at,
		func(context.Context, *sql.Tx, ledger.Block) error {
			t.Error("the check ran for a block that is too large")
			return nil
		})
	if !errors.Is(err, ledger.ErrTooLarge) {
		t.Fatalf("AppendChecked one byte over the limit = %v, want ErrTooLarge", err)
	}
	if _, err := ledger.Append(ctx, app, signed(ledger.MaxEnvelopeBytes+1), at); !errors.Is(err, ledger.ErrTooLarge) {
		t.Fatalf("Append one byte over the limit = %v, want ErrTooLarge", err)
	}
	var n int
	if err := admin.QueryRow(`SELECT count(*) FROM ledger_blocks`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d blocks were saved", n)
	}
	// The limit on the content alone (1 MiB) answers with the same error.
	big, err := ledger.Content{Action: "test.note", Actor: "officer-1", Data: map[string]any{"note": strings.Repeat("a", 1<<20)},
		ID: id, Role: "io", Time: at}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	large := ledger.Signed{Content: big, Signatures: signed(1000).Signatures}
	if _, err := ledger.Append(ctx, app, large, at); !errors.Is(err, ledger.ErrTooLarge) {
		t.Fatalf("Append of content over 1 MiB = %v, want ErrTooLarge", err)
	}

	b, err := ledger.Append(ctx, app, signed(ledger.MaxEnvelopeBytes), at)
	if err != nil {
		t.Fatalf("a block of exactly the limit: %v", err)
	}
	if len(b.Envelope) != ledger.MaxEnvelopeBytes {
		t.Fatalf("test setup: the block is %d bytes", len(b.Envelope))
	}
}
