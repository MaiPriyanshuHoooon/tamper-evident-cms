package users_test

import (
	"crypto/rand"
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// M3 security audit, finding S2 (docs/08-reviews/M3-intake.md). users.Rebuild and users.VerifiedHistory must
// run ledger.CheckChain on ALL ledger blocks (not only the user blocks) before they project, and refuse
// with users.ErrRefused when it fails. A refused Rebuild writes no row.
//
// The audit's scenario: a validly signed block added at head+1 whose envelope n is 999, prev is zeros, code
// is random and action_id is wrong. Each mutation below is also tried alone. The forged blocks are a real,
// really signed user.proposed (by u-sa) and user.confirmed (by u-lm) that make analyst u-an an active user,
// so an accepting Rebuild would write that user.

type chainOpts struct {
	envN, colN int64
	prev       [32]byte
	code       *[32]byte
	actionID   string
}

type chainHead struct {
	n    int64
	code [32]byte
}

func (e env) head() chainHead {
	e.t.Helper()
	var h chainHead
	var code []byte
	if err := e.app.QueryRow(`SELECT n, code FROM ledger_blocks ORDER BY n DESC LIMIT 1`).Scan(&h.n, &code); err != nil {
		e.t.Fatal(err)
	}
	copy(h.code[:], code)
	return h
}

// insertRaw adds, as cms_app and in plain SQL, the block for s with the envelope and column values of o.
// It returns the TRUE code of the envelope bytes (what a sound next block names as prev).
func (e env) insertRaw(s ledger.Signed, o chainOpts) [32]byte {
	e.t.Helper()
	env := ledger.Envelope{N: o.envN, Content: s.Content, SavedAt: t0, Session: s.Session, Signatures: s.Signatures, Prev: o.prev}
	b, err := ledger.NewBlock(env)
	if err != nil {
		e.t.Fatal(err)
	}
	code, actionID := b.Code, b.ActionID
	if o.code != nil {
		code = *o.code
	}
	if o.actionID != "" {
		actionID = o.actionID
	}
	if _, err := e.app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES ($1, NULL, NULL, $2, $3, $4, $5)`,
		o.colN, actionID, b.Alg, code[:], b.Envelope); err != nil {
		e.t.Fatalf("raw insert: %v", err)
	}
	return b.Code
}

type chainMutation struct {
	name   string
	mutate func(t *testing.T, h chainHead, o *chainOpts)
}

func rnd(t *testing.T) (out [32]byte) {
	t.Helper()
	if _, err := rand.Read(out[:]); err != nil {
		t.Fatal(err)
	}
	return out
}

var chainMutations = []chainMutation{
	{"wrong n in the envelope", func(t *testing.T, h chainHead, o *chainOpts) { o.envN = 999 }},
	{"gap in n", func(t *testing.T, h chainHead, o *chainOpts) { o.envN, o.colN = h.n+2, h.n+2 }},
	{"prev is zeros", func(t *testing.T, h chainHead, o *chainOpts) { o.prev = [32]byte{} }},
	{"prev is random", func(t *testing.T, h chainHead, o *chainOpts) { o.prev = rnd(t) }},
	{"code is random", func(t *testing.T, h chainHead, o *chainOpts) { c := rnd(t); o.code = &c }},
	{"action_id is not the content id", func(t *testing.T, h chainHead, o *chainOpts) { o.actionID = "not-the-content-id" }},
	{"the audit scenario: n 999, prev zeros, random code, wrong action_id", func(t *testing.T, h chainHead, o *chainOpts) {
		c := rnd(t)
		o.envN, o.prev, o.code, o.actionID = 999, [32]byte{}, &c, "not-the-content-id"
	}},
}

// forgeAnalyst installs the users, then adds a proposal and its confirmation for analyst u-an after them.
// The proposal is built with m applied (nil: sound). The confirmation is sound relative to the proposal's true code.
func forgeAnalyst(t *testing.T, e env, m *chainMutation) {
	t.Helper()
	e.install()
	h := e.head()
	o := chainOpts{envN: h.n + 1, colN: h.n + 1, prev: h.code}
	if m != nil {
		m.mutate(t, h, &o)
	}
	sp, pid := mk(t, "user.proposed", sa, analyst.data())
	trueCode := e.insertRaw(sp, o)
	sc, _ := mk(t, "user.confirmed", lm, confirmData(pid))
	e.insertRaw(sc, chainOpts{envN: o.colN + 1, colN: o.colN + 1, prev: trueCode})
}

func TestRebuild_ControlSoundForgeryHelperIsAccepted_S2(t *testing.T) {
	e := newEnv(t)
	forgeAnalyst(t, e, nil)
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); err != nil {
		t.Fatalf("a sound ledger must rebuild: %v", err)
	}
	if _, ok := find(snapshot(t, e.app), "u-an"); !ok {
		t.Error("control: u-an not rebuilt")
	}
}

func TestRebuild_RefusesBrokenChainAndWritesNothing_S2(t *testing.T) {
	for _, m := range chainMutations {
		t.Run(m.name, func(t *testing.T) {
			e := newEnv(t)
			forgeAnalyst(t, e, &m)
			if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
				t.Fatal(err)
			}
			if err := e.rebuild(e.app); !errors.Is(err, users.ErrRefused) {
				t.Fatalf("want ErrRefused, got %v", err)
			}
			if n := len(snapshot(t, e.app)); n != 0 {
				t.Errorf("%d users written by a refused rebuild, want 0", n)
			}
		})
	}
}

func TestVerifiedHistory_RefusesBrokenChain_S2(t *testing.T) {
	for _, m := range chainMutations {
		t.Run(m.name, func(t *testing.T) {
			e := newEnv(t)
			forgeAnalyst(t, e, &m)
			if _, err := users.VerifiedHistory(e.ctx, allBlocks(t, e.app), pki().pool, e.lists); !errors.Is(err, users.ErrRefused) {
				t.Fatalf("want ErrRefused, got %v", err)
			}
		})
	}
}

func TestVerifiedHistory_ControlSoundChainIsAccepted_S2(t *testing.T) {
	e := newEnv(t)
	forgeAnalyst(t, e, nil)
	h, err := users.VerifiedHistory(e.ctx, allBlocks(t, e.app), pki().pool, e.lists)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.At(1000, "u-an"); !ok {
		t.Error("control: u-an not in the history")
	}
}

// The chain is checked over all blocks, so a case block between user blocks does not break Rebuild.
func TestRebuild_ChainCheckSeesCaseBlocksToo_S2(t *testing.T) {
	e := newEnv(t)
	e.install()
	note, _ := mkContent(t, sa, ledger.Content{Action: "evidence.noted", Actor: "u-sa", Case: "1/2026",
		Data: map[string]any{}, Role: string(sa.Role), Time: t0})
	if _, err := ledger.Append(e.ctx, e.app, note, t0); err != nil {
		t.Fatal(err)
	}
	e.change(sa, lm, analyst)
	before := snapshot(t, e.super)
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); err != nil {
		t.Fatalf("a sound ledger with a case block between user blocks must rebuild: %v", err)
	}
	if after := snapshot(t, e.super); !reflect.DeepEqual(before, after) {
		t.Errorf("rebuilt table differs:\nbefore %+v\nafter  %+v", before, after)
	}
}
