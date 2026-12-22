package workflow_test

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"reflect"
	"slices"
	"sort"
	"sync"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.10; FR-WF-10; SDS 3.6 check 7, 7 "Hold, incident and release", 10.3 note on holds; D-16).
//
// SRS FR-WF-10: "A case on hold refuses every workflow action until it is released under FR-ALR-04".
// SDS 10.3: "A case on hold refuses every action except the three hold actions (FR-WF-10)". The three are hold.placed,
// incident.restored and hold.released (SDS 10.3 last row of the table, SDS 7). Comments and report downloads are actions of
// the table, so a held case refuses them too (a session action is refused as a DSC action is). Done when (phases/, M4 F4.10):
// "Every action on a held case is refused".
//
// SCOPE. F4.10 is the workflow side only: the hold is READ FROM THE LEDGER. Who places a hold (the Auditor server, from an
// integrity alert), the incident record, the full check and the check of the two release signatures are M6 (FR-AUD, FR-ALR-04)
// and are not tested here. Whole-ledger holds (a hold block with no case, SDS 7 "Whole ledger") are M6 too: the SRS row is about
// a case, and the ledger-wide rule needs the Auditor's list of holds. These tests put the hold blocks into the ledger with a
// permissive AppendChecked, as the Auditor's POST /system-blocks will, and Apply must keep refusing them (D-16 stays).
//
// THE HOLD BLOCKS (SDS 7, 10.3). All three are case blocks (content "case" is the case reference), DSC blocks:
//
//	hold.placed       signed by the Auditor server's own key (SDS 3.1). Content data carries the alert number and the time the
//	                  hold began (SDS 7); workflow reads neither. The tests sign it with the auditor user's certificate, since
//	                  the Auditor server's key is M6.
//	incident.restored signed by the Auditor. A restore does NOT lift the hold; only the release does.
//	hold.released     ONE block with TWO signatures over the same bytes, the Auditor's and the Lab Manager's (SDS 7). The hold ends
//	                  with this block. Workflow checks only the shape (SDS 7 "one signature is not enough"): exactly two
//	                  signatures by two different signers. A block with one signature, or two by the same signer, does not
//	                  end the hold. Role, certificate and signature validity of the two signers are checked by the Auditor (M6).
//
// A case is HELD when its ledger has a hold.placed block with no hold.released block (two distinct signers) after it. A
// second hold.placed after a release holds it again. Blocks of other cases do not count.
//
// API (new):
//
//	var ErrHeld error                       the case is on hold
//	func Actions() []string                 every action name of the rules table, sorted, no duplicates; hold actions are not in it
//	type State struct { ...; Held bool }    set by StateOf; false for every state Next returns
//	func Next(s State, a Action)            if s.Held: an unknown action is still ErrUnknownAction (first), any other action is
//	                                        ErrHeld, before the case-state check. Hold actions stay unknown to Next and Apply.
//	func StateOf(blocks)                    reads the three hold actions: hold.placed sets Held, incident.restored changes nothing,
//	                                        hold.released (two distinct signers) clears it. Case and Items are not changed by them.
//	                                        An action block that follows an unreleased hold.placed is an error wrapping ErrHeld.
//
// APPLY. Under the ledger lock, after the case's blocks are read and before role, content and signature checks: a held case
// refuses every action of the table with ErrHeld and no block is saved. So the order is: unknown action (ErrUnknownAction), then
// hold (ErrHeld), then state, item, role, content, signature. (The kind check, ErrWrongKind, runs before the lock and is not
// pinned relative to the hold.) ApplyAll refuses the whole click when one of its cases is held.
//
// ROWS. There is no hold column in cases (SDS 2.1: "no on_hold column"), so no migration and no row changes: a hold block writes
// no working row, cases.status and last_block keep their values, and Rebuild gives the same rows as the live writes. Rebuild
// refuses a ledger that has an action block after an unreleased hold (ErrHeld) and writes nothing.
//
// EXISTING TESTS CHANGED: none. next_test.go TestNext_UnknownAction_FR_WF_01 still holds ("hold.placed" is unknown to Next).

const holdCaseB = "312/2026"

