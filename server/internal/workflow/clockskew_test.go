package workflow_test

// The full check (F6.4) and the Auditor run the same rules as Apply over blocks
// that are already saved. A signed time more than ledger.MaxClockSkew from the
// saving is, at the Auditor, a time failure and not a refusal (SDS §3.6 check 6),
// so the rules must tell it apart from every other stale action.
//
// Interface assumed: ledger.ErrClockSkew. It is in the error of such an action
// (errors.Is) from Apply, Rebuild and cases.Register, beside the error each gave
// before. It is not in the error of an action signed before the last step of its
// case, even when that action is also out by more than 11 minutes.

import (
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const skewRef = "90/2026"

// acceptSigned is the Lab Manager's acceptance with its own signed time.
func (e env) acceptSigned(signed time.Time) ledger.Signed {
	e.t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		e.t.Fatal(err)
	}
	c, err := ledger.Content{Action: "case.accepted", Actor: lm.ID, Case: skewRef, Data: acceptData("M-1", "M-2"),
		ID: id, Role: string(lm.Role), Time: signed}.Bytes()
	if err != nil {
		e.t.Fatal(err)
	}
	return ledger.Signed{Content: c, Signatures: []ledger.Signature{sign(e.t, lm.Cert, lm.ID, c)}}
}

func TestApply_SignedTimeOutOfRangeIsItsOwnResult_FR_AUD_11(t *testing.T) {
	e := newEnv(t)
	e.registerReal(skewRef, "urgent")
	refused := func(s ledger.Signed, savedAt time.Time, skew bool) {
		t.Helper()
		before := e.countBlocks()
		_, err := e.applyAt(s, savedAt)
		if !errors.Is(err, workflow.ErrStale) {
			t.Fatalf("Apply = %v, want ErrStale", err)
		}
		if got := errors.Is(err, ledger.ErrClockSkew); got != skew {
			t.Fatalf("errors.Is(%v, ErrClockSkew) = %v, want %v", err, got, skew)
		}
		if e.countBlocks() != before {
			t.Fatal("a refused action saved a block")
		}
	}
	over := ledger.MaxClockSkew + time.Second
	refused(e.acceptSigned(now), now.Add(over), true)  // signed too long before saving
	refused(e.acceptSigned(now), now.Add(-over), true) // signed too long after saving
	// Signed before the last step of the case: not a matter of the 11 minutes,
	// whether the signed time is inside them or outside.
	refused(e.acceptSigned(now.Add(-5*time.Minute)), now, false)
	refused(e.acceptSigned(now.Add(-over)), now, false)
}

// A block already in the ledger, checked again by the same rules.
func TestRebuild_NamesASavedBlockWithSignedTimeOutOfRange_FR_AUD_11(t *testing.T) {
	e := newEnv(t)
	e.registerReal(skewRef, "urgent")
	e.seedAt(e.acceptSigned(now), now.Add(ledger.MaxClockSkew+time.Second))
	e.dropRows()
	err := e.rebuild()
	if !errors.Is(err, workflow.ErrStale) || !errors.Is(err, ledger.ErrClockSkew) {
		t.Fatalf("Rebuild = %v, want ErrStale and ErrClockSkew", err)
	}
}

// Registration has its own path: cases.Register and the rebuild of registrations.
func TestRegister_SignedTimeOutOfRangeIsItsOwnResult_FR_AUD_11(t *testing.T) {
	e := newEnv(t)
	late := now.Add(ledger.MaxClockSkew + time.Second)
	reg := dsc(t, io, skewRef, "case.registered", regReal("urgent"))
	_, err := cases.Register(e.ctx, e.app, reg, late, pki().pool, e.lists)
	if !errors.Is(err, cases.ErrRefused) || !errors.Is(err, ledger.ErrClockSkew) {
		t.Fatalf("Register = %v, want ErrRefused and ErrClockSkew", err)
	}
	e.seedAt(reg, late)
	err = e.rebuild()
	if !errors.Is(err, cases.ErrRefused) || !errors.Is(err, ledger.ErrClockSkew) {
		t.Fatalf("Rebuild = %v, want ErrRefused and ErrClockSkew", err)
	}
}
