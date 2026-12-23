package workflow_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.12; FR-WF-14, FR-WF-09, FR-LED-04; SDS 2.1 items, 10.1 to 10.3 row 12; D-16, D-26).
//
// SRS FR-WF-14: "Step 12: the IO signs for each returned item. The case closes when every item is returned, or the Lab Manager
// has signed the reason for keeping it. Uploaded files are not returned. Who handed the item over is recorded". SDS 10.3 row 12:
// items.returned, DSC, IO, "Only items that are re-sealed; who handed them over". SDS 10.2: Resealed --> Closed "every item
// returned or kept (12)". mvp.md 3 step 12: "The analysts re-seal the items, and R. Sharma signs for each returned item. Expected:
// the case closes." Done when (phases/, M4 F4.12): "MVP scenario step 12 passes".
//
// API (new): ONE exported name, the error ErrNotIO (see WHO). Everything else is tested through Apply and Rebuild. What F4.12
// adds is the data check (checkContent), the working rows (writeDecision) and the same two hooks in Rebuild (hasContentCheck,
// checkDecision). state.go is already built and tested (next_test.go) and is NOT changed. No migration: the items columns
// exist (0010_items.sql) and there is no column for the return, so the return lives in the signed block only.
//
// DATA OF items.returned (strict, as D-14 and D-17 to D-26). Exactly three keys:
//
//	"items":          [mark, ...]   the marks, each once, at least one (parseMarks, as every item action)
//	"handed_over_by": {"name": text, "rank": text (optional), "id": text (optional)}   who handed the items back: the person of
//	                  the facility, in the form of the acceptance (parsePerson). The SRS says "who handed the item over is recorded"
//	                  and the SDS "who handed them over"; neither names a "received by" or a condition on return, so there is NO
//	                  such key (it is refused as an unknown key). The receiver is the IO who signs: the actor of the block.
//	"returns":        [entry, ...]  exactly one entry for each mark, in any order, each mark once
//
// an entry has exactly two keys:
//
//	"mark":    a mark that is in "items"
//	"seal_no": text (cases.Text), the seal number the IO read on the item when receiving it. It must be EQUAL to the item's
//	           new_seal_no in its latest items.resealed block of the ledger (never the working column, never the registered seal,
//	           which was broken). A different number is ErrMismatch: the item is not the one that was sealed.
//
// One block may return several items. An uploaded file is not returned (it is kept by the Lab Manager, D-26).
//
// WHO (the IO of the case). The actor must be the IO of the case, read from the ledger: the actor of the case.registered block
// (later the IO of the latest case.io_changed block, F4.13: not built, not tested here). Not cases.io, which is a working copy.
// Another IO is ErrNotIO (new, not ErrNotAssigned, whose text is about analysts). Role: IO only (ErrRole for every other role,
// also admin and auditor, before the data is read). A session block is ErrWrongKind.
//
// WHEN (state.go): the case is resealed and every item named is resealed. Anything else is ErrOutOfOrder: a case that is not
// resealed (released or earlier, closed), an item that is reported, not examined, kept, or already returned. An unknown mark is
// ErrUnknownItem. Order: state, role, shape (ErrInvalid), IO (ErrNotIO), seals (ErrMismatch), signature. A block that names an
// item that cannot be returned changes nothing, whatever the other items.
//
// CLOSE (state.go deriveRelease, tested in next_test.go): the case is closed when every item is returned, kept or not examined.
// A not-examined item does not hold the case back (D-16). Closing happens on the block that makes the last item returned or
// kept: items.returned or item.kept (the Lab Manager keeps a resealed item after the others are returned). After the close
// every action of the table is refused with ErrOutOfOrder, except comment.added, which D-16 allows in every state.
//
// ROWS (writeDecision). items.returned: for each item named items.status = "returned" and items.last_block = the block number;
// new_seal_no, condition_resealed, kept_reason and analyst are not touched. cases.status = the state Next gave ("resealed"
// until the last item is done, then "closed") and cases.last_block = the block number. item.kept writes the same case row, so a
// keep that closes the case gives cases.status = "closed". Items not named are not touched. Rebuild writes the same rows and
// repeats every check, with the IO and the seals read from the blocks before each block.
//
// FINDING (not tested, state.go): a case whose every item is kept or not examined cannot close. The last item.kept moves the case
// released --> resealed (next_test.go pins that), and then no action can move it on: nothing is left to return, and item.kept
// needs a reported or resealed item. See the report to the orchestrator.
//
// EXISTING TESTS CHANGED: none.

var io2 = actor{"u-io2", auth.IO, 35} // a second IO, for the refusal of an IO who is not the IO of the case

