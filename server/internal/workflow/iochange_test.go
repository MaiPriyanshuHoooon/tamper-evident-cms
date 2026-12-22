package workflow_test

import (
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.13; FR-WF-18, FR-AUTH-03, FR-WF-09, FR-LED-04; SDS 10.3 rows 11 and "any"; ADR-014).
//
// SRS FR-WF-18: "Let the Lab Manager and a new IO sign a change of IO for a case, and let the Team Lead give re-sealing to
// another analyst when the first is absent" (ticket wording). SDS 10.3:
//
//	item.reseal_assigned  DSC  Team Lead              "If the analyst is absent, another analyst re-seals. The reason"
//	items.resealed        DSC  "The item's analyst, or the one named for re-sealing"
//	case.io_changed       DSC  "Lab Manager and the new IO"   "The reason. The old IO loses access"
//
// FR-AUTH-03: "An IO acts only on their own cases, and an analyst only on their own items". state.go is already built and tested
// (next_test.go, roles_test.go) and is NOT changed by these tests. No migration: cases.io and items.analyst exist.
//
// API (new): none. Everything is tested through Apply and Rebuild. What F4.13 adds is the data checks (checkContent), the working
// rows (writeDecision), the two hooks in Rebuild (hasContentCheck, checkDecision), and the two readers of the ledger that carried
// a "limit:" comment for this ticket: assignedAnalysts (receipt.go) and checkIO (return.go).
//
// DATA OF item.reseal_assigned (strict, as D-14 and D-17 to D-26). Exactly three keys (shape choice: the shape of
// item.not_examined, checkReasons, plus ONE new analyst for the whole block, as the ticket says "the new analyst"):
//
//	"items":   [mark, ...]            the marks, each once, at least one (parseMarks, as every item action)
//	"analyst": text                   the user id of the analyst named for re-sealing: an ACTIVE user of role analyst, as the users
//	                                  table says at the block (as items.assigned, checkAssignment): else ErrInvalid
//	"reasons": [{"mark","reason"}...] exactly one non-blank reason for each mark (cases.Text), each mark once, as checkReasons
//
// WHO AND WHEN. Role: Team Lead only (ErrRole). State (state.go): the case is released, every item named is reported; anything
// else is ErrOutOfOrder, an unknown mark is ErrUnknownItem. Order: state, role, shape (ErrInvalid), analyst (ErrInvalid), signature.
// EFFECT ON THE LEDGER READ: for each item named, the analyst of items.resealed is, from this block on, the analyst the block
// names (the latest items.assigned OR item.reseal_assigned block of the item wins). The first analyst is then refused
// (ErrNotAssigned) for that item; the items not named keep their analyst. Before the block the named analyst is refused too.
// A block of a later item.reseal_assigned replaces an earlier one. Naming the analyst the item already has is NOT tested (the SDS
// is silent): see the report.
//
// ROWS (writeDecision). The block changes no item state (state.go has no "to") and no case state. Pinned: cases.status stays
// "released", cases.last_block = the block number, items.status stays "reported" and items.analyst is NOT changed (it is the
// working copy of the examining analyst; the right to re-seal is read from the ledger, never from a row, as D-26 says for the IO).
// items.last_block is not pinned. Rebuild writes the same rows.
//
// DATA OF case.io_changed (strict). Exactly two keys:
//
//	"new_io": text   the user id of the new IO: an ACTIVE user of role io at the block (else ErrInvalid)
//	"reason": text   cases.Text: not blank, 500 characters at most, no control character
//
// TWO SIGNERS: the representation already used by hold.released (hold_test.go holdSigned, project.go holdStep): ONE block, ONE
// content, TWO entries in Signatures over the same bytes. The actor of the content (and so content.role) is the FIRST signer,
// the Lab Manager (CheckRole: Lab Manager; roles_test.go also lets an IO "act" on this row, which the tests do not use, see the
// report). The SECOND signature is the new IO's: its "by" must equal data.new_io (else ErrInvalid), and it must verify against the
// new IO's registered certificate over the same content bytes. Same person twice is therefore impossible (the Lab Manager is
// not an IO). A DSC block of this action with a number of signatures other than two is ErrWrongKind (as every kind refusal,
// before the lock; checkKind needs to know that this action wants two). A session block is ErrWrongKind. Order: state, role, data
// and users (ErrInvalid), then BOTH signatures.
//
// WHEN: any case state that is not closed (state.go notClosed), also an accepted or a released case; a closed case is ErrOutOfOrder.
// Not tested for: the new IO being the current IO (the SDS is silent).
//
// EFFECT: the IO of the case, for items.returned, is from this block on the new_io of the LATEST case.io_changed block (the actor of
// case.registered before any). checkIO reads the ledger, never cases.io. The old IO is then refused with ErrNotIO. Several changes in
// a row: the latest wins; a change back to a former IO works.
// ROWS: cases.io = new_io, cases.last_block = the block number, cases.status unchanged; no item row changes.
//
// REBUILD: gives the same rows as the live writes, and refuses (writing nothing) every stored block Apply would refuse, with the
// users and the assigned analyst / IO as at that block, and BOTH signatures checked.
//
// EXISTING TESTS CHANGED: none. (assign/receipt/return tests that mention "F4.13 later" stay true: no block of these two actions
// exists in them.)

