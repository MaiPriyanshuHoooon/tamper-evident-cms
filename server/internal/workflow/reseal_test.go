package workflow_test

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.11; FR-WF-13, FR-WF-09, FR-WF-10, FR-LED-04; SDS 2.1 items columns, 10.1 to 10.3 row 11; D-16, D-20, D-24).
//
// SRS FR-WF-13: "Step 11: the analyst re-seals each item and records the new seal number and impression, condition and
// photograph". SDS 10.3 row 11: items.resealed, DSC, "The item's analyst, or the one named for re-sealing", "New seal, condition,
// photograph. Uploaded files become Kept on release, with no action"; item.kept, DSC, Lab Manager, "The reason for keeping".
// SDS 2.1 items table: condition_resealed, new_seal_no, kept_reason. Done when (phases/, M4 F4.11): "Re-seal is a signed block".
//
// ACTION NAMES (state.go, unchanged): "items.resealed" (plural, as the rules table has it) and "item.kept". The state machine
// is already built and tested (next_test.go); F4.11 adds the data checks (checkContent), the working rows (writeDecision) and
// the same two hooks in Rebuild (hasContentCheck, checkDecision). No migration: the columns exist (0010_items.sql).
//
// API (new): none. Both actions are tested through Apply and Rebuild.
//
// DATA OF items.resealed (strict, as D-14 and D-17 to D-24). Exactly two keys:
//
//	"items":   [mark, ...]   the marks, each once, at least one (parseMarks, as every item action)
//	"reseals": [entry, ...]  exactly one entry for each mark, in any order, each mark once
//
// an entry has exactly these four keys (no other, no null, no missing):
//
//	"mark":               a mark that is in "items"
//	"new_seal_no":        text (cases.Text: not blank, 500 characters at most, no control character), and NOT the seal number
//	                      that the item has in the case.registered block (the seal was broken to examine the item, so the same
//	                      number cannot be the new seal). Read from the ledger, not from the working table. D-26 (new).
//	"seal_impression":    {"alg": "SHA-256", "sha256": "<hex>"}: a photograph of the impression of the new seal, a stored file
//	                      (the same form intake records a seal impression in: a document by its fingerprint)
//	"condition_resealed": the form cases.ParseCondition reads (power, isolation, optional battery, damage, sim_present,
//	                      card_present, and "photographs": at least one {alg, sha256}); every photograph a stored file
//
// "Photograph" of FR-WF-13 is the photographs of the condition; there is no separate field. One block may re-seal several
// items, all of the signing analyst. An item of type digital_files (an uploaded file) has no seal: re-sealing it is ErrInvalid.
// Such an item is dealt with by item.kept (the Lab Manager), see below; the SDS wording "become Kept on release, with no
// action" is NOT built here (the release leaves them "reported", D-24), so the Lab Manager signs item.kept for them (decision).
//
// WHO AND WHEN (items.resealed). Role: Analyst only (ErrRole for every other role, also the admin and auditor roles, before the
// data is read). The actor must be the analyst of EVERY item named, as the latest items.assigned block of the ledger says, not
// the working column (ErrNotAssigned). Re-sealing by another analyst, named for it, is F4.13 (item.reseal_assigned); until then
// the analyst of the item is the only one. State (state.go, tested in next_test.go): the case is released, every item named
// is reported; anything else is ErrOutOfOrder (a not-examined item included), an unknown mark is ErrUnknownItem. A session
// block is ErrWrongKind. Order: state, role, shape (ErrInvalid), analyst (ErrNotAssigned), values (ErrInvalid: the new seal
// number, the item type, the stored files), signature.
//
// DATA OF item.kept (SDS 10.3 row 11 names "The reason for keeping"): the shape of item.not_examined, checkReasons:
// {"items": [marks], "reasons": [{"mark", "reason"}, ...]}, one non-blank reason for each mark. Lab Manager only (ErrRole).
// State as state.go: case released or resealed, the item reported or resealed. FR-WF-14 (F4.12) adds the closing of the case.
//
// ROWS (writeDecision). items.resealed: for each item named, items.status = "resealed", items.new_seal_no = the new seal number,
// items.condition_resealed = the condition in the stored form (cases.ConditionJSON, as condition_arrived), items.last_block =
// the block number; cases.status = the state Next gave ("released" until every item is resealed, kept or not examined, then
// "resealed") and cases.last_block = the block number. Items not named are not touched. There is NO column for the impression:
// it lives in the signed block only (the block holds the data signed, which the tests compare). item.kept: items.status = "kept",
// items.kept_reason = the reason, items.last_block, and the case row as above. items.analyst is never changed.
// Rebuild writes the same rows and repeats every check, with the users and the assigned analyst as at that block.
//
// EXISTING TESTS CHANGED: none. No existing test sends items.resealed or item.kept to Apply or Rebuild; next_test.go and
// roles_test.go use them with Next and CheckRole only, and hold_test.go's loop over Actions() sends a block that is refused
// whatever its data (held case) or only has to be "not ErrHeld" (case B).