const (
	retA = "70/2026" // both devices re-sealed, nothing returned
	retB = "71/2026" // re-sealed, M-1 returned
	retC = "72/2026" // M-1 a device re-sealed, M-2 a file kept
	retD = "73/2026" // M-1 re-sealed, M-2 not examined
	retE = "74/2026" // released, nothing re-sealed
	retF = "75/2026" // final review
	retG = "76/2026" // closed
)

func retEntry(mark, seal string) map[string]any {
	return map[string]any{"mark": mark, "seal_no": seal}
}

// returnedBy is the data of items.returned: the marks are those of the entries, handed over by the given person.
func returnedBy(person map[string]any, entries ...map[string]any) map[string]any {
	rs := []any{}
	for _, en := range entries {
		rs = append(rs, en)
	}
	return map[string]any{"items": marksOf(entries), "handed_over_by": person, "returns": rs}
}

func giveBack(entries ...map[string]any) map[string]any {
	return returnedBy(map[string]any{"name": "A. Khan"}, entries...)
}

func goodReturn1() map[string]any { return giveBack(retEntry("M-1", newSeal1)) }
func goodReturn2() map[string]any { return giveBack(retEntry("M-2", newSeal2)) }

// returnWith is the data of one item (M-1), changed by f.
func returnWith(f func(m map[string]any)) map[string]any {
	m := goodReturn1()
	f(m)
	return m
}

func entryWith(f func(en map[string]any)) map[string]any {
	en := retEntry("M-1", newSeal1)
	d := giveBack(en)
	f(en)
	return d
}

// resealedDevices readies case ref as resealed: two devices, M-1 of an and M-2 of an2, both re-sealed (newSeal1, newSeal2).
func (e env) resealedDevices(ref string) {
	e.t.Helper()
	e.releasedDevices(ref, an, an2)
	e.mustApply(dsc(e.t, an, ref, "items.resealed", goodReseal1()))
	e.mustApply(dsc(e.t, an2, ref, "items.resealed", goodReseal2()))
}

// resealedKeptFile readies case ref as resealed: M-1 a device re-sealed, M-2 an uploaded file kept by the Lab Manager.
func (e env) resealedKeptFile(ref string) {
	e.t.Helper()
	e.releasedFiles(ref)
	e.mustApply(dsc(e.t, lm, ref, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.mustApply(dsc(e.t, an, ref, "items.resealed", goodReseal1()))
}

// resealedNotExamined readies case ref as resealed: M-1 re-sealed, M-2 (a file) not examined and then kept (D-29: an item
// not examined is re-sealed or kept like any other).
func (e env) resealedNotExamined(ref string) {
	e.t.Helper()
	e.releasedNotExamined(ref)
	e.mustApply(dsc(e.t, an, ref, "items.resealed", goodReseal1()))
	e.mustApply(dsc(e.t, lm, ref, "item.kept", keptData(neReason("M-2", keepWhy))))
}

// wantReturned checks that item mark is returned by block n and that no other column of it changed since before.
func (e env) wantReturned(ref, mark string, before resealCols, analyst string, n int64) {
	e.t.Helper()
	e.wantItem(ref, mark, "returned", analyst, n)
	if got := e.resealCols(ref, mark); !reflect.DeepEqual(got, before) {
		e.t.Errorf("item %s/%s: a return changed the seal, condition or reason: %+v, was %+v", ref, mark, got, before)
	}
}

// ---------- the happy paths ----------

// The IO signs for M-1: one block holding the data signed, one DSC signature by the IO; the case stays resealed while M-2 is
// not back. The IO then signs for M-2 and the case closes. An item cannot be returned twice.
func TestApply_IOSignsForReturnedItemsInOneBlockEachAndTheCaseClosesWhenAllAreBack_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.resealedDevices(retA)
	m1c, m2, m2c := e.resealCols(retA, "M-1"), e.itemRow(retA, "M-2"), e.resealCols(retA, "M-2")
	if m1c.newSeal.String != newSeal1 {
		t.Fatalf("fixture: M-1 new seal = %v", m1c.newSeal) // without it the seal check below proves nothing
	}

	d1 := goodReturn1()
	b1 := e.applied(dsc(t, io, retA, "items.returned", d1), d1)
	if env, _ := ledger.ParseEnvelope(b1.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != io.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the IO", env)
	}
	e.wantReturned(retA, "M-1", m1c, an.ID, b1.N)
	if e.itemRow(retA, "M-2") != m2 || !reflect.DeepEqual(e.resealCols(retA, "M-2"), m2c) {
		t.Fatal("returning M-1 changed the row of M-2")
	}
	e.wantCase(retA, "resealed", b1.N)
	e.wantCaseState(retA, workflow.CaseResealed, workflow.ItemReturned, workflow.ItemResealed)

	e.refusedRows(dsc(t, io, retA, "items.returned", goodReturn1()), workflow.ErrOutOfOrder) // twice

	d2 := goodReturn2()
	b2 := e.applied(dsc(t, io, retA, "items.returned", d2), d2)
	e.wantReturned(retA, "M-2", m2c, an2.ID, b2.N)
	e.wantReturned(retA, "M-1", m1c, an.ID, b1.N)
	e.wantCase(retA, "closed", b2.N)
	e.wantCaseState(retA, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemReturned)
}

// One block may return several items. The person who handed them over may carry a rank and an ID (as in the acceptance).
func TestApply_OneBlockMayReturnSeveralItemsAndNamesWhoHandedThemOver_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.resealedDevices(retA)
	person := map[string]any{"name": "A. Khan", "rank": "Inspector", "id": "FL-204"}
	d := returnedBy(person, retEntry("M-2", newSeal2), retEntry("M-1", newSeal1))
	b := e.applied(dsc(t, io, retA, "items.returned", d), d)
	e.wantItem(retA, "M-1", "returned", an.ID, b.N)
	e.wantItem(retA, "M-2", "returned", an2.ID, b.N)
	e.wantCase(retA, "closed", b.N)
	e.wantCaseState(retA, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemReturned)
}