var (
	io3 = actor{"u-io3", auth.IO, 36}      // a third IO, for a chain of changes
	an3 = actor{"u-an3", auth.Analyst, 37} // a third analyst, to take over re-sealing
)

const (
	chgA = "80/2026" // released, nothing changed
	chgB = "81/2026"
	chgC = "82/2026"
	chgD = "83/2026"
	chgE = "84/2026"
	chgF = "85/2026"

	chgWhy = "The first analyst is on leave and the court date is close."
	ioWhy  = "R. Sharma has been posted to another district; the new IO takes the case over."
)

// ---------- helpers ----------

func rsaEntry(mark string) map[string]any { return map[string]any{"mark": mark, "reason": chgWhy} }

// rsaData is the data of item.reseal_assigned: the marks, the new analyst and one reason for each mark.
func rsaData(analyst string, marks ...string) map[string]any {
	ms, rs := []any{}, []any{}
	for _, m := range marks {
		ms = append(ms, m)
		rs = append(rs, rsaEntry(m))
	}
	return map[string]any{"items": ms, "analyst": analyst, "reasons": rs}
}

func rsaWith(f func(m map[string]any)) map[string]any {
	m := rsaData(an2.ID, "M-1")
	f(m)
	return m
}

func iocData(newIO, reason string) map[string]any {
	return map[string]any{"new_io": newIO, "reason": reason}
}

func iocWith(f func(m map[string]any)) map[string]any {
	m := iocData(io2.ID, ioWhy)
	f(m)
	return m
}

// jointly is one block of ref signed over the same bytes by each signer in turn; the first is the actor (as holdSigned).
func jointly(t testing.TB, ref, action string, data map[string]any, signers ...actor) ledger.Signed {
	t.Helper()
	c := content(t, signers[0], ref, action, data)
	s := ledger.Signed{Content: c}
	for _, a := range signers {
		s.Signatures = append(s.Signatures, sign(t, a.Cert, a.ID, c))
	}
	return s
}

// ioChange is the change of IO of ref to newIO, signed by the Lab Manager and then the new IO.
func ioChange(t testing.TB, ref string, newIO actor) ledger.Signed {
	t.Helper()
	return jointly(t, ref, "case.io_changed", iocData(newIO.ID, ioWhy), lm, newIO)
}

func (e env) users3() {
	e.t.Helper()
	e.addUser(io2, "Second IO")
	e.addUser(io3, "Third IO")
	e.addUser(an3, "Third Analyst")
}

func (e env) caseIO(ref string) (io string, lastBlock int64) {
	e.t.Helper()
	if err := e.app.QueryRow(`SELECT io, last_block FROM cases WHERE case_ref = $1`, ref).Scan(&io, &lastBlock); err != nil {
		e.t.Fatalf("read case %s: %v", ref, err)
	}
	return io, lastBlock
}

func (e env) wantIO(ref, io string) {
	e.t.Helper()
	if got, _ := e.caseIO(ref); got != io {
		e.t.Fatalf("cases.io of %s = %q, want %q", ref, got, io)
	}
}

// ---------- item.reseal_assigned: the block ----------

func TestApply_TeamLeadNamesAnotherAnalystForResealing_SavesOneBlockAndChangesNoState_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(chgA, an, an2)
	before, blocks := e.stateOf(chgA), e.countBlocks()
	b := e.mustApply(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
	if got := e.countBlocks(); got != blocks+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", blocks, got)
	}
	if got := e.stateOf(chgA); !reflect.DeepEqual(got, before) || got.Case != workflow.CaseReleased {
		t.Fatalf("state %+v -> %+v, want no change (released)", before, got)
	}
	if r := e.itemRow(chgA, "M-1"); r.status != "reported" || r.analyst.String != an.ID {
		t.Fatalf("item row M-1 = %+v, want reported and analyst still %s (the right is read from the ledger)", r, an.ID)
	}
	if r := e.caseRow(chgA); r.status != "released" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want released at block %d", r, b.N)
	}
}

