package users_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// RULES UNDER TEST (M3 review B2): the roles and certificates another package
// (cases.Rebuild) relies on come from signature-checked user blocks only.
//
// API specified by these tests:
//
//	func VerifiedHistory(ctx context.Context, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) (History, error)
//	func (h History) At(n int64, actor string) (User, bool)
//
// blocks are ALL ledger blocks in order (user blocks and others; other actions are ignored, as in Project).
// VerifiedHistory applies the Project rules and runs auth.CheckSignature on every user block at its saved_at
// (as Rebuild does). A refusal wraps users.ErrRefused. It does not read the database.
// At(n, id) is the record of user id as of just before block n: the last record confirmed by a block
// numbered below n. The bool is false when the user did not exist then.

func allBlocks(t *testing.T, conn *sql.DB) []ledger.Block {
	t.Helper()
	rows, err := conn.Query(`SELECT n, coalesce(case_ref, ''), coalesce(case_seq, 0), action_id, alg, code, envelope FROM ledger_blocks ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		if err := rows.Scan(&b.N, &b.CaseRef, &b.CaseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			t.Fatal(err)
		}
		copy(b.Code[:], code)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestVerifiedHistory_AtGivesRecordAsOfBeforeBlock_B2(t *testing.T) {
	e := newEnv(t)
	e.install() // blocks 1-6: u-au active at 4, u-sa at 5, u-lm at 6
	added := e.change(sa, lm, analyst)
	promoted := e.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 10, true})
	moved := e.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 99, true})

	h, err := users.VerifiedHistory(e.ctx, allBlocks(t, e.app), pki().pool, e.lists)
	if err != nil {
		t.Fatal(err)
	}
	want := func(n int64, id string, ok bool, role auth.Role, cert byte) {
		t.Helper()
		u, got := h.At(n, id)
		if got != ok {
			t.Fatalf("At(%d, %s) found = %v, want %v", n, id, got, ok)
		}
		if !ok {
			return
		}
		if u.UserID != id || u.Role != role || u.CertSHA256 != certOf(cert) || !u.Active {
			t.Errorf("At(%d, %s) = %+v, want role %s cert %d active", n, id, u, role, cert)
		}
	}
	want(1, "u-sa", false, "", 0)             // nothing is confirmed before block 1
	want(5, "u-sa", false, "", 0)             // u-sa is confirmed BY block 5: not yet as of just before it
	want(6, "u-sa", true, auth.SuperAdmin, 1) // as of just before block 6
	want(added.N, "u-an", false, "", 0)       // confirmed by block `added`, so not yet before it
	want(added.N+1, "u-an", true, auth.Analyst, 10)
	want(promoted.N, "u-an", true, auth.Analyst, 10) // the promotion is not yet in force before its own block
	want(promoted.N+1, "u-an", true, auth.TeamLead, 10)
	want(moved.N, "u-an", true, auth.TeamLead, 10)
	want(moved.N+1, "u-an", true, auth.TeamLead, 99)
	want(moved.N+100, "u-an", true, auth.TeamLead, 99) // later than every block: the latest record
	want(moved.N, "u-nobody", false, "", 0)
}

func TestVerifiedHistory_IgnoresBlocksOfOtherActions_B2(t *testing.T) {
	e := newEnv(t)
	e.install()
	other, _ := mkContent(t, sa, ledger.Content{Action: "evidence.noted", Actor: "u-sa", Case: "1/2026",
		Data: map[string]any{}, Role: string(auth.SuperAdmin), Time: t0})
	if _, err := ledger.Append(context.Background(), e.app, other, t0); err != nil {
		t.Fatal(err)
	}
	h, err := users.VerifiedHistory(e.ctx, allBlocks(t, e.app), pki().pool, e.lists)
	if err != nil {
		t.Fatalf("a block of another action must be ignored: %v", err)
	}
	if _, ok := h.At(100, "u-sa"); !ok {
		t.Error("u-sa not found")
	}
}

func TestVerifiedHistory_EmptyLedgerKnowsNoOne_B2(t *testing.T) {
	e := newEnv(t)
	h, err := users.VerifiedHistory(e.ctx, nil, pki().pool, e.lists)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.At(1, "u-sa"); ok {
		t.Error("found a user in an empty ledger")
	}
}

// The attack of B2: junk signatures on a user.proposed + user.confirmed pair that
// makes an analyst an active io. Project accepts the shape; VerifiedHistory must refuse.
func TestVerifiedHistory_JunkSignaturesRefused_B2(t *testing.T) {
	e := newEnv(t)
	e.install()
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	sp, pid := mk(t, "user.proposed", sa, rec{"u-an", "Analyst One", auth.IO, 10, true}.data())
	sp.Signatures[0].Sig = "CCCC"
	sc, _ := mk(t, "user.confirmed", lm, confirmData(pid))
	sc.Signatures[0].Sig = "CCCC"
	for _, s := range []ledger.Signed{sp, sc} {
		if _, err := ledger.AppendChecked(e.ctx, e.app, s, t0, accept); err != nil {
			t.Fatal(err)
		}
	}
	blocks := allBlocks(t, e.app)
	if _, err := users.Project(blocks); err != nil {
		t.Fatalf("setup: Project must accept the forged pair (it checks no signatures): %v", err)
	}
	if _, err := users.VerifiedHistory(e.ctx, blocks, pki().pool, e.lists); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
}

func TestVerifiedHistory_UntrustedRootRefused_B2(t *testing.T) {
	e := newEnv(t)
	e.install()
	if _, err := users.VerifiedHistory(e.ctx, allBlocks(t, e.app), otherRoots(t), e.lists); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
}

func TestVerifiedHistory_BreakingTheRulesRefused_B2(t *testing.T) {
	e := newEnv(t)
	e.install()
	// A really signed proposal by an analyst-less outsider is refused by the project rules, not the signature.
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	s, _ := mk(t, "user.proposed", unknown("u-x", auth.Analyst, 50), rec{"u-y", "Y", auth.IO, 51, true}.data())
	if _, err := ledger.AppendChecked(e.ctx, e.app, s, t0, accept); err != nil {
		t.Fatal(err)
	}
	if _, err := users.VerifiedHistory(e.ctx, allBlocks(t, e.app), pki().pool, e.lists); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
}