const (
	newSeal1 = "S-2001"
	newSeal2 = "S-2002"
	keepWhy  = "The item is the subject of a pending appeal; the court has ordered it kept at the facility."
)

// resealEntry is the entry of one item: a new seal, the impression photograph and the condition with one photograph.
func resealEntry(mark, seal, impression, photo string) map[string]any {
	return map[string]any{"mark": mark, "new_seal_no": seal, "seal_impression": hashOf(impression),
		"condition_resealed": arrival(photo)}
}

// resealData is the data of items.resealed: the marks are those of the entries, in order.
func resealData(entries ...map[string]any) map[string]any {
	rs := []any{}
	for _, en := range entries {
		rs = append(rs, en)
	}
	return map[string]any{"items": marksOf(entries), "reseals": rs}
}

func goodReseal1() map[string]any {
	return resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoABC))
}

func goodReseal2() map[string]any {
	return resealData(resealEntry("M-2", newSeal2, photoABC, photoABCDBC))
}

// resealWith is the data of one item (M-1), its entry changed by f.
func resealWith(f func(en map[string]any)) map[string]any {
	en := resealEntry("M-1", newSeal1, photoABCDBC, photoABC)
	d := resealData(en)
	f(en)
	return d
}

// condWith is the data of one item (M-1) whose condition is changed by f.
func condWith(f func(c map[string]any)) map[string]any {
	return resealWith(func(en map[string]any) { f(en["condition_resealed"].(map[string]any)) })
}

func keptData(entries ...map[string]any) map[string]any { return notExaminedData(entries...) }

// releasedDevices readies case ref (two devices, M-1 of a1 and M-2 of a2) as released: every item reported, reviewed, released.
func (e env) releasedDevices(ref string, a1, a2 actor) {
	e.t.Helper()
	e.registerReal(ref, "urgent")
	e.accept(ref, "urgent")
	e.mustApply(dsc(e.t, tl, ref, "items.assigned", assignData("M-1", a1.ID, "M-2", a2.ID)))
	e.storeReportFiles()
	for _, it := range []struct {
		a    actor
		mark string
	}{{a1, "M-1"}, {a2, "M-2"}} {
		e.mustApply(dsc(e.t, it.a, ref, "items.received", recvData(false, devEntry(it.mark))))
		e.mustApply(dsc(e.t, it.a, ref, "item.imaged", imagedData(it.mark, photoABC, photoABC)))
		e.mustApply(dsc(e.t, it.a, ref, "report.signed", goodReport(it.mark)))
	}
	e.mustApply(dsc(e.t, tl, ref, "review.approved", approveData()))
	e.mustApply(dsc(e.t, lm, ref, "report.released", goodRelease()))
}

// releasedFiles readies case ref as released with M-1 a device (analyst an) and M-2 an uploaded file (analyst an2).
func (e env) releasedFiles(ref string) {
	e.t.Helper()
	e.finalReview(ref)
	e.mustApply(dsc(e.t, lm, ref, "report.released", goodRelease()))
}

// releasedNotExamined readies case ref as released with M-1 reported and M-2 (an uploaded file) not examined; both are an's.
func (e env) releasedNotExamined(ref string) {
	e.t.Helper()
	e.finalReviewNotExamined(ref)
	e.mustApply(dsc(e.t, lm, ref, "report.released", releaseData(relEntry("M-1", repSHA1), relNotExamined("M-2"))))
}

// resealCols are the columns F4.11 writes besides status and last_block.
type resealCols struct {
	newSeal, kept sql.NullString
	cond          map[string]any // nil when NULL
}