// holdSigned is a hold block of case ref signed by each of signers over the same bytes (the first one is the actor).
func holdSigned(t testing.TB, ref, action string, signers ...actor) ledger.Signed {
	t.Helper()
	c := content(t, signers[0], ref, action, map[string]any{"alert_no": "A-0001"})
	s := ledger.Signed{Content: c}
	for _, a := range signers {
		s.Signatures = append(s.Signatures, sign(t, a.Cert, a.ID, c))
	}
	return s
}

func (e env) place(ref string) { e.t.Helper(); e.seedAssigned(holdSigned(e.t, ref, "hold.placed", au)) }
func (e env) restore(ref string) {
	e.t.Helper()
	e.seedAssigned(holdSigned(e.t, ref, "incident.restored", au))
}
func (e env) release(ref string) {
	e.t.Helper()
	e.seedAssigned(holdSigned(e.t, ref, "hold.released", au, lm))
}

func (e env) wantHeld(ref string, held bool) workflow.State {
	e.t.Helper()
	s := e.stateOf(ref)
	if s.Held != held {
		e.t.Fatalf("state of %s: Held = %v, want %v (%+v)", ref, s.Held, held, s)
	}
	return s
}

// heldBlock makes a block of the right kind for the action; the actor is any user, since the hold comes first.
func heldBlock(t testing.TB, ref, name string) ledger.Signed {
	t.Helper()
	k, err := workflow.KindOf(name)
	if err != nil {
		t.Fatalf("KindOf(%s): %v", name, err)
	}
	if k == workflow.Session {
		return sess(t, io, ref, name, map[string]any{})
	}
	return dsc(t, lm, ref, name, map[string]any{})
}

// ---------- the list of actions ----------

func TestActions_IsEveryActionOfTheRulesSortedAndHasNoHoldAction_FR_WF_10(t *testing.T) {
	got := workflow.Actions()
	want := slices.Clone(allActions) // the list of SDS 10.3 written out in next_test.go, independent of the rules table
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Actions() = %v, want %v", got, want)
	}
	for _, h := range []string{"hold.placed", "incident.restored", "hold.released"} {
		if slices.Contains(got, h) {
			t.Errorf("Actions() lists %s", h)
		}
	}
}

// ---------- Next: a held state refuses every action ----------

func TestNext_HeldStateRefusesEveryActionInEveryCaseState_FR_WF_10(t *testing.T) {
	caseStates := []workflow.CaseState{workflow.CaseNone, workflow.CaseSubmitted, workflow.CaseRejected, workflow.CaseAccepted,
		workflow.CaseAssigned, workflow.CaseInExamination, workflow.CaseTechReview, workflow.CaseFinalReview, workflow.CaseReleased,
		workflow.CaseResealed, workflow.CaseClosed}
	for _, cs := range caseStates {
		held := workflow.State{Case: cs, Items: both(workflow.ItemReceived), Held: true}
		before := workflow.State{Case: held.Case, Items: maps.Clone(held.Items), Held: true}
		var notRefused []string // the actions not refused with ErrHeld in this case state
		for _, name := range workflow.Actions() {
			if _, err := workflow.Next(held, act(name, "M-1")); !errors.Is(err, workflow.ErrHeld) {
				notRefused = append(notRefused, name)
			}
		}
		if len(notRefused) > 0 {
			t.Errorf("case state %q on hold: not refused with ErrHeld: %v", cs, notRefused)
		}
		// The unknown action is refused as unknown first; the hold actions are not workflow actions.
		for _, name := range []string{"", "bogus.action", "hold.placed", "incident.restored", "hold.released"} {
			if _, err := workflow.Next(held, act(name)); !errors.Is(err, workflow.ErrUnknownAction) {
				t.Errorf("%q in %q on hold: err = %v, want ErrUnknownAction", name, cs, err)
			}
		}
		if !reflect.DeepEqual(held, before) {
			t.Errorf("Next changed its input: %+v -> %+v", before, held)
		}
	}
}

// The control: the same states, not held, do not give ErrHeld and the result is never held.
func TestNext_NotHeldNeverRefusesWithErrHeld_FR_WF_10(t *testing.T) {
	s := st(workflow.CaseAccepted, both(workflow.ItemRegistered))
	for _, name := range workflow.Actions() {
		if out, err := workflow.Next(s, act(name, "M-1")); errors.Is(err, workflow.ErrHeld) || out.Held {
			t.Errorf("%q on a case that is not held: out.Held = %v, err = %v", name, out.Held, err)
		}
	}
}

// ---------- StateOf: the hold is read from the ledger ----------