// An uploaded file is kept, not returned: the case closes when the device is back (FR-WF-14). An item not examined that is a
// file is kept too (D-29). The kept files keep their rows.
func TestApply_ACaseClosesWithAKeptFileOrAnItemNotExaminedWhenTheRestIsReturned_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.resealedKeptFile(retC)
	e.resealedNotExamined(retD)
	for _, ref := range []string{retC, retD} {
		e.wantCase(ref, "resealed", e.caseRow(ref).lastBlock)
		m2, m2c := e.itemRow(ref, "M-2"), e.resealCols(ref, "M-2")
		m1c := e.resealCols(ref, "M-1")
		b := e.mustApply(dsc(t, io, ref, "items.returned", goodReturn1()))
		e.wantReturned(ref, "M-1", m1c, an.ID, b.N)
		if e.itemRow(ref, "M-2") != m2 || !reflect.DeepEqual(e.resealCols(ref, "M-2"), m2c) {
			t.Fatalf("case %s: the row of M-2 changed", ref)
		}
		e.wantCase(ref, "closed", b.N)
	}
	e.wantCaseState(retC, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemKept)
	e.wantCaseState(retD, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemKept)
}

// The Lab Manager may keep the last resealed item after the other is returned: that keep closes the case, and item.kept writes it.
func TestApply_KeepingTheLastResealedItemAfterTheOtherIsReturnedClosesTheCase_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.resealedDevices(retA)
	r := e.mustApply(dsc(t, io, retA, "items.returned", goodReturn1()))
	e.wantItem(retA, "M-1", "returned", an.ID, r.N)
	k := keptData(neReason("M-2", keepWhy))
	b := e.applied(dsc(t, lm, retA, "item.kept", k), k)
	e.wantItem(retA, "M-2", "kept", an2.ID, b.N)
	e.wantCase(retA, "closed", b.N)
	e.wantCaseState(retA, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemKept)
}

// After the close nothing can be added to the case except a comment (D-16: comments in every state)
// and the IO's download of the report (D-41), unless the Lab Manager reopens it. Every other action of the table is
// refused with ErrOutOfOrder, whoever signs it; the refusal saves no block and changes no row.
func TestApply_EveryActionIsRefusedOnAClosedCase_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.resealedDevices(retG)
	e.mustApply(dsc(t, io, retG, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))))
	e.wantCase(retG, "closed", e.caseRow(retG).lastBlock)
	data := map[string]any{"items": []any{"M-1"}}
	key := secretsKey(t)
	for _, name := range workflow.Actions() {
		if name == "case.registered" || name == "comment.added" || name == "report.downloaded" {
			continue
		}
		if name == "secret.revealed" { // only RevealSecret writes it; Apply refuses it by name (D-36)
			for _, a := range []actor{io, an, tl, lm} {
				e.notRevealed(key, dsc(t, a, retG, name, data), workflow.ErrOutOfOrder)
			}
			continue
		}
		if name == "case.reopened" { // only the Lab Manager may, for an amended report (FR-WF-16; reopen_test.go)
			for _, a := range []actor{io, an, tl} {
				e.refusedRows(dsc(t, a, retG, name, data), workflow.ErrRole)
			}
			continue
		}
		// A closed case may be given a retention period and be erased (FR-RET-02; erasure_test.go).
		if name == "case.retention_set" || name == "erasure.ordered" {
			for _, a := range []actor{io, an, tl} {
				e.refusedRows(dsc(t, a, retG, name, data), workflow.ErrRole)
			}
			continue
		}
		k, err := workflow.KindOf(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range []actor{io, an, tl, lm} {
			s := dsc(t, a, retG, name, data)
			if k == workflow.Session {
				s = sess(t, a, retG, name, data)
			}
			e.refusedRows(s, workflow.ErrOutOfOrder)
		}
	}
}