func TestApply_NamedAnalystResealsAndTheFirstAnalystIsRefused_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(chgA, an, an2)
	// Before the block: only the item's own analyst (the existing rule).
	e.refusedRows(dsc(t, an2, chgA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
	// After: the first analyst is refused for M-1, the named one is accepted.
	e.refusedRows(dsc(t, an, chgA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned)
	b := e.mustApply(dsc(t, an2, chgA, "items.resealed", goodReseal1()))
	if r := e.itemRow(chgA, "M-1"); r.status != "resealed" || r.lastBlock != b.N || r.analyst.String != an.ID {
		t.Fatalf("M-1 = %+v, want resealed at block %d with analyst still %s", r, b.N, an.ID)
	}
	// M-2 was not named: its own analyst still re-seals it, and the first analyst of M-1 is not mixed up with it.
	e.mustApply(dsc(t, an2, chgA, "items.resealed", goodReseal2()))
	if got := e.stateOf(chgA).Case; got != workflow.CaseResealed {
		t.Fatalf("case = %s, want resealed", got)
	}
}

func TestApply_ItemsNotNamedKeepTheirAnalyst_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.releasedDevices(chgA, an, an2)
	e.mustApply(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an3.ID, "M-1")))
	// M-2 stays with an2: an is refused for it, an3 too, an2 is accepted.
	e.refusedRows(dsc(t, an, chgA, "items.resealed", goodReseal2()), workflow.ErrNotAssigned)
	e.refusedRows(dsc(t, an3, chgA, "items.resealed", goodReseal2()), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, an2, chgA, "items.resealed", goodReseal2()))
	// One block may name the analyst for several items at once.
	e.releasedDevices(chgB, an, an2)
	e.mustApply(dsc(t, tl, chgB, "item.reseal_assigned", rsaData(an3.ID, "M-1", "M-2")))
	e.refusedRows(dsc(t, an2, chgB, "items.resealed", goodReseal2()), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, an3, chgB, "items.resealed", resealData(
		resealEntry("M-1", newSeal1, photoABCDBC, photoABC), resealEntry("M-2", newSeal2, photoABC, photoABCDBC))))
	if got := e.stateOf(chgB).Case; got != workflow.CaseResealed {
		t.Fatalf("case = %s, want resealed", got)
	}
}

func TestApply_TheLatestNamingOfAnAnalystWins_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.releasedDevices(chgA, an, an2)
	e.mustApply(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
	e.mustApply(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an3.ID, "M-1")))
	e.refusedRows(dsc(t, an, chgA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned)
	e.refusedRows(dsc(t, an2, chgA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, an3, chgA, "items.resealed", goodReseal1()))
}

