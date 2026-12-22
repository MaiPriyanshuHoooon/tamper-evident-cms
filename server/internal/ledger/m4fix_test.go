package ledger_test

// M4 review fixes (docs/08-reviews/M4-workflow.md N4, S7, S11; D-29): more prefixes that the plain Append refuses, and a
// limit of 1 MiB on the content of one block. New name: ledger.ErrTooLarge.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestAppend_RefusesHoldAndOtherSystemActions_FR_WF_10(t *testing.T) {
	conn := scratchDB(t)
	for _, action := range []string{"hold.placed", "hold.released", "incident.restored", "maintenance.opened",
		"revocation.imported", "erasure.ordered"} {
		if _, err := ledger.Append(context.Background(), conn, caseActionSigned(t, action), fixedTime); err == nil {
			t.Errorf("Append accepted %s", action)
		}
		if _, err := ledger.AppendChecked(context.Background(), conn, caseActionSigned(t, action), fixedTime, nil); err == nil {
			t.Errorf("AppendChecked with a nil check accepted %s", action)
		}
	}
	// Names that only start alike are not refused.
	for _, action := range []string{"holding.add", "incidents.add"} {
		if _, err := ledger.Append(context.Background(), conn, caseActionSigned(t, action), fixedTime); err != nil {
			t.Errorf("%s was refused: %v", action, err)
		}
	}
}

// sized is a session block whose content is exactly n bytes.
func sized(t *testing.T, n int) ledger.Signed {
	t.Helper()
	build := func(pad int) []byte {
		id, err := ledger.NewID()
		if err != nil {
			t.Fatal(err)
		}
		c, err := ledger.Content{Action: "usernote.add", Actor: "officer-1", Data: map[string]any{"text": strings.Repeat("a", pad)},
			ID: id, Role: "io", Time: fixedTime}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := build(n - len(build(0)))
	if len(c) != n {
		t.Fatalf("content is %d bytes, want %d", len(c), n)
	}
	return ledger.Signed{Content: c, Session: 1}
}

func TestAppend_ContentOverOneMiBIsRefused_FR_LED_01(t *testing.T) {
	conn := scratchDB(t)
	ctx := context.Background()
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	const limit = 1 << 20
	ways := map[string]func(s ledger.Signed) error{
		"Append": func(s ledger.Signed) error { _, err := ledger.Append(ctx, conn, s, fixedTime); return err },
		"AppendChecked": func(s ledger.Signed) error {
			_, err := ledger.AppendChecked(ctx, conn, s, fixedTime, accept)
			return err
		},
		"AppendAllChecked": func(s ledger.Signed) error {
			_, err := ledger.AppendAllChecked(ctx, conn, []ledger.Signed{sized(t, 500), s}, fixedTime, accept)
			return err
		},
	}
	count := func() (n int) {
		if err := conn.QueryRow(`SELECT count(*) FROM ledger_blocks`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for name, save := range ways {
		before := count()
		if err := save(sized(t, limit+1)); !errors.Is(err, ledger.ErrTooLarge) {
			t.Errorf("%s of 1 MiB and one byte: err = %v, want ErrTooLarge", name, err)
		}
		if after := count(); after != before {
			t.Errorf("%s saved %d block(s) of a refused list", name, after-before)
		}
		if err := save(sized(t, limit)); err != nil {
			t.Errorf("%s of exactly 1 MiB: %v", name, err)
		}
	}
}