func TestStateOf_HoldPlacedHoldsAndOnlyTheTwoSignatureReleaseEndsIt_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData()))
	if s := e.wantHeld(caseRef, false); s.Case != workflow.CaseAccepted {
		t.Fatalf("state = %+v, want accepted", s)
	}

	e.place(caseRef)
	if s := e.wantHeld(caseRef, true); s.Case != workflow.CaseAccepted || !reflect.DeepEqual(s.Items, items{"M-1": workflow.ItemRegistered}) {
		t.Fatalf("a hold changed the state: %+v", s)
	}

	e.restore(caseRef) // the restore is not the release (SDS 7)
	e.wantHeld(caseRef, true)

	// One signature is not enough (SDS 7, architecture 6): by the Auditor alone, by the Lab Manager alone, or the same signer twice.
	e.seedAssigned(holdSigned(t, caseRef, "hold.released", au))
	e.wantHeld(caseRef, true)
	e.seedAssigned(holdSigned(t, caseRef, "hold.released", lm))
	e.wantHeld(caseRef, true)
	e.seedAssigned(holdSigned(t, caseRef, "hold.released", au, au))
	e.wantHeld(caseRef, true)

	e.release(caseRef)
	if s := e.wantHeld(caseRef, false); s.Case != workflow.CaseAccepted {
		t.Fatalf("a release changed the case state: %+v", s)
	}

	e.place(caseRef) // a new hold after a release holds the case again
	e.wantHeld(caseRef, true)
}

func TestStateOf_ABlockAfterAnUnreleasedHoldIsAnError_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.place(caseRef)
	e.seedAssigned(dsc(t, lm, caseRef, "case.accepted", acceptData())) // as one with insert rights could
	if _, err := workflow.StateOf(e.caseBlocks(caseRef)); !errors.Is(err, workflow.ErrHeld) {
		t.Fatalf("StateOf: err = %v, want ErrHeld", err)
	}
}

func TestStateOf_AHoldOfOneCaseIsNotAHoldOfAnother_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.register(holdCaseB, "M-1")
	e.place(caseRef)
	e.wantHeld(caseRef, true)
	e.wantHeld(holdCaseB, false)
}

// ---------- Apply: a held case refuses every action ----------

// One database: case A on hold, case B (the same state) not. Every action of the rules, DSC and session, is refused on A with ErrHeld
// and no block; on B the same block is never refused with ErrHeld (so the test cannot pass by refusing everything).
func TestApply_HeldCaseRefusesEveryActionOfTheRules_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	for _, ref := range []string{caseRef, holdCaseB} {
		e.register(ref, "M-1")
		e.mustApply(dsc(t, lm, ref, "case.accepted", acceptData()))
	}
	e.place(caseRef)
	rowsBefore := e.countBlocks()

	for _, name := range workflow.Actions() {
		want := workflow.ErrHeld
		if name == "case.registered" || name == "secret.revealed" {
			want = workflow.ErrUnknownAction // written by cases.Register and RevealSecret, never by Apply
		}
		_, err := e.apply(heldBlock(t, caseRef, name))
		if !errors.Is(err, want) {
			t.Errorf("%s on a held case: err = %v, want %v", name, err, want)
		}
		if _, err := e.apply(heldBlock(t, holdCaseB, name)); errors.Is(err, workflow.ErrHeld) {
			t.Errorf("%s on a case that is not held: err = %v", name, err)
		}
	}
	// The held case has only its blocks from before; whatever the control saved went to case B.
	if n := len(e.caseBlocks(caseRef)); n != 3 { // registered, accepted, hold.placed
		t.Fatalf("the held case has %d blocks, want 3", n)
	}
	if got := e.countBlocks() - rowsBefore; got != len(e.caseBlocks(holdCaseB))-2 {
		t.Fatalf("%d blocks saved in all, but case B has %d new ones", got, len(e.caseBlocks(holdCaseB))-2)
	}
	e.wantHeld(caseRef, true)
}