// The right to re-seal comes from the blocks, not from items.analyst: editing the working copy gives nobody a right, and the
// naming holds although the row still shows the first analyst.
func TestApply_TheNamedAnalystIsReadFromTheLedgerNotTheWorkingTable_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(chgA, an, an2)
	if _, err := e.super.Exec(`UPDATE items SET analyst = $2 WHERE case_ref = $1 AND mark = 'M-1'`, chgA, an2.ID); err != nil {
		t.Fatal(err)
	}
	e.refusedRows(dsc(t, an2, chgA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned) // the row says an2, the ledger says an
	e.refusedRows(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE items SET analyst = $2 WHERE case_ref = $1 AND mark = 'M-1'`, chgA, an.ID); err != nil {
		t.Fatal(err)
	}
	e.mustApply(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
	if _, err := e.super.Exec(`UPDATE items SET analyst = $2 WHERE case_ref = $1 AND mark = 'M-1'`, chgA, an.ID); err != nil {
		t.Fatal(err)
	}
	e.refusedRows(dsc(t, an, chgA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned) // the row says an, the ledger says an2
	e.mustApply(dsc(t, an2, chgA, "items.resealed", goodReseal1()))
}

// ---------- item.reseal_assigned: refusals ----------

func TestApply_ResealAssignedIsRefusedForBadShape_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(chgA, an, an2)
	for name, d := range map[string]map[string]any{
		"no analyst":             rsaWith(func(m map[string]any) { delete(m, "analyst") }),
		"no reasons":             rsaWith(func(m map[string]any) { delete(m, "reasons") }),
		"an unknown key":         rsaWith(func(m map[string]any) { m["new_seal_no"] = "S-1" }),
		"analyst is blank":       rsaWith(func(m map[string]any) { m["analyst"] = "  " }),
		"analyst is empty":       rsaWith(func(m map[string]any) { m["analyst"] = "" }),
		"a list of analysts":     rsaWith(func(m map[string]any) { m["analyst"] = []any{an2.ID} }),
		"no reason for the item": rsaWith(func(m map[string]any) { m["reasons"] = []any{} }),
		"a blank reason":         rsaWith(func(m map[string]any) { m["reasons"] = []any{map[string]any{"mark": "M-1", "reason": " "}} }),
		"a reason with no mark":  rsaWith(func(m map[string]any) { m["reasons"] = []any{map[string]any{"reason": chgWhy}} }),
		"a reason for a mark not named": rsaWith(func(m map[string]any) {
			m["reasons"] = []any{rsaEntry("M-1"), rsaEntry("M-2")}
		}),
		"a reason for another mark": rsaWith(func(m map[string]any) { m["reasons"] = []any{rsaEntry("M-2")} }),
		"two reasons for one mark":  rsaWith(func(m map[string]any) { m["reasons"] = []any{rsaEntry("M-1"), rsaEntry("M-1")} }),
		"a mark named twice": rsaWith(func(m map[string]any) {
			m["items"] = []any{"M-1", "M-1"}
			m["reasons"] = []any{rsaEntry("M-1"), rsaEntry("M-1")}
		}),
		"a reason with an extra key": rsaWith(func(m map[string]any) {
			m["reasons"] = []any{map[string]any{"mark": "M-1", "reason": chgWhy, "by": "x"}}
		}),
		"a reason with a control character": rsaWith(func(m map[string]any) {
			m["reasons"] = []any{map[string]any{"mark": "M-1", "reason": "bad\x00reason"}}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, tl, chgA, "item.reseal_assigned", d), workflow.ErrInvalid)
		})
	}
}

func TestApply_ResealAssignedIsRefusedForAnUnknownItem_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(chgA, an, an2)
	e.refusedRows(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-9")), workflow.ErrUnknownItem)
	e.refusedRows(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1", "M-9")), workflow.ErrUnknownItem)
	e.refusedRows(dsc(t, tl, chgA, "item.reseal_assigned", map[string]any{}), workflow.ErrUnknownItem)
}

// The analyst must be an active user of role analyst, as the users table says at the block (as items.assigned).
func TestApply_ResealAssignedIsRefusedForAnAnalystWhoIsNotOne_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.releasedDevices(chgA, an, an2)
	for name, who := range map[string]string{
		"a team lead": tl.ID, "the lab manager": lm.ID, "an IO": io.ID, "an auditor": au.ID, "a super admin": sa.ID,
		"no such user": "u-nobody",
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(who, "M-1")), workflow.ErrInvalid)
		})
	}
	e.t = t
	e.deactivate(an3, "Third Analyst")
	e.refusedRows(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an3.ID, "M-1")), workflow.ErrInvalid)
	// Nothing was named: the first analyst still re-seals.
	e.mustApply(dsc(t, an, chgA, "items.resealed", goodReseal1()))
}

func TestApply_ResealAssignedIsRefusedForRoleAndKind_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(chgA, an, an2)
	for _, a := range []actor{lm, an, an2, io, au, sa} {
		e.refusedRows(dsc(t, a, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")), workflow.ErrRole)
	}
	e.refusedRows(sess(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")), workflow.ErrWrongKind)
	s := dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1"))
	s.Signatures = append(s.Signatures, sign(t, an2.Cert, an2.ID, s.Content)) // one signer only: the Team Lead
	e.refusedRows(s, workflow.ErrWrongKind)
	e.refusedRows(dsc(t, an, chgA, "items.resealed", goodReseal2()), workflow.ErrNotAssigned) // nothing was named
}

func TestApply_ResealAssignedIsRefusedOutsideTheResealStep_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.acceptedCase(chgA) // accepted
	e.resealedDevices(chgB)
	e.releasedNotExamined(chgC)
	e.finalReview(chgD)
	e.releasedDevices(chgE, an, an2)
	e.mustApply(dsc(t, an, chgE, "items.resealed", goodReseal1())) // M-1 re-sealed, M-2 still reported
	for _, c := range []struct {
		ref   string
		marks []string
	}{
		{chgA, []string{"M-1"}}, // accepted: out of order
		{chgB, []string{"M-1"}}, // case resealed, items resealed
		{chgD, []string{"M-1"}}, // final review
		{chgE, []string{"M-1"}}, // this item is re-sealed already; M-2 is not
		{chgE, []string{"M-1", "M-2"}},
	} {
		e.refusedRows(dsc(t, tl, c.ref, "item.reseal_assigned", rsaData(an2.ID, c.marks...)), workflow.ErrOutOfOrder)
	}
	// The case that has M-2 reported accepts the naming for M-2.
	e.mustApply(dsc(t, tl, chgE, "item.reseal_assigned", rsaData(an3.ID, "M-2")))
}

// ---------- case.io_changed: the block ----------

func TestApply_LabManagerAndNewIOChangeTheIO_OneBlockWithTwoSignatures_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.releasedDevices(chgA, an, an2)
	e.wantIO(chgA, io.ID)
	itemsBefore, state, blocks := e.dump()[1], e.stateOf(chgA), e.countBlocks()
	b := e.mustApply(ioChange(t, chgA, io2))
	if got := e.countBlocks(); got != blocks+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", blocks, got)
	}
	env, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Signatures) != 2 || env.Signatures[0].By != lm.ID || env.Signatures[1].By != io2.ID {
		t.Fatalf("signatures = %+v, want the Lab Manager's and the new IO's", env.Signatures)
	}
	if got := e.stateOf(chgA); !reflect.DeepEqual(got, state) {
		t.Fatalf("state %+v -> %+v, a change of IO changes no state", state, got)
	}
	if io, last := e.caseIO(chgA); io != io2.ID || last != b.N {
		t.Fatalf("case row io = %q last_block %d, want %q at block %d", io, last, io2.ID, b.N)
	}
	if r := e.caseRow(chgA); r.status != "released" {
		t.Fatalf("case status = %q, want released", r.status)
	}
	if got := e.dump()[1]; !reflect.DeepEqual(got, itemsBefore) {
		t.Fatalf("a change of IO changed item rows:\n%v\n%v", itemsBefore, got)
	}
}

// "any" state (SDS 10.3): accepted, released, resealed; not a closed case.
func TestApply_TheIOCanBeChangedInAnyStateThatIsNotClosed_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.acceptedCase(chgA)
	e.releasedDevices(chgB, an, an2)
	e.resealedDevices(chgC)
	e.resealedDevices(chgD)
	e.mustApply(dsc(t, io, chgD, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2)))) // closed
	for _, ref := range []string{chgA, chgB, chgC} {
		e.mustApply(ioChange(t, ref, io2))
		e.wantIO(ref, io2.ID)
	}
	if got := e.stateOf(chgD).Case; got != workflow.CaseClosed {
		t.Fatalf("case D = %s, want closed", got)
	}
	e.refusedRows(ioChange(t, chgD, io2), workflow.ErrOutOfOrder)
	e.wantIO(chgD, io.ID)
}

// ---------- case.io_changed: who signs ----------

func TestApply_ChangeOfIOIsRefusedUnlessSignedByTheLabManagerAndTheNewIO_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.releasedDevices(chgA, an, an2)
	d := iocData(io2.ID, ioWhy)
	// Wrong number of signatures (or none): a DSC block of the wrong kind.
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm), workflow.ErrWrongKind)
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, io2), workflow.ErrWrongKind)
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm, io2, io3), workflow.ErrWrongKind)
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm, io2, lm), workflow.ErrWrongKind)
	none := jointly(t, chgA, "case.io_changed", d, lm)
	none.Signatures = nil
	e.refusedRows(none, workflow.ErrWrongKind)
	e.refusedRows(sess(t, lm, chgA, "case.io_changed", d), workflow.ErrWrongKind)
	// The second signer is not the new IO named in the data (the old IO, another IO, an analyst).
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm, io), workflow.ErrInvalid)
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm, io3), workflow.ErrInvalid)
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm, an), workflow.ErrInvalid)
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm, lm), workflow.ErrInvalid)
	// The first signer (the actor) must be one who may take the action: not an analyst, a team lead, the new IO's rival.
	for _, a := range []actor{tl, an, au, sa} {
		e.refusedRows(jointly(t, chgA, "case.io_changed", d, a, io2), workflow.ErrRole)
	}
	e.wantIO(chgA, io.ID)
}

// A second signature that does not verify refuses the block: by the new IO's name but another key, or over other bytes.
func TestApply_ChangeOfIOIsRefusedForABadSecondSignature_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.releasedDevices(chgA, an, an2)
	d := iocData(io2.ID, ioWhy)

	s := jointly(t, chgA, "case.io_changed", d, lm, io2)
	s.Signatures[1] = sign(t, io.Cert, io2.ID, s.Content) // io2's name, the old IO's key
	e.refusedRows(s, nil)

	s = jointly(t, chgA, "case.io_changed", d, lm, io2)
	other := content(t, lm, chgA, "case.io_changed", iocData(io2.ID, "another reason"))
	s.Signatures[1] = sign(t, io2.Cert, io2.ID, other) // io2's key, other bytes
	e.refusedRows(s, nil)

	s = jointly(t, chgA, "case.io_changed", d, lm, io2)
	other = content(t, lm, chgA, "case.io_changed", iocData(io2.ID, "another reason"))
	s.Signatures[0] = sign(t, lm.Cert, lm.ID, other) // the Lab Manager's first signature over other bytes
	e.refusedRows(s, nil)

	// A new IO who signs twice and a Lab Manager who does not sign: the order is the Lab Manager first, as the actor says.
	e.refusedRows(jointly(t, chgA, "case.io_changed", d, io2, lm), workflow.ErrRole)
	e.wantIO(chgA, io.ID)
}

// The new IO must be an active IO user; the check is on the data, before the signatures.
func TestApply_ChangeOfIOIsRefusedForANewIOWhoIsNotAnActiveIO_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.releasedDevices(chgA, an, an2)
	for _, a := range []actor{tl, an, lm, au} {
		e.refusedRows(jointly(t, chgA, "case.io_changed", iocData(a.ID, ioWhy), lm, a), workflow.ErrInvalid)
	}
	ghost := actor{"u-ghost", auth.IO, 38}
	e.refusedRows(jointly(t, chgA, "case.io_changed", iocData(ghost.ID, ioWhy), lm, ghost), workflow.ErrInvalid)
	e.deactivate(io3, "Third IO")
	e.refusedRows(ioChange(t, chgA, io3), workflow.ErrInvalid)
	e.wantIO(chgA, io.ID)
}

func TestApply_ChangeOfIOIsRefusedForBadShape_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.releasedDevices(chgA, an, an2)
	for name, d := range map[string]map[string]any{
		"no new_io":               iocWith(func(m map[string]any) { delete(m, "new_io") }),
		"no reason":               iocWith(func(m map[string]any) { delete(m, "reason") }),
		"a blank reason":          iocWith(func(m map[string]any) { m["reason"] = "   " }),
		"an empty reason":         iocWith(func(m map[string]any) { m["reason"] = "" }),
		"a reason that is a list": iocWith(func(m map[string]any) { m["reason"] = []any{ioWhy} }),
		"a control character":     iocWith(func(m map[string]any) { m["reason"] = "bad\x00reason" }),
		"an unknown key":          iocWith(func(m map[string]any) { m["items"] = []any{"M-1"} }),
		"new_io is blank":         iocWith(func(m map[string]any) { m["new_io"] = " " }),
		"new_io is a list":        iocWith(func(m map[string]any) { m["new_io"] = []any{io2.ID} }),
		"no data at all":          {},
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(jointly(t, chgA, "case.io_changed", d, lm, io2), workflow.ErrInvalid)
		})
	}
}

// ---------- case.io_changed: the old IO loses access ----------

func TestApply_AfterAChangeOfIOTheNewIOReturnsAndTheOldIOIsRefused_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.resealedDevices(chgA)
	e.resealedDevices(chgB) // another case, not changed: its IO is still io
	e.mustApply(ioChange(t, chgA, io2))
	e.refusedRows(dsc(t, io, chgA, "items.returned", goodReturn1()), workflow.ErrNotIO)
	b := e.mustApply(dsc(t, io2, chgA, "items.returned", goodReturn1()))
	if r := e.itemRow(chgA, "M-1"); r.status != "returned" || r.lastBlock != b.N {
		t.Fatalf("M-1 = %+v, want returned at block %d", r, b.N)
	}
	// Cases are independent: io2 is not the IO of case B, io is.
	e.refusedRows(dsc(t, io2, chgB, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.mustApply(dsc(t, io, chgB, "items.returned", goodReturn1()))
	// Closing the case with the new IO.
	e.mustApply(dsc(t, io2, chgA, "items.returned", goodReturn2()))
	if got := e.stateOf(chgA).Case; got != workflow.CaseClosed {
		t.Fatalf("case = %s, want closed", got)
	}
}

func TestApply_SeveralChangesInARowTheLatestWins_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.resealedDevices(chgA)
	e.mustApply(ioChange(t, chgA, io2))
	e.mustApply(ioChange(t, chgA, io3))
	e.wantIO(chgA, io3.ID)
	e.refusedRows(dsc(t, io, chgA, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.refusedRows(dsc(t, io2, chgA, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.mustApply(dsc(t, io3, chgA, "items.returned", goodReturn1()))

	// A change back to a former IO.
	e.resealedDevices(chgB)
	e.mustApply(ioChange(t, chgB, io2))
	e.mustApply(ioChange(t, chgB, io))
	e.wantIO(chgB, io.ID)
	e.refusedRows(dsc(t, io2, chgB, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.mustApply(dsc(t, io, chgB, "items.returned", goodReturn1()))
}

// The IO is read from the blocks, not from cases.io: a row edited by someone with write rights gives nobody the case.
func TestApply_TheIOAfterAChangeIsReadFromTheLedgerNotTheWorkingTable_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.resealedDevices(chgA)
	e.mustApply(ioChange(t, chgA, io2))
	if _, err := e.super.Exec(`UPDATE cases SET io = $2 WHERE case_ref = $1`, chgA, io.ID); err != nil {
		t.Fatal(err)
	}
	e.refusedRows(dsc(t, io, chgA, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.refusedRows(dsc(t, io2, chgA, "items.returned", goodReturn1()), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE cases SET io = $2 WHERE case_ref = $1`, chgA, io2.ID); err != nil {
		t.Fatal(err)
	}
	e.mustApply(dsc(t, io2, chgA, "items.returned", goodReturn1()))
}