func (e env) resealCols(ref, mark string) resealCols {
	e.t.Helper()
	var r resealCols
	var raw []byte
	if err := e.app.QueryRow(`SELECT new_seal_no, condition_resealed, kept_reason FROM items WHERE case_ref = $1 AND mark = $2`, ref, mark).
		Scan(&r.newSeal, &raw, &r.kept); err != nil {
		e.t.Fatalf("read item %s/%s: %v", ref, mark, err)
	}
	if raw != nil {
		if err := json.Unmarshal(raw, &r.cond); err != nil {
			e.t.Fatal(err)
		}
	}
	return r
}

// wantResealed checks the row of an item re-sealed by block n with the seal and the condition (the photo of arrival(photo)).
func (e env) wantResealed(ref, mark, seal, photo string, n int64) {
	e.t.Helper()
	e.wantItem(ref, mark, "resealed", e.itemRow(ref, mark).analyst.String, n)
	c := e.resealCols(ref, mark)
	if c.newSeal.String != seal || !c.newSeal.Valid || c.kept.Valid {
		e.t.Errorf("item %s/%s: new_seal_no = %v, kept_reason = %v, want %q and NULL", ref, mark, c.newSeal, c.kept, seal)
	}
	if want := asJSON(e.t, arrival(photo)); !reflect.DeepEqual(c.cond, want) {
		e.t.Errorf("item %s/%s: condition_resealed = %v, want %v", ref, mark, c.cond, want)
	}
}

// ---------- the happy paths: one signed block ----------

// An analyst re-seals M-1: one block holding the data signed (the impression included), one DSC signature, rows written; the case
// stays released while M-2 is not done. The other analyst then re-seals M-2 and the case moves to resealed. An item cannot be
// re-sealed twice.
func TestApply_AnalystResealsAnItemInOneSignedBlockAndTheCaseMovesWhenAllAreDone_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	m2 := e.itemRow(recvA, "M-2")
	m2c := e.resealCols(recvA, "M-2")

	d1 := goodReseal1()
	b1 := e.applied(dsc(t, an, recvA, "items.resealed", d1), d1)
	if env, _ := ledger.ParseEnvelope(b1.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != an.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the analyst", env)
	}
	e.wantResealed(recvA, "M-1", newSeal1, photoABC, b1.N)
	if e.itemRow(recvA, "M-2") != m2 || !reflect.DeepEqual(e.resealCols(recvA, "M-2"), m2c) {
		t.Fatal("re-sealing M-1 changed the row of M-2")
	}
	e.wantCase(recvA, "released", b1.N)
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemResealed, workflow.ItemReported)

	e.refusedRows(dsc(t, an, recvA, "items.resealed", goodReseal1()), workflow.ErrOutOfOrder) // twice
	if c := e.resealCols(recvA, "M-1"); c.newSeal.String != newSeal1 {
		t.Fatalf("a refused second re-seal changed the new seal: %v", c.newSeal)
	}

	d2 := goodReseal2()
	b2 := e.applied(dsc(t, an2, recvA, "items.resealed", d2), d2)
	e.wantResealed(recvA, "M-2", newSeal2, photoABCDBC, b2.N)
	e.wantResealed(recvA, "M-1", newSeal1, photoABC, b1.N)
	e.wantCase(recvA, "resealed", b2.N)
	e.wantCaseState(recvA, workflow.CaseResealed, workflow.ItemResealed, workflow.ItemResealed)
}

// One block may re-seal several items of the signing analyst, each with its own seal and condition.
func TestApply_OneBlockMayResealSeveralItemsOfTheSigningAnalyst_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an)
	d := resealData(resealEntry("M-2", newSeal2, photoABC, photoABCDBC), resealEntry("M-1", newSeal1, photoABCDBC, photoABC))
	b := e.applied(dsc(t, an, recvA, "items.resealed", d), d)
	e.wantResealed(recvA, "M-1", newSeal1, photoABC, b.N)
	e.wantResealed(recvA, "M-2", newSeal2, photoABCDBC, b.N)
	e.wantCase(recvA, "resealed", b.N)
	e.wantCaseState(recvA, workflow.CaseResealed, workflow.ItemResealed, workflow.ItemResealed)
}

