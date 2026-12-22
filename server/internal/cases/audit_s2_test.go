package cases_test

import (
	"crypto/rand"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// M3 security audit, finding S2 (docs/08-reviews/M3-intake.md). cases.Rebuild must run ledger.CheckChain on
// all blocks before it projects, and refuse with cases.ErrRefused when it fails, writing no row.
// (The chain check itself is specified in ledger/chain_test.go.)
//
// The audit's scenario is a validly signed registration at head+1 whose envelope n is 999, prev is zeros,
// code is random and action_id is wrong. Each mutation is also tried alone, on a block of an action that
// does not depend on the photograph format (a session note), so those tests do not depend on finding S3.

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
// The case_ref and case_seq columns match the envelope (NULL when the content has no case).
func (e env) insertRaw(s ledger.Signed, o chainOpts, caseRef string, caseSeq int64) {
	e.t.Helper()
	env := ledger.Envelope{N: o.envN, CaseSeq: caseSeq, Content: s.Content, SavedAt: now, Session: s.Session, Signatures: s.Signatures, Prev: o.prev}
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
	var ref, seq any
	if caseRef != "" {
		ref, seq = caseRef, caseSeq
	}
	if _, err := e.app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		o.colN, ref, seq, actionID, b.Alg, code[:], b.Envelope); err != nil {
		e.t.Fatalf("raw insert: %v", err)
	}
}

func rnd32(t *testing.T) (out [32]byte) {
	t.Helper()
	if _, err := rand.Read(out[:]); err != nil {
		t.Fatal(err)
	}
	return out
}

type chainMutation struct {
	name   string
	mutate func(t *testing.T, h chainHead, o *chainOpts)
}

var chainMutations = []chainMutation{
	{"control: nothing wrong", func(t *testing.T, h chainHead, o *chainOpts) {}},
	{"wrong n in the envelope", func(t *testing.T, h chainHead, o *chainOpts) { o.envN = 999 }},
	{"gap in n", func(t *testing.T, h chainHead, o *chainOpts) { o.envN, o.colN = h.n+2, h.n+2 }},
	{"prev is zeros", func(t *testing.T, h chainHead, o *chainOpts) { o.prev = [32]byte{} }},
	{"prev is random", func(t *testing.T, h chainHead, o *chainOpts) { o.prev = rnd32(t) }},
	{"code is random", func(t *testing.T, h chainHead, o *chainOpts) { c := rnd32(t); o.code = &c }},
	{"action_id is not the content id", func(t *testing.T, h chainHead, o *chainOpts) { o.actionID = "not-the-content-id" }},
	{"the audit scenario: n 999, prev zeros, random code, wrong action_id", func(t *testing.T, h chainHead, o *chainOpts) {
		c := rnd32(t)
		o.envN, o.prev, o.code, o.actionID = 999, [32]byte{}, &c, "not-the-content-id"
	}},
}

func (m chainMutation) isControl() bool { return m.name == "control: nothing wrong" }

func (e env) opts(m chainMutation) chainOpts {
	h := e.head()
	o := chainOpts{envN: h.n + 1, colN: h.n + 1, prev: h.code}
	m.mutate(e.t, h, &o)
	return o
}

func (e env) noteSigned() ledger.Signed {
	e.t.Helper()
	id, _ := ledger.NewID()
	content, err := ledger.Content{Action: "evidence.noted", Actor: io1.ID, Data: map[string]any{}, ID: id, Role: string(io1.Role), Time: now}.Bytes()
	if err != nil {
		e.t.Fatal(err)
	}
	return ledger.Signed{Content: content, Session: 1}
}

func TestRebuild_RefusesBrokenChainOfSessionBlock_S2(t *testing.T) {
	for _, m := range chainMutations {
		t.Run(m.name, func(t *testing.T) {
			e := newEnv(t)
			e.insertRaw(e.noteSigned(), e.opts(m), "", 0)
			err := e.rebuildRegistrations()
			if m.isControl() {
				if err != nil {
					t.Fatalf("a sound ledger must rebuild: %v", err)
				}
				return
			}
			if !errors.Is(err, cases.ErrRefused) {
				t.Fatalf("err = %v, want ErrRefused", err)
			}
			if n := e.count("cases") + e.count("items") + e.count("case_files"); n != 0 {
				t.Errorf("%d rows written by a refused rebuild", n)
			}
		})
	}
}

// The audit's scenario with a registration. Both the sound and the forged variant need the registration to
// be accepted at all, so the control also guards against the test passing for the wrong reason (S3 changes
// the photograph format that regData uses).
func TestRebuild_RefusesForgedRegistrationWithBrokenChain_S2(t *testing.T) {
	for _, m := range chainMutations {
		t.Run(m.name, func(t *testing.T) {
			e := newEnv(t)
			e.storeFiles()
			e.mustRegister(io1, "311/2026", regData())
			dropRows(t, e.super)
			e.insertRaw(regSigned(t, io1, "5/2026", regData()), e.opts(m), "5/2026", 1)
			err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists)
			if m.isControl() {
				if err != nil {
					t.Fatalf("a sound ledger must rebuild: %v", err)
				}
				if got := e.count("cases"); got != 2 {
					t.Errorf("control: %d cases rebuilt, want 2", got)
				}
				return
			}
			if !errors.Is(err, cases.ErrRefused) {
				t.Fatalf("err = %v, want ErrRefused", err)
			}
			if n := e.count("cases") + e.count("items") + e.count("case_files"); n != 0 {
				t.Errorf("%d rows written by a refused rebuild", n)
			}
		})
	}
}