// A change of IO and a re-sealing by another analyst do not disturb each other.
func TestApply_ChangeOfIOAndNamedResealerWorkTogether_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.releasedDevices(chgA, an, an2)
	e.mustApply(ioChange(t, chgA, io2))
	e.mustApply(dsc(t, tl, chgA, "item.reseal_assigned", rsaData(an3.ID, "M-1")))
	e.mustApply(dsc(t, an3, chgA, "items.resealed", goodReseal1()))
	e.mustApply(dsc(t, an2, chgA, "items.resealed", goodReseal2()))
	e.refusedRows(dsc(t, io, chgA, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.mustApply(dsc(t, io2, chgA, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))))
	if got := e.stateOf(chgA).Case; got != workflow.CaseClosed {
		t.Fatalf("case = %s, want closed", got)
	}
}

// ---------- Rebuild ----------

func (e env) changePaths() {
	e.t.Helper()
	e.users3()
	e.releasedDevices(chgA, an, an2)
	e.mustApply(dsc(e.t, tl, chgA, "item.reseal_assigned", rsaData(an3.ID, "M-1")))
	e.mustApply(dsc(e.t, an3, chgA, "items.resealed", goodReseal1()))
	e.mustApply(dsc(e.t, an2, chgA, "items.resealed", goodReseal2()))
	e.mustApply(ioChange(e.t, chgA, io2))
	e.mustApply(ioChange(e.t, chgA, io3))
	e.mustApply(dsc(e.t, io3, chgA, "items.returned", goodReturn1()))

	e.releasedDevices(chgB, an, an2)
	e.mustApply(dsc(e.t, tl, chgB, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
	e.mustApply(dsc(e.t, tl, chgB, "item.reseal_assigned", rsaData(an3.ID, "M-1"))) // M-1 named again, nothing re-sealed yet

	e.acceptedCase(chgC)
	e.mustApply(ioChange(e.t, chgC, io2))
	e.mustApply(ioChange(e.t, chgC, io)) // back to the first IO

	e.resealedDevices(chgD)
	e.mustApply(ioChange(e.t, chgD, io2))
	e.mustApply(dsc(e.t, io2, chgD, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2)))) // closed

	e.registerReal(chgE, "routine") // stays registered
	// Users who are deactivated after the blocks they took part in: Rebuild reads the users as at each block.
	e.deactivate(an3, "Third Analyst")
	e.deactivate(io2, "Second IO")
}