// The hold comes before the state, item, role, content and signature checks. Each block is refused on case B for its own reason
// (so the reason is real) and on the held case A with ErrHeld, whatever else is wrong with it.
func TestApply_HoldIsCheckedBeforeStateItemRoleAndSignature_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	for _, ref := range []string{caseRef, holdCaseB} {
		e.register(ref, "M-1")
		e.mustApply(dsc(t, lm, ref, "case.accepted", acceptData())) // accepted: items.assigned is the next action
	}
	e.place(caseRef)

	ghost := actor{"u-ghost", auth.TeamLead, 31} // a signature that checks, by someone who is not a user
	good := func(ref string, a actor) ledger.Signed {
		return dsc(t, a, ref, "items.assigned", assignData("M-1", an.ID))
	}
	wrongKey := func(ref string) ledger.Signed {
		b := content(t, tl, ref, "items.assigned", assignData("M-1", an.ID))
		return ledger.Signed{Content: b, Signatures: []ledger.Signature{sign(t, io.Cert, tl.ID, b)}}
	}
	rows := []struct {
		why  string
		make func(ref string) ledger.Signed
		b    error // the refusal on case B; nil when only "some error"
	}{
		{"wrong role", func(ref string) ledger.Signed { return good(ref, lm) }, workflow.ErrRole},
		{"out of order", func(ref string) ledger.Signed { return dsc(t, lm, ref, "report.released", map[string]any{}) }, workflow.ErrOutOfOrder},
		{"unknown item", func(ref string) ledger.Signed { return dsc(t, tl, ref, "items.assigned", assignData("M-9", an.ID)) }, workflow.ErrUnknownItem},
		{"bad data", func(ref string) ledger.Signed { return dsc(t, tl, ref, "items.assigned", itemsData("M-1")) }, workflow.ErrInvalid},
		{"actor is not a user", func(ref string) ledger.Signed { return good(ref, ghost) }, nil},
		{"signed with another officer's key", wrongKey, nil},
	}
	for _, r := range rows {
		_, errB := e.apply(r.make(holdCaseB))
		if errB == nil || errors.Is(errB, workflow.ErrHeld) || (r.b != nil && !errors.Is(errB, r.b)) {
			t.Fatalf("%s on case B: err = %v, want %v", r.why, errB, r.b)
		}
		e.refused(r.make(caseRef), workflow.ErrHeld)
	}
}

// The three hold actions are blocks of the Auditor's route, not of the officers: Apply refuses them on any case, held or not,
// even with the signatures SDS 7 names (D-16).
func TestApply_HoldActionsAreNotWrittenByApply_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.register(holdCaseB, "M-1")
	e.place(caseRef)
	for _, ref := range []string{caseRef, holdCaseB} {
		for _, name := range []string{"hold.placed", "incident.restored", "hold.released"} {
			e.refused(holdSigned(t, ref, name, au, lm), workflow.ErrUnknownAction)
		}
	}
	e.wantHeld(caseRef, true)
	e.wantHeld(holdCaseB, false)
}

// ApplyAll (one click on several cases): one case on hold refuses the click and no case gets a block.
func TestApplyAll_AHeldCaseRefusesTheWholeClick_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(recvA)
	e.acceptedCase(recvB)
	e.place(recvB)
	before := e.countBlocks()
	_, err := e.applyAll(
		dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)),
		dsc(t, tl, recvB, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	if !errors.Is(err, workflow.ErrHeld) {
		t.Fatalf("ApplyAll: err = %v, want ErrHeld", err)
	}
	if got := e.countBlocks(); got != before {
		t.Fatalf("a refused click saved %d block(s)", got-before)
	}
}

// ---------- in the middle of the workflow ----------