// An item signed "Not examined" still has to be re-sealed or kept: the case stays released until then (D-29).
func TestApply_AnItemNotExaminedHoldsTheCaseAfterTheOtherIsResealed_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedNotExamined(recvA)
	m2, m2c := e.itemRow(recvA, "M-2"), e.resealCols(recvA, "M-2")
	d := goodReseal1()
	b := e.applied(dsc(t, an, recvA, "items.resealed", d), d)
	e.wantResealed(recvA, "M-1", newSeal1, photoABC, b.N)
	if e.itemRow(recvA, "M-2") != m2 || !reflect.DeepEqual(e.resealCols(recvA, "M-2"), m2c) {
		t.Fatal("the row of the item not examined changed")
	}
	e.wantCase(recvA, "released", b.N)
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemResealed, workflow.ItemNotExamined)
}

// The analyst of an item is the one the ledger names. items.analyst is a working copy: changing it changes nobody's right.
func TestApply_TheResealingAnalystIsReadFromTheLedgerNotTheWorkingTable_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	for _, set := range []string{`'u-an2'`, `NULL`} {
		if _, err := e.super.Exec(`UPDATE items SET analyst = `+set+` WHERE case_ref = $1 AND mark = 'M-1'`, recvA); err != nil {
			t.Fatal(err)
		}
		e.refusedRows(dsc(t, an2, recvA, "items.resealed", resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoABC))), workflow.ErrNotAssigned)
	}
	e.refusedRows(dsc(t, an, recvA, "items.resealed", goodReseal1()), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE items SET analyst = $2 WHERE case_ref = $1 AND mark = 'M-1'`, recvA, an.ID); err != nil {
		t.Fatal(err)
	}
	b := e.mustApply(dsc(t, an, recvA, "items.resealed", goodReseal1())) // the ledger says an
	if r := e.itemRow(recvA, "M-1"); r.status != "resealed" || r.lastBlock != b.N {
		t.Fatalf("M-1 = %+v", r)
	}
}

// ---------- refusals (one database; a refusal saves no block and changes no row, which refusedRows checks) ----------

// Case A is released with M-1 a device of an and M-2 an uploaded file of an2. Case B is released with M-2 not examined (both an's).
// Case C is in final review.
func TestApply_ResealIsRefusedForBadDataRoleKindAnalystAndState_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedFiles(recvA)
	e.releasedNotExamined(recvB)
	e.finalReview(recvC)

	// A block that names no item cannot be placed in a state, so the state machine refuses it before the data is read.
	for _, d := range []map[string]any{{}, {"reseals": []any{}}, resealData()} {
		e.refusedRows(dsc(t, an, recvA, "items.resealed", d), workflow.ErrUnknownItem)
	}
	badShape := map[string]any{"items": []any{"M-1"}} // names M-1 and nothing else: invalid, but the state and the role come first

	top := func(f func(m map[string]any)) map[string]any {
		m := goodReseal1()
		f(m)
		return m
	}
	entry := func(f func(en map[string]any)) map[string]any { return resealWith(f) }
	setHash := func(key string, h any) func(en map[string]any) {
		return func(en map[string]any) { en[key] = h }
	}
	del := func(key string) func(en map[string]any) {
		return func(en map[string]any) { delete(en, key) }
	}
	bad := []struct {
		name string
		data map[string]any
	}{
		{"reseals missing", top(func(m map[string]any) { delete(m, "reseals") })},
		{"reseals is empty", top(func(m map[string]any) { m["reseals"] = []any{} })},
		{"key unknown", top(func(m map[string]any) { m["reason"] = "ok" })},
		{"an item without an entry", top(func(m map[string]any) { m["items"] = []any{"M-1", "M-2"} })},
		{"an entry for an item not in items", top(func(m map[string]any) { m["items"] = []any{"M-2"} })},
		{"mark twice in items", top(func(m map[string]any) { m["items"] = []any{"M-1", "M-1"} })},
		{"two entries for one mark", top(func(m map[string]any) {
			m["items"] = []any{"M-1", "M-2"}
			m["reseals"] = append(m["reseals"].([]any), resealEntry("M-1", newSeal2, photoABC, photoABC))
		})},
		{"mark in other capitals", entry(func(en map[string]any) { en["mark"] = "m-1" })},
		{"mark missing", entry(del("mark"))},
		{"new seal missing", entry(del("new_seal_no"))},
		{"new seal empty", entry(setHash("new_seal_no", ""))},
		{"new seal blank", entry(setHash("new_seal_no", "   "))},
		{"new seal is a number", entry(setHash("new_seal_no", int64(2001)))},
		{"new seal has a control character", entry(setHash("new_seal_no", "S-20\n01"))},
		{"new seal is the registered seal", entry(setHash("new_seal_no", sealReg))},
		{"entry key unknown", entry(setHash("tool", tool1))},
		{"impression missing", entry(del("seal_impression"))},
		{"impression is text", entry(setHash("seal_impression", photoABC))},
		{"impression alg wrong", entry(setHash("seal_impression", map[string]any{"alg": "SHA-512", "sha256": photoABC}))},
		{"impression alg in lower case", entry(setHash("seal_impression", map[string]any{"alg": "sha-256", "sha256": photoABC}))},
		{"impression alg missing", entry(setHash("seal_impression", map[string]any{"sha256": photoABC}))},
		{"impression sha256 missing", entry(setHash("seal_impression", map[string]any{"alg": "SHA-256"}))},
		{"impression sha256 too short", entry(setHash("seal_impression", hashOf("abcd")))},
		{"impression key unknown", entry(setHash("seal_impression", map[string]any{"alg": "SHA-256", "sha256": photoABC, "name": "x"}))},
		{"condition missing", entry(del("condition_resealed"))},
		{"condition is text", entry(setHash("condition_resealed", "good"))},
		{"condition without photographs", condWith(func(c map[string]any) { delete(c, "photographs") })},
		{"condition with an empty photograph list", condWith(func(c map[string]any) { c["photographs"] = []any{} })},
		{"condition photograph with the wrong alg", condWith(func(c map[string]any) {
			c["photographs"] = []any{map[string]any{"alg": "SHA-1", "sha256": photoABC}}
		})},
		{"condition photograph twice", condWith(func(c map[string]any) {
			c["photographs"] = []any{hashOf(photoABC), hashOf(photoABC)}
		})},
		{"condition power not allowed", condWith(func(c map[string]any) { c["power"] = "maybe" })},
		{"condition isolation missing", condWith(func(c map[string]any) { delete(c, "isolation") })},
		{"condition battery above 100", condWith(func(c map[string]any) { c["battery"] = int64(101) })},
		{"condition key unknown", condWith(func(c map[string]any) { c["notes"] = "x" })},
		{"photographs of the condition in the entry", entry(setHash("photographs", []any{hashOf(photoABC)}))},
	}
	for _, b := range bad {
		ok := t.Run("bad data: "+b.name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, an, recvA, "items.resealed", b.data), workflow.ErrInvalid)
		})
		if !ok {
			return // a re-seal that was wrongly accepted has changed the case, so the rest would fail for another reason
		}
	}
	e.t = t

	// Files that are not stored: the impression, the one photograph, the second photograph of two.
	e.refusedRows(dsc(t, an, recvA, "items.resealed", resealData(resealEntry("M-1", newSeal1, photoAbsent, photoABC))), workflow.ErrInvalid)
	e.refusedRows(dsc(t, an, recvA, "items.resealed", resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoAbsent))), workflow.ErrInvalid)
	e.refusedRows(dsc(t, an, recvA, "items.resealed", condWith(func(c map[string]any) {
		c["photographs"] = []any{hashOf(photoABC), hashOf(photoAbsent)}
	})), workflow.ErrInvalid)
	// An uploaded file has no seal.
	e.refusedRows(dsc(t, an2, recvA, "items.resealed", goodReseal2()), workflow.ErrInvalid)

	// Only the analyst of every item named, from the ledger. The shape is checked before the analyst, the analyst before the files.
	e.refusedRows(dsc(t, an2, recvA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned)
	e.refusedRows(dsc(t, an, recvA, "items.resealed",
		resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoABC), resealEntry("M-2", newSeal2, photoABC, photoABCDBC))), workflow.ErrNotAssigned)
	e.refusedRows(dsc(t, an2, recvA, "items.resealed", resealData(resealEntry("M-1", newSeal1, photoAbsent, photoABC))), workflow.ErrNotAssigned)
	e.refusedRows(dsc(t, an2, recvA, "items.resealed", badShape), workflow.ErrInvalid)

	// Only an analyst (SDS 10.3 row 11); the role is checked before the data.
	for _, a := range []actor{tl, lm, io, sa, au} {
		e.refusedRows(dsc(t, a, recvA, "items.resealed", goodReseal1()), workflow.ErrRole)
		e.refusedRows(dsc(t, a, recvA, "items.resealed", badShape), workflow.ErrRole)
	}
	e.refusedRows(sess(t, an, recvA, "items.resealed", goodReseal1()), workflow.ErrWrongKind)

	// Only after the release, and only for a reported item; the state is checked before the data.
	e.refusedRows(dsc(t, an, recvC, "items.resealed", goodReseal1()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, an, recvC, "items.resealed", badShape), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, an, recvB, "items.resealed", goodReseal2()), workflow.ErrInvalid) // M-2, not examined, is a file (D-29)
	e.refusedRows(dsc(t, an, recvA, "items.resealed", resealData(resealEntry("M-9", newSeal1, photoABC, photoABC))), workflow.ErrUnknownItem)
}

// ---------- item.kept: the reason for keeping (SDS 10.3 row 11) ----------

// The release leaves an uploaded file "reported" (D-24), so the Lab Manager signs the reason for keeping it. The analyst re-seals the
// device. The case is resealed when every item is resealed or kept. A resealed item may still be kept; a kept item is done.
func TestApply_LabManagerKeepsAnItemWithAReasonAndTheCaseMovesWhenAllAreDone_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedFiles(recvA)
	e.releasedDevices(recvB, an, an2)

	// A: M-2 (the file) is kept, then M-1 re-sealed.
	m1, m1c := e.itemRow(recvA, "M-1"), e.resealCols(recvA, "M-1")
	k := keptData(neReason("M-2", keepWhy))
	kb := e.applied(dsc(t, lm, recvA, "item.kept", k), k)
	if env, _ := ledger.ParseEnvelope(kb.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != lm.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the lab manager", env)
	}
	e.wantItem(recvA, "M-2", "kept", "u-an2", kb.N)
	if c := e.resealCols(recvA, "M-2"); c.kept.String != keepWhy || !c.kept.Valid || c.newSeal.Valid || c.cond != nil {
		t.Fatalf("kept item columns = %+v, want only kept_reason", c)
	}
	if e.itemRow(recvA, "M-1") != m1 || !reflect.DeepEqual(e.resealCols(recvA, "M-1"), m1c) {
		t.Fatal("keeping M-2 changed the row of M-1")
	}
	e.wantCase(recvA, "released", kb.N)
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemReported, workflow.ItemKept)
	rb := e.mustApply(dsc(t, an, recvA, "items.resealed", goodReseal1()))
	e.wantCase(recvA, "resealed", rb.N)
	e.wantCaseState(recvA, workflow.CaseResealed, workflow.ItemResealed, workflow.ItemKept)

	// B: both devices re-sealed, then the Lab Manager keeps M-1 after all. The case stays resealed.
	e.mustApply(dsc(t, an, recvB, "items.resealed", goodReseal1()))
	e.mustApply(dsc(t, an2, recvB, "items.resealed", goodReseal2()))
	k1 := keptData(neReason("M-1", keepWhy))
	b := e.applied(dsc(t, lm, recvB, "item.kept", k1), k1)
	e.wantItem(recvB, "M-1", "kept", "u-an", b.N)
	if c := e.resealCols(recvB, "M-1"); c.kept.String != keepWhy {
		t.Fatalf("kept_reason = %v", c.kept)
	}
	e.wantCase(recvB, "resealed", b.N)
	e.wantCaseState(recvB, workflow.CaseResealed, workflow.ItemKept, workflow.ItemResealed)

	// A kept item is done: it is neither re-sealed nor kept again.
	e.refusedRows(dsc(t, lm, recvB, "item.kept", k1), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, lm, recvA, "item.kept", k), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, an, recvB, "items.resealed", goodReseal1()), workflow.ErrOutOfOrder)
}

// Case A is released with M-2 an uploaded file, B is released with M-2 not examined, C is in final review.
func TestApply_KeepingIsRefusedWithoutAReasonOrByTheWrongRoleOrInTheWrongState_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedFiles(recvA)
	e.releasedNotExamined(recvB)
	e.finalReview(recvC)

	with := func(f func(m map[string]any)) map[string]any {
		m := keptData(neReason("M-2", keepWhy))
		f(m)
		return m
	}
	bad := []struct {
		name string
		data map[string]any
	}{
		{"reasons missing", with(func(m map[string]any) { delete(m, "reasons") })},
		{"no reason", keptData(map[string]any{"mark": "M-2"})},
		{"reason empty", keptData(neReason("M-2", ""))},
		{"reason blank", keptData(neReason("M-2", "  "))},
		{"reason is a number", keptData(map[string]any{"mark": "M-2", "reason": int64(7)})},
		{"reason of another item", with(func(m map[string]any) { m["reasons"] = []any{neReason("M-1", keepWhy)} })},
		{"reason twice", with(func(m map[string]any) { m["reasons"] = []any{neReason("M-2", keepWhy), neReason("M-2", keepWhy)} })},
		{"key unknown", with(func(m map[string]any) { m["note"] = "x" })},
	}
	for _, b := range bad {
		ok := t.Run("bad data: "+b.name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, lm, recvA, "item.kept", b.data), workflow.ErrInvalid)
		})
		if !ok {
			return // a keep that was wrongly accepted has changed the case, so the rest would fail for another reason
		}
	}
	e.t = t
	for _, d := range []map[string]any{{}, keptData(), {"reasons": []any{}}} { // no item: the state machine refuses it first
		e.refusedRows(dsc(t, lm, recvA, "item.kept", d), workflow.ErrUnknownItem)
	}
	badShape := map[string]any{"items": []any{"M-2"}}

	// Only the Lab Manager; the role is checked before the data.
	for _, a := range []actor{an, an2, tl, io, sa, au} {
		e.refusedRows(dsc(t, a, recvA, "item.kept", keptData(neReason("M-2", keepWhy))), workflow.ErrRole)
		e.refusedRows(dsc(t, a, recvA, "item.kept", badShape), workflow.ErrRole)
	}
	e.refusedRows(sess(t, lm, recvA, "item.kept", keptData(neReason("M-2", keepWhy))), workflow.ErrWrongKind)
	// Only a released case and a reported or resealed item; the state is checked before the data.
	e.refusedRows(dsc(t, lm, recvC, "item.kept", keptData(neReason("M-2", keepWhy))), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, lm, recvC, "item.kept", badShape), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-9", keepWhy))), workflow.ErrUnknownItem)
	e.mustApply(dsc(t, lm, recvB, "item.kept", keptData(neReason("M-2", keepWhy)))) // D-29: an item not examined may be kept
}

// ---------- Rebuild ----------

// A: devices, both re-sealed. B: a file kept, a device re-sealed. C: M-2 not examined, M-1 re-sealed, M-2 kept. P: one of two re-sealed
// (still released). Q: both re-sealed, then one kept. R: released, nothing done.
func (e env) resealPaths() {
	e.t.Helper()
	e.releasedDevices(recvA, an, an2)
	e.mustApply(dsc(e.t, an, recvA, "items.resealed", goodReseal1()))
	e.mustApply(dsc(e.t, an2, recvA, "items.resealed", goodReseal2()))
	e.releasedFiles(recvB)
	e.mustApply(dsc(e.t, lm, recvB, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.mustApply(dsc(e.t, an, recvB, "items.resealed", goodReseal1()))
	e.releasedNotExamined(recvC)
	e.mustApply(dsc(e.t, an, recvC, "items.resealed", goodReseal1()))
	e.mustApply(dsc(e.t, lm, recvC, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.releasedDevices(caseP, an, an2)
	e.mustApply(dsc(e.t, an2, caseP, "items.resealed", goodReseal2()))
	e.releasedDevices(caseQ, an, an)
	e.mustApply(dsc(e.t, an, caseQ, "items.resealed",
		resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoABC), resealEntry("M-2", newSeal2, photoABC, photoABCDBC))))
	e.mustApply(dsc(e.t, lm, caseQ, "item.kept", keptData(neReason("M-1", keepWhy))))
	e.releasedDevices("60/2026", an, an2)
}

func TestRebuild_GivesTheSameRowsAsTheLiveResealsAndKeeps_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.resealPaths()
	live := e.dump()
	// Without these the comparison would prove nothing.
	for ref, want := range map[string]string{recvA: "resealed", recvB: "resealed", recvC: "resealed", caseP: "released", caseQ: "resealed", "60/2026": "released"} {
		if r := e.caseRow(ref); r.status != want {
			t.Fatalf("live case row %s = %+v, want %s", ref, r, want)
		}
	}
	if r := e.itemRow(recvA, "M-2"); r.status != "resealed" {
		t.Fatalf("live item row = %+v", r)
	}
	if c := e.resealCols(recvB, "M-2"); c.kept.String != keepWhy {
		t.Fatalf("live item columns = %+v", c)
	}
	if c := e.resealCols(caseQ, "M-2"); c.newSeal.String != newSeal2 || c.cond == nil {
		t.Fatalf("live item columns = %+v", c)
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
func TestRebuild_RefusesAResealOrKeepThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(e env) // ends with the bad block seeded
		want  error
	}{
		{"a re-seal by an analyst who is not the item's analyst", func(e env) {
			e.releasedDevices(recvA, an, an2)
			e.seedAssigned(dsc(e.t, an2, recvA, "items.resealed", goodReseal1()))
		}, workflow.ErrNotAssigned},
		{"a re-seal with the registered seal number", func(e env) {
			e.releasedDevices(recvA, an, an2)
			e.seedAssigned(dsc(e.t, an, recvA, "items.resealed", resealData(resealEntry("M-1", sealReg, photoABCDBC, photoABC))))
		}, workflow.ErrInvalid},
		{"a re-seal with an impression that is not stored", func(e env) {
			e.releasedDevices(recvA, an, an2)
			e.seedAssigned(dsc(e.t, an, recvA, "items.resealed", resealData(resealEntry("M-1", newSeal1, photoAbsent, photoABC))))
		}, workflow.ErrInvalid},
		{"a re-seal with a condition photograph that is not stored", func(e env) {
			e.releasedDevices(recvA, an, an2)
			e.seedAssigned(dsc(e.t, an, recvA, "items.resealed", resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoAbsent))))
		}, workflow.ErrInvalid},
		{"a re-seal without a condition photograph", func(e env) {
			e.releasedDevices(recvA, an, an2)
			e.seedAssigned(dsc(e.t, an, recvA, "items.resealed", condWith(func(c map[string]any) { c["photographs"] = []any{} })))
		}, workflow.ErrInvalid},
		{"a re-seal of an uploaded file", func(e env) {
			e.releasedFiles(recvA)
			e.seedAssigned(dsc(e.t, an2, recvA, "items.resealed", goodReseal2()))
		}, workflow.ErrInvalid},
		{"a re-seal before the release", func(e env) {
			e.finalReview(recvA)
			e.seedAssigned(dsc(e.t, an, recvA, "items.resealed", goodReseal1()))
		}, workflow.ErrOutOfOrder},
		{"a re-seal by a Team Lead", func(e env) {
			e.releasedDevices(recvA, an, an2)
			e.seedAssigned(dsc(e.t, tl, recvA, "items.resealed", goodReseal1()))
		}, workflow.ErrRole},
		{"a re-seal signed as a session action", func(e env) {
			e.releasedDevices(recvA, an, an2)
			e.seedAssigned(sess(e.t, an, recvA, "items.resealed", goodReseal1()))
		}, workflow.ErrWrongKind},
		{"a keep without a reason", func(e env) {
			e.releasedFiles(recvA)
			e.seedAssigned(dsc(e.t, lm, recvA, "item.kept", keptData(neReason("M-2", " "))))
		}, workflow.ErrInvalid},
		{"a keep by an analyst", func(e env) {
			e.releasedFiles(recvA)
			e.seedAssigned(dsc(e.t, an2, recvA, "item.kept", keptData(neReason("M-2", keepWhy))))
		}, workflow.ErrRole},
		{"a keep before the release", func(e env) {
			e.finalReview(recvA)
			e.seedAssigned(dsc(e.t, lm, recvA, "item.kept", keptData(neReason("M-2", keepWhy))))
		}, workflow.ErrOutOfOrder},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			e.refusedRebuildIs(c.want, c.name)
		})
	}
}

// The role of the actor at the block counts: an analyst who was promoted later signed as an analyst then (as for reports).
func TestRebuild_AcceptsAResealByAnAnalystWhoChangedRoleLater_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.mustApply(dsc(t, an, recvA, "items.resealed", goodReseal1()))
	e.mustApply(dsc(t, an2, recvA, "items.resealed", goodReseal2()))
	live := e.dump()
	e.promote(an, auth.TeamLead, "Analyst")
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild refused a re-seal made while the officer was an analyst: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}