func TestRebuild_GivesTheSameRowsAsTheLiveChangesOfIOAndOfResealer_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.changePaths()
	live := e.dump()
	// Without these the comparison would prove nothing.
	e.wantIO(chgA, io3.ID)
	e.wantIO(chgC, io.ID)
	e.wantIO(chgD, io2.ID)
	e.wantIO(chgE, io.ID)
	if r := e.itemRow(chgA, "M-1"); r.status != "returned" {
		t.Fatalf("live M-1 of A = %+v", r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// Each block is seeded with no check, as someone with insert rights could; Rebuild must refuse it and write nothing.
func TestRebuild_RefusesAChangeOfIOOrOfResealerThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	good := func(e env, ref string) { e.releasedDevices(ref, an, an2) }
	for _, c := range []struct {
		name  string
		setup func(e env) // ends with the bad block seeded
		want  error
	}{
		{"a naming of a resealer by a lab manager", func(e env) {
			good(e, chgA)
			e.seedAssigned(dsc(e.t, lm, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
		}, workflow.ErrRole},
		{"a naming of a resealer by an analyst", func(e env) {
			good(e, chgA)
			e.seedAssigned(dsc(e.t, an, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
		}, workflow.ErrRole},
		{"a naming of someone who is not an analyst", func(e env) {
			good(e, chgA)
			e.seedAssigned(dsc(e.t, tl, chgA, "item.reseal_assigned", rsaData(io.ID, "M-1")))
		}, workflow.ErrInvalid},
		{"a naming of an analyst who was inactive at the block", func(e env) {
			good(e, chgA)
			e.deactivate(an3, "Third Analyst") // an3 is added first below, so this makes it inactive before the block
			e.seedAssigned(dsc(e.t, tl, chgA, "item.reseal_assigned", rsaData(an3.ID, "M-1")))
		}, workflow.ErrInvalid},
		{"a naming with no reason", func(e env) {
			good(e, chgA)
			e.seedAssigned(dsc(e.t, tl, chgA, "item.reseal_assigned", rsaWith(func(m map[string]any) { delete(m, "reasons") })))
		}, workflow.ErrInvalid},
		{"a naming of an item that is re-sealed", func(e env) {
			e.resealedDevices(chgA)
			e.seedAssigned(dsc(e.t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
		}, workflow.ErrOutOfOrder},
		{"a naming signed as a session action", func(e env) {
			good(e, chgA)
			e.seedAssigned(sess(e.t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
		}, workflow.ErrWrongKind},
		{"a re-sealing by the analyst named later", func(e env) {
			good(e, chgA)
			e.seedAssigned(dsc(e.t, an2, chgA, "items.resealed", goodReseal1())) // an2 is named only after this block
			e.seedAssigned(dsc(e.t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
		}, workflow.ErrNotAssigned},
		{"a re-sealing by the first analyst after the naming", func(e env) {
			good(e, chgA)
			e.mustApply(dsc(e.t, tl, chgA, "item.reseal_assigned", rsaData(an2.ID, "M-1")))
			e.seedAssigned(dsc(e.t, an, chgA, "items.resealed", goodReseal1()))
		}, workflow.ErrNotAssigned},
		{"a change of IO with one signature", func(e env) {
			e.addUser(io2, "Second IO")
			good(e, chgA)
			e.seedAssigned(jointly(e.t, chgA, "case.io_changed", iocData(io2.ID, ioWhy), lm))
		}, workflow.ErrWrongKind},
		{"a change of IO signed as a session action", func(e env) {
			e.addUser(io2, "Second IO")
			good(e, chgA)
			e.seedAssigned(sess(e.t, lm, chgA, "case.io_changed", iocData(io2.ID, ioWhy)))
		}, workflow.ErrWrongKind},
		{"a change of IO whose second signer is not the new IO", func(e env) {
			e.addUser(io2, "Second IO")
			good(e, chgA)
			e.seedAssigned(jointly(e.t, chgA, "case.io_changed", iocData(io2.ID, ioWhy), lm, io))
		}, workflow.ErrInvalid},
		{"a change of IO to someone who is not an IO", func(e env) {
			good(e, chgA)
			e.seedAssigned(jointly(e.t, chgA, "case.io_changed", iocData(an.ID, ioWhy), lm, an))
		}, workflow.ErrInvalid},
		{"a change of IO to an IO who was inactive at the block", func(e env) {
			e.addUser(io2, "Second IO")
			e.deactivate(io2, "Second IO")
			good(e, chgA)
			e.seedAssigned(ioChange(e.t, chgA, io2))
		}, workflow.ErrInvalid},
		{"a change of IO with no reason", func(e env) {
			e.addUser(io2, "Second IO")
			good(e, chgA)
			e.seedAssigned(jointly(e.t, chgA, "case.io_changed", iocWith(func(m map[string]any) { delete(m, "reason") }), lm, io2))
		}, workflow.ErrInvalid},
		{"a change of IO by an analyst", func(e env) {
			e.addUser(io2, "Second IO")
			good(e, chgA)
			e.seedAssigned(jointly(e.t, chgA, "case.io_changed", iocData(io2.ID, ioWhy), an, io2))
		}, workflow.ErrRole},
		{"a change of IO with a forged second signature", func(e env) {
			e.addUser(io2, "Second IO")
			good(e, chgA)
			s := ioChange(e.t, chgA, io2)
			s.Signatures[1] = sign(e.t, io.Cert, io2.ID, s.Content)
			e.seedAssigned(s)
		}, cases.ErrRefused},
		{"a change of IO with a second signature over other bytes", func(e env) {
			e.addUser(io2, "Second IO")
			good(e, chgA)
			s := ioChange(e.t, chgA, io2)
			s.Signatures[1] = sign(e.t, io2.Cert, io2.ID, content(e.t, lm, chgA, "case.io_changed", iocData(io2.ID, "other")))
			e.seedAssigned(s)
		}, cases.ErrRefused},
		{"a change of IO on a closed case", func(e env) {
			e.addUser(io2, "Second IO")
			e.resealedDevices(chgA)
			e.mustApply(dsc(e.t, io, chgA, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))))
			e.seedAssigned(ioChange(e.t, chgA, io2))
		}, workflow.ErrOutOfOrder},
		{"a return by the old IO after a change", func(e env) {
			e.addUser(io2, "Second IO")
			e.resealedDevices(chgA)
			e.mustApply(ioChange(e.t, chgA, io2))
			e.seedAssigned(dsc(e.t, io, chgA, "items.returned", goodReturn1()))
		}, workflow.ErrNotIO},
		{"a return by the IO of an earlier change after a later one", func(e env) {
			e.users3()
			e.resealedDevices(chgA)
			e.mustApply(ioChange(e.t, chgA, io2))
			e.mustApply(ioChange(e.t, chgA, io3))
			e.seedAssigned(dsc(e.t, io2, chgA, "items.returned", goodReturn1()))
		}, workflow.ErrNotIO},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			if c.name == "a naming of an analyst who was inactive at the block" {
				e.addUser(an3, "Third Analyst")
			}
			c.setup(e)
			e.refusedRebuildIs(c.want, c.name)
		})
	}
}

// ---------- MVP flow ----------

// The two situations of the ticket, end to end: the first analyst is absent and the Team Lead gives the re-sealing of one item to
// another analyst; the IO is posted away and the Lab Manager and the new IO sign the change before the items are returned.
func TestChangeOfIOAndOfResealer_EndToEnd_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.users3()
	e.releasedDevices(chgF, an, an2)
	e.mustApply(dsc(t, tl, chgF, "item.reseal_assigned", rsaData(an3.ID, "M-1")))
	e.mustApply(dsc(t, an3, chgF, "items.resealed", goodReseal1()))
	e.mustApply(dsc(t, an2, chgF, "items.resealed", goodReseal2()))
	if got := e.stateOf(chgF).Case; got != workflow.CaseResealed {
		t.Fatalf("case = %s, want resealed", got)
	}
	e.mustApply(ioChange(t, chgF, io2))
	e.mustApply(dsc(t, io2, chgF, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))))
	if got := e.stateOf(chgF); got.Case != workflow.CaseClosed {
		t.Fatalf("case = %+v, want closed", got)
	}
	e.wantIO(chgF, io2.ID)
}