// Both cases are assigned and M-1 of each is received. The hold on A keeps its state and rows; B goes on; after the release the
// next action of A in order works.
func TestApply_HoldInTheMiddleKeepsTheStateAndTheNextActionWorksAfterRelease_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	for _, ref := range []string{recvA, recvB} {
		e.ready(ref, an, an)
		e.mustApply(dsc(t, an, ref, "items.received", recvData(false, devEntry("M-1"))))
	}
	rowA, rowB := e.caseRow(recvA), e.caseRow(recvB)
	itemA := e.itemRow(recvA, "M-1")

	e.place(recvA)
	s := e.wantHeld(recvA, true)
	if s.Case != workflow.CaseInExamination || s.Items["M-1"] != workflow.ItemReceived || s.Items["M-2"] != workflow.ItemAssigned {
		t.Fatalf("a hold changed the state: %+v", s)
	}
	if e.caseRow(recvA) != rowA || e.itemRow(recvA, "M-1") != itemA {
		t.Fatal("a hold changed the working rows")
	}

	// The next action in order, by the right role with valid data, is refused only because of the hold.
	imaged := dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC))
	e.refused(imaged, workflow.ErrHeld)
	e.refused(sess(t, io, recvA, "comment.added", map[string]any{"text": "when?"}), workflow.ErrHeld)
	e.restore(recvA)
	e.refused(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)), workflow.ErrHeld) // a restore is not a release

	// Case B is not affected.
	e.mustApply(dsc(t, an, recvB, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	if e.caseRow(recvB) == rowB {
		t.Fatal("case B did not move")
	}

	e.release(recvA)
	e.wantHeld(recvA, false)
	b := e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	if r := e.itemRow(recvA, "M-1"); r.status != "verified" || r.lastBlock != b.N {
		t.Fatalf("item row after the release = %+v, want verified at block %d", r, b.N)
	}
}

// ---------- the ledger lock ----------

// A hold block arrives while comments are being saved: each comment comes before the hold block or is refused after it, and no
// block of an action follows the hold block.
func TestApply_HoldAndActionsRaceEachActionIsBeforeTheHoldOrRefused_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	const n = 8
	hold := holdSigned(t, caseRef, "hold.placed", au)
	comments := make([]ledger.Signed, n)
	for i := range comments {
		comments[i] = sess(t, io, caseRef, "comment.added", map[string]any{"text": "x"})
	}
	errs := make([]error, n)
	var holdN int64
	var holdErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		b, err := ledger.AppendChecked(e.ctx, e.app, hold, now, func(context.Context, *sql.Tx, ledger.Block) error { return nil })
		holdN, holdErr = b.N, err
	}()
	for i := range comments {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.apply(comments[i])
		}()
	}
	wg.Wait()
	if holdErr != nil {
		t.Fatalf("hold block: %v", holdErr)
	}
	saved := 0
	for _, err := range errs {
		switch {
		case err == nil:
			saved++
		case !errors.Is(err, workflow.ErrHeld):
			t.Fatalf("unexpected error: %v", err)
		}
	}
	bs := e.caseBlocks(caseRef)
	if len(bs) != 1+saved+1 { // registered, the comments that won, the hold
		t.Fatalf("case has %d blocks, want %d (%d comments saved)", len(bs), 2+saved, saved)
	}
	if last := bs[len(bs)-1]; last.N != holdN {
		t.Fatalf("a block (n = %d) follows the hold block (n = %d)", last.N, holdN)
	}
	e.refused(sess(t, io, caseRef, "comment.added", map[string]any{"text": "late"}), workflow.ErrHeld)
}

// ---------- the working rows and Rebuild ----------

// A hold writes no row. Rebuild reads the three hold actions: the rows it gives are the live rows, whether the case ends held or not.
func TestRebuild_HoldBlocksInTheMiddleGiveTheSameRowsAsTheLiveWrites_FR_LED_04(t *testing.T) {
	for _, endsHeld := range []bool{false, true} {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.ready(recvB, an, an)
		e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
		e.place(recvA)
		e.restore(recvA)
		e.release(recvA)
		e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
		e.place(recvB) // B is held from here on, with no later action
		if endsHeld {
			e.place(recvA)
		}
		live := e.dump()

		e.dropRows()
		if err := e.rebuild(); err != nil {
			t.Fatalf("endsHeld = %v: Rebuild: %v", endsHeld, err)
		}
		if got := e.dump(); !reflect.DeepEqual(got, live) {
			t.Fatalf("endsHeld = %v: rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", endsHeld, live, got)
		}
		e.wantHeld(recvA, endsHeld)
		e.wantHeld(recvB, true)
	}
}

// An action block after an unreleased hold is one Apply would have refused: Rebuild refuses the ledger and writes nothing.
func TestRebuild_RefusesAnActionBlockAfterAnUnreleasedHold_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	e.accept(recvA, "urgent")
	e.place(recvA)
	e.seedAssigned(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID))) // valid in every other way
	e.refusedRebuildIs(workflow.ErrHeld, "an action after a hold")
}

func TestRebuild_AcceptsTheSameActionAfterTheRelease_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	e.accept(recvA, "urgent")
	e.place(recvA)
	e.release(recvA)
	e.seedAssigned(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if r := e.caseRow(recvA); r.status != "assigned" {
		t.Fatalf("case row = %+v, want assigned", r)
	}
}