// The IO and the seals are read from the ledger. Changing cases.io, items.new_seal_no or the registered seal in the working tables
// changes nobody's right and no expected seal.
func TestApply_TheIOAndTheSealAreReadFromTheLedgerNotTheWorkingTables_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.resealedDevices(retA)
	for _, q := range []string{
		`UPDATE cases SET io = 'u-io2' WHERE case_ref = $1`,
		`UPDATE items SET new_seal_no = 'S-7777' WHERE case_ref = $1 AND mark = 'M-1'`,
		`UPDATE items SET seal_no = 'S-7777' WHERE case_ref = $1 AND mark = 'M-1'`,
	} {
		if _, err := e.super.Exec(q, retA); err != nil {
			t.Fatal(err)
		}
	}
	e.refusedRows(dsc(t, io2, retA, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.refusedRows(dsc(t, io, retA, "items.returned", giveBack(retEntry("M-1", "S-7777"))), workflow.ErrMismatch)
	e.refusedRows(dsc(t, io, retA, "items.returned", goodReturn1()), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE cases SET io = $2 WHERE case_ref = $1`, retA, io.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.super.Exec(`UPDATE items SET new_seal_no = $2, seal_no = $3 WHERE case_ref = $1 AND mark = 'M-1'`, retA, newSeal1, sealReg); err != nil {
		t.Fatal(err)
	}
	b := e.mustApply(dsc(t, io, retA, "items.returned", goodReturn1())) // the ledger says io and newSeal1
	if r := e.itemRow(retA, "M-1"); r.status != "returned" || r.lastBlock != b.N {
		t.Fatalf("M-1 = %+v", r)
	}
}

// ---------- refusals (one database; a refusal saves no block and changes no row, which refusedRows checks) ----------

// Case A is resealed with two devices. B is resealed with M-1 returned. C is resealed with M-2 (a file) kept. D is resealed with
// M-2 not examined. E is released (nothing re-sealed). F is in final review. G is closed.
func TestApply_ReturnIsRefusedForBadDataRoleKindIOSealAndState_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.resealedDevices(retA)
	e.resealedDevices(retB)
	e.mustApply(dsc(t, io, retB, "items.returned", goodReturn1()))
	e.resealedKeptFile(retC)
	e.resealedNotExamined(retD)
	e.releasedDevices(retE, an, an2)
	e.finalReview(retF)
	e.resealedDevices(retG)
	e.mustApply(dsc(t, io, retG, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))))

	// A block that names no item cannot be placed in a state, so the state machine refuses it before the data is read.
	for _, d := range []map[string]any{{}, {"returns": []any{}}, returnedBy(person("A. Khan"))} {
		e.refusedRows(dsc(t, io, retA, "items.returned", d), workflow.ErrUnknownItem)
	}
	badShape := map[string]any{"items": []any{"M-1"}} // names M-1 and nothing else: invalid, but the state and the role come first

	top := func(f func(m map[string]any)) map[string]any { return returnWith(f) }
	del := func(key string) func(en map[string]any) { return func(en map[string]any) { delete(en, key) } }
	set := func(key string, v any) func(en map[string]any) { return func(en map[string]any) { en[key] = v } }
	bad := []struct {
		name string
		data map[string]any
	}{
		{"returns missing", top(func(m map[string]any) { delete(m, "returns") })},
		{"returns is empty", top(func(m map[string]any) { m["returns"] = []any{} })},
		{"handed_over_by missing", top(func(m map[string]any) { delete(m, "handed_over_by") })},
		{"handed_over_by is text", top(func(m map[string]any) { m["handed_over_by"] = "A. Khan" })},
		{"handed_over_by without a name", top(func(m map[string]any) { m["handed_over_by"] = map[string]any{"rank": "Inspector"} })},
		{"handed_over_by name blank", top(func(m map[string]any) { m["handed_over_by"] = map[string]any{"name": "  "} })},
		{"handed_over_by key unknown", top(func(m map[string]any) { m["handed_over_by"] = map[string]any{"name": "A. Khan", "phone": "1"} })},
		{"handed_over_by rank is a number", top(func(m map[string]any) { m["handed_over_by"] = map[string]any{"name": "A. Khan", "rank": int64(3)} })},
		{"received_by is not a field", top(func(m map[string]any) { m["received_by"] = person("R. Sharma") })},
		{"condition is not a field", top(func(m map[string]any) { m["condition_returned"] = arrival(photoABC) })},
		{"key unknown", top(func(m map[string]any) { m["reason"] = "ok" })},
		{"an item without an entry", top(func(m map[string]any) { m["items"] = []any{"M-1", "M-2"} })},
		{"an entry for an item not in items", top(func(m map[string]any) { m["items"] = []any{"M-2"} })},
		{"mark twice in items", top(func(m map[string]any) { m["items"] = []any{"M-1", "M-1"} })},
		{"two entries for one mark", top(func(m map[string]any) {
			m["items"] = []any{"M-1", "M-2"}
			m["returns"] = append(m["returns"].([]any), retEntry("M-1", newSeal1))
		})},
		{"mark in other capitals", entryWith(set("mark", "m-1"))},
		{"mark missing", entryWith(del("mark"))},
		{"seal missing", entryWith(del("seal_no"))},
		{"seal empty", entryWith(set("seal_no", ""))},
		{"seal blank", entryWith(set("seal_no", "   "))},
		{"seal is a number", entryWith(set("seal_no", int64(2001)))},
		{"seal has a control character", entryWith(set("seal_no", "S-20\n01"))},
		{"entry key unknown", entryWith(set("condition", "good"))},
		{"entry has the impression", entryWith(set("seal_impression", hashOf(photoABC)))},
	}
	for _, b := range bad {
		ok := t.Run("bad data: "+b.name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, io, retA, "items.returned", b.data), workflow.ErrInvalid)
		})
		if !ok {
			return // a return that was wrongly accepted has changed the case, so the rest would fail for another reason
		}
	}
	e.t = t

	// The seal read on receipt must be the new seal of the ledger: the registered one (broken), the other item's, one of no item,
	// the right one in other capitals.
	for _, s := range []string{sealReg, newSeal2, "S-9999", "s-2001"} {
		e.refusedRows(dsc(t, io, retA, "items.returned", giveBack(retEntry("M-1", s))), workflow.ErrMismatch)
	}
	e.refusedRows(dsc(t, io, retA, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", sealReg))), workflow.ErrMismatch)

	// Only the IO of the case, from the ledger. The shape is checked before the IO, the IO before the seals.
	e.refusedRows(dsc(t, io2, retA, "items.returned", goodReturn1()), workflow.ErrNotIO)
	e.refusedRows(dsc(t, io2, retA, "items.returned", giveBack(retEntry("M-1", "S-9999"))), workflow.ErrNotIO)
	e.refusedRows(dsc(t, io2, retA, "items.returned", badShape), workflow.ErrInvalid)

	// Only an IO (SDS 10.3 row 12); the role is checked before the data.
	for _, a := range []actor{an, an2, tl, lm, sa, au} {
		e.refusedRows(dsc(t, a, retA, "items.returned", goodReturn1()), workflow.ErrRole)
		e.refusedRows(dsc(t, a, retA, "items.returned", badShape), workflow.ErrRole)
	}
	e.refusedRows(sess(t, io, retA, "items.returned", goodReturn1()), workflow.ErrWrongKind)

	// Only a resealed case and only resealed items; the state is checked before the data. A block that names one item that cannot
	// be returned changes nothing, also for the item that can.
	e.refusedRows(dsc(t, io, retB, "items.returned", goodReturn1()), workflow.ErrOutOfOrder) // already returned
	e.refusedRows(dsc(t, io, retB, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, io, retC, "items.returned", goodReturn2()), workflow.ErrOutOfOrder) // M-2 is kept
	e.refusedRows(dsc(t, io, retC, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, io, retD, "items.returned", goodReturn2()), workflow.ErrOutOfOrder) // M-2 was not examined and is kept
	e.refusedRows(dsc(t, io, retE, "items.returned", goodReturn1()), workflow.ErrOutOfOrder) // not re-sealed: the case is released
	e.refusedRows(dsc(t, io, retE, "items.returned", badShape), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, io, retF, "items.returned", goodReturn1()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, io, retG, "items.returned", goodReturn1()), workflow.ErrOutOfOrder) // closed
	e.refusedRows(dsc(t, io, retA, "items.returned", giveBack(retEntry("M-9", newSeal1))), workflow.ErrUnknownItem)
}

// ---------- Rebuild ----------

// A: both returned, closed. B: M-1 returned (resealed). C: file kept, device returned (closed). D: M-2 not examined, M-1 returned
// (closed). Q: both returned in one block (closed). R: M-1 returned, then M-2 kept (closed). P: re-sealed, nothing returned.
func (e env) returnPaths() {
	e.t.Helper()
	e.resealedDevices(retA)
	e.mustApply(dsc(e.t, io, retA, "items.returned", goodReturn1()))
	e.mustApply(dsc(e.t, io, retA, "items.returned", goodReturn2()))
	e.resealedDevices(retB)
	e.mustApply(dsc(e.t, io, retB, "items.returned", goodReturn1()))
	e.resealedKeptFile(retC)
	e.mustApply(dsc(e.t, io, retC, "items.returned", goodReturn1()))
	e.resealedNotExamined(retD)
	e.mustApply(dsc(e.t, io, retD, "items.returned", goodReturn1()))
	e.resealedDevices(caseQ)
	e.mustApply(dsc(e.t, io, caseQ, "items.returned", returnedBy(map[string]any{"name": "A. Khan", "rank": "Inspector"},
		retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))))
	e.resealedDevices("77/2026")
	e.mustApply(dsc(e.t, io, "77/2026", "items.returned", goodReturn1()))
	e.mustApply(dsc(e.t, lm, "77/2026", "item.kept", keptData(neReason("M-2", keepWhy))))
	e.resealedDevices(caseP)
}

func TestRebuild_GivesTheSameRowsAsTheLiveReturnsAndTheClose_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.returnPaths()
	live := e.dump()
	// Without these the comparison would prove nothing.
	for ref, want := range map[string]string{retA: "closed", retB: "resealed", retC: "closed", retD: "closed", caseQ: "closed", "77/2026": "closed", caseP: "resealed"} {
		if r := e.caseRow(ref); r.status != want {
			t.Fatalf("live case row %s = %+v, want %s", ref, r, want)
		}
	}
	if r := e.itemRow(retB, "M-1"); r.status != "returned" {
		t.Fatalf("live item row = %+v", r)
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
func TestRebuild_RefusesAReturnThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(e env) // ends with the bad block seeded
		want  error
	}{
		{"a return by an IO who is not the IO of the case", func(e env) {
			e.addUser(io2, "Second IO")
			e.resealedDevices(retA)
			e.seedAssigned(dsc(e.t, io2, retA, "items.returned", goodReturn1()))
		}, workflow.ErrNotIO},
		{"a return of a seal that is not the new seal", func(e env) {
			e.resealedDevices(retA)
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", giveBack(retEntry("M-1", sealReg))))
		}, workflow.ErrMismatch},
		{"a return of the other item's new seal", func(e env) {
			e.resealedDevices(retA)
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", giveBack(retEntry("M-1", newSeal2))))
		}, workflow.ErrMismatch},
		{"a return with no one named as handing it over", func(e env) {
			e.resealedDevices(retA)
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", returnWith(func(m map[string]any) { delete(m, "handed_over_by") })))
		}, workflow.ErrInvalid},
		{"a return with a condition", func(e env) {
			e.resealedDevices(retA)
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", returnWith(func(m map[string]any) { m["condition_returned"] = arrival(photoABC) })))
		}, workflow.ErrInvalid},
		{"a return of an item that is not re-sealed", func(e env) {
			e.releasedDevices(retA, an, an2)
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", goodReturn1()))
		}, workflow.ErrOutOfOrder},
		{"a return of an item that is kept", func(e env) {
			e.resealedKeptFile(retA)
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", goodReturn2()))
		}, workflow.ErrOutOfOrder},
		{"a return of an item already returned", func(e env) {
			e.resealedDevices(retA)
			e.mustApply(dsc(e.t, io, retA, "items.returned", goodReturn1()))
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", goodReturn1()))
		}, workflow.ErrOutOfOrder},
		{"a return on a closed case", func(e env) {
			e.resealedDevices(retA)
			e.mustApply(dsc(e.t, io, retA, "items.returned", giveBack(retEntry("M-1", newSeal1), retEntry("M-2", newSeal2))))
			e.seedAssigned(dsc(e.t, io, retA, "items.returned", goodReturn1()))
		}, workflow.ErrOutOfOrder},
		{"a return by an analyst", func(e env) {
			e.resealedDevices(retA)
			e.seedAssigned(dsc(e.t, an, retA, "items.returned", goodReturn1()))
		}, workflow.ErrRole},
		{"a return signed as a session action", func(e env) {
			e.resealedDevices(retA)
			e.seedAssigned(sess(e.t, io, retA, "items.returned", goodReturn1()))
		}, workflow.ErrWrongKind},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			e.refusedRebuildIs(c.want, c.name)
		})
	}
}

// ---------- MVP scenario step 12 ----------

// mvp.md 3 step 12: "The analysts re-seal the items, and R. Sharma signs for each returned item. Expected: the case closes."
// Built as the scenario tells it, as far as the built features go: the IO registers the case, the Lab Manager accepts it, the
// Team Lead assigns the items to two analysts, each analyst receives, images and reports, the Team Lead approves, the Lab Manager
// releases, the IO downloads the report, each analyst re-seals their item, and the IO signs for each returned item in a block of its
// own. Not built yet, so not here: the signing program, the Auditor and its receipts, the hold and the screens.
func TestMVPScenarioStep12_AnalystsResealAndTheIOSignsForEachReturnedItemAndTheCaseCloses_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(retA, an, an2) // steps 1 to 9: registration, acceptance, assignment, receipt, imaging, reports, review, release
	dl := map[string]any{"items": []any{relEntry("M-1", repSHA1), relEntry("M-2", repSHA2)}}
	e.mustApply(sess(t, io, retA, "report.downloaded", dl)) // step 10: the IO downloads the case report
	e.wantCaseState(retA, workflow.CaseReleased, workflow.ItemReported, workflow.ItemReported)

	// Step 12, first half: each analyst re-seals the items assigned to them.
	e.mustApply(dsc(t, an, retA, "items.resealed", goodReseal1()))
	e.mustApply(dsc(t, an2, retA, "items.resealed", goodReseal2()))
	e.wantCaseState(retA, workflow.CaseResealed, workflow.ItemResealed, workflow.ItemResealed)
	e.wantCase(retA, "resealed", e.caseRow(retA).lastBlock)

	// Second half: the IO signs for each returned item.
	r1 := e.mustApply(dsc(t, io, retA, "items.returned", goodReturn1()))
	e.wantCaseState(retA, workflow.CaseResealed, workflow.ItemReturned, workflow.ItemResealed)
	e.wantCase(retA, "resealed", r1.N)
	r2 := e.mustApply(dsc(t, io, retA, "items.returned", goodReturn2()))

	// Expected: the case closes, in the ledger and in the working rows.
	e.wantCaseState(retA, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemReturned)
	e.wantCase(retA, "closed", r2.N)
	e.wantItem(retA, "M-1", "returned", an.ID, r1.N)
	e.wantItem(retA, "M-2", "returned", an2.ID, r2.N)

	// The custody trail of the case, in order, each custody step signed by the officer's DSC and the download a session action.
	var got []string
	for _, b := range e.caseBlocks(retA) {
		env, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		var c struct{ Action, Actor string }
		if err := json.Unmarshal(env.Content, &c); err != nil {
			t.Fatal(err)
		}
		got = append(got, c.Action)
		if (c.Action == "report.downloaded") != (len(env.Signatures) == 0 && env.Session != 0) {
			t.Errorf("block %d (%s): signatures %d, session %d: wrong kind", b.N, c.Action, len(env.Signatures), env.Session)
		}
		if c.Action == "items.returned" && (len(env.Signatures) != 1 || env.Signatures[0].By != io.ID || c.Actor != io.ID) {
			t.Errorf("block %d: the return must be signed by the IO", b.N)
		}
	}
	want := []string{"case.registered", "case.accepted", "items.assigned",
		"items.received", "item.imaged", "report.signed", "items.received", "item.imaged", "report.signed",
		"review.approved", "report.released", "report.downloaded",
		"items.resealed", "items.resealed", "items.returned", "items.returned"}
	if !slices.Equal(got, want) {
		t.Errorf("the actions of the case in the ledger =\n%v\nwant\n%v", got, want)
	}
	// Nothing more can be done: the case is closed.
	e.refusedRows(dsc(t, io, retA, "items.returned", goodReturn1()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, lm, retA, "item.kept", keptData(neReason("M-1", keepWhy))), workflow.ErrOutOfOrder)
}

// ---------- a case with nothing to return closes (FR-WF-14, the spec over F4.1) ----------

// Next, the mixed path that already worked: a case that reaches resealed with an item left to return still needs the return, and
// a kept item does not need one. When no item is left to return, the keep that finishes the case closes it from released.
func TestNext_ACaseClosesWhenNothingIsLeftToReturnAndNotBefore_FR_WF_14(t *testing.T) {
	k := workflow.ItemKept
	cases := []struct {
		name string
		from workflow.State
		act  workflow.Action
		want workflow.State
	}{
		{"released, every item kept at once", st(workflow.CaseReleased, both(workflow.ItemReported)), act("item.kept", "M-1", "M-2"), st(workflow.CaseClosed, both(k))},
		{"released, the last item kept", st(workflow.CaseReleased, two(k, workflow.ItemReported)), act("item.kept", "M-2"), st(workflow.CaseClosed, both(k))},
		{"released, one kept and one not examined stays released", st(workflow.CaseReleased, two(workflow.ItemNotExamined, workflow.ItemReported)), act("item.kept", "M-2"), st(workflow.CaseReleased, two(workflow.ItemNotExamined, k))},
		{"released, one resealed and one kept still needs the return", st(workflow.CaseReleased, two(workflow.ItemResealed, workflow.ItemReported)), act("item.kept", "M-2"), st(workflow.CaseResealed, two(workflow.ItemResealed, k))},
		{"released, one kept and one resealed still needs the return", st(workflow.CaseReleased, two(k, workflow.ItemReported)), act("items.resealed", "M-2"), st(workflow.CaseResealed, two(k, workflow.ItemResealed))},
		{"resealed, the return of the last item", st(workflow.CaseResealed, two(k, workflow.ItemResealed)), act("items.returned", "M-2"), st(workflow.CaseClosed, two(k, workflow.ItemReturned))},
		{"resealed, one left to return stays resealed", st(workflow.CaseResealed, both(workflow.ItemResealed)), act("item.kept", "M-1"), st(workflow.CaseResealed, two(k, workflow.ItemResealed))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := workflow.Next(c.from, c.act)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Next = %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}

// Through Apply: the keep that finishes the case closes it from released, in the same block, and the case row says so.
// A: a device and a file, both kept in one block. B: one kept, then the other. C: M-2 not examined, M-1 kept, then M-2.
func TestApply_KeepingTheLastItemClosesTheCaseWhenNothingIsLeftToReturn_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.releasedFiles(retA)
	e.releasedFiles(retB)
	e.releasedNotExamined(retC)

	k := keptData(neReason("M-1", keepWhy), neReason("M-2", keepWhy))
	b := e.applied(dsc(t, lm, retA, "item.kept", k), k)
	e.wantItem(retA, "M-1", "kept", an.ID, b.N)
	e.wantItem(retA, "M-2", "kept", an2.ID, b.N)
	e.wantCase(retA, "closed", b.N)
	e.wantCaseState(retA, workflow.CaseClosed, workflow.ItemKept, workflow.ItemKept)

	b1 := e.mustApply(dsc(t, lm, retB, "item.kept", keptData(neReason("M-1", keepWhy))))
	e.wantCase(retB, "released", b1.N)
	b2 := e.mustApply(dsc(t, lm, retB, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.wantCase(retB, "closed", b2.N)
	e.wantCaseState(retB, workflow.CaseClosed, workflow.ItemKept, workflow.ItemKept)

	b3 := e.mustApply(dsc(t, lm, retC, "item.kept", keptData(neReason("M-1", keepWhy))))
	e.wantCase(retC, "released", b3.N) // D-29: the item not examined still holds the case open
	e.wantCaseState(retC, workflow.CaseReleased, workflow.ItemKept, workflow.ItemNotExamined)
	b4 := e.mustApply(dsc(t, lm, retC, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.wantCase(retC, "closed", b4.N)
	e.wantCaseState(retC, workflow.CaseClosed, workflow.ItemKept, workflow.ItemKept)

	// Closed: nothing more, not even another keep or a return.
	e.refusedRows(dsc(t, lm, retA, "item.kept", keptData(neReason("M-1", keepWhy))), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, io, retA, "items.returned", goodReturn1()), workflow.ErrOutOfOrder)
}

func TestRebuild_GivesTheSameRowsForCasesClosedByKeeping_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.releasedFiles(retA)
	e.mustApply(dsc(t, lm, retA, "item.kept", keptData(neReason("M-1", keepWhy), neReason("M-2", keepWhy))))
	e.releasedNotExamined(retC)
	e.mustApply(dsc(t, lm, retC, "item.kept", keptData(neReason("M-1", keepWhy))))
	e.mustApply(dsc(t, lm, retC, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.releasedFiles(retB)
	e.mustApply(dsc(t, lm, retB, "item.kept", keptData(neReason("M-1", keepWhy)))) // stays released
	live := e.dump()
	for ref, want := range map[string]string{retA: "closed", retC: "closed", retB: "released"} {
		if r := e.caseRow(ref); r.status != want {
			t.Fatalf("live case row %s = %+v, want %s", ref, r, want)
		}
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// Closing a case does not take the report away from its IO (FR-WF-08, D-41). Nobody else gets it.
func TestApply_TheIOStillDownloadsTheReportOfAClosedCase_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.releasedFiles(recvA)
	e.mustApply(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-1", keepWhy), neReason("M-2", keepWhy))))
	if s := e.stateOf(recvA); s.Case != workflow.CaseClosed {
		t.Fatalf("state %+v, want closed", s)
	}
	for _, a := range []actor{an, tl, lm} {
		e.refusedRows(sess(t, a, recvA, "report.downloaded", goodRelease()), workflow.ErrRole)
	}
	before := e.stateOf(recvA)
	e.mustApply(sess(t, io, recvA, "report.downloaded", goodRelease()))
	if after := e.stateOf(recvA); !reflect.DeepEqual(after, before) {
		t.Fatalf("a download changed the state: %+v -> %+v", before, after)
	}
	e.rebuildsAsLive()
}
