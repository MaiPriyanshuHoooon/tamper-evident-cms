package workflow_test

// RULES UNDER TEST (F1.7; FR-LED-05, FR-WF-09, FR-WF-10, FR-LED-04; SDS 3.4, 3.5, 10.3).
//
// A correction never changes a block. It is a new block "record.corrected", saved by workflow.Apply, that names
// the earlier block and gives the reason. The working rows then show the corrected value.
//
// Data (strict, exact keys, as for every other action):
//
//	{"block": n, "reason": text, "changes": [{"field": name, "mark"?: item mark, "value": new value}, ...],
//	 "lab_manager"?: user id}
//
// "block" is the ledger block number (ledger.Block.N, the number the rows hold in last_block), a JSON integer.
// "mark" is given for an item field and left out for a case field. "value" is text, or true/false for
// pending_before_2024_07_01. "lab_manager" is given exactly when an identity field is changed.
//
// From the documents: after acceptance until release; free text by the officer who signed the earlier block;
// identity fields by that officer AND a Lab Manager; nothing after release; never users, roles, certificates,
// fingerprints, seal numbers after acceptance, decisions or assignments; every correction is DSC-signed.
//
// CHOICES where the documents are silent (the strictest rule that still lets a typing mistake be corrected).
// The orchestrator is asked to confirm each:
//
//	 1. "block" is the ledger block number, not the case block number.
//	 2. Only two kinds of block can be corrected: the registration that counts (the latest case.registered or
//	    case.resubmitted) and case.accepted. No other block: not a receipt, imaging, mismatch, report, review,
//	    assignment, reason of a decision, comment or correction.
//	 3. Free text of the registration: offence, exam_required, priority_reason, due_reason; of an item: colour,
//	    seized_place, damage (of condition_seized). Of the acceptance: notes (of the checks), and of an item
//	    damage (of condition_arrived).
//	 4. Identity (registration only): make, model, serial_no, imei, uin, uid, mac, cloud_id and
//	    pending_before_2024_07_01. Nothing else is correctable: in particular no date, no FIR/GD/order number,
//	    section, court, police station, unit, person's name, priority, seal number, mark, type, type_fields,
//	    lock_held, power, isolation, battery, photograph, document or fingerprint, tool or version.
//	 5. A value is only replaced. A field that the named block left out cannot be added, and none can be removed.
//	 6. A new value passes the same check as the original (text rules, IMEI check digit, MAC form).
//	 7. A change that gives the value that already counts is refused, also next to real changes.
//	 8. A correction is corrected by a new correction that names the ORIGINAL block again; the latest counts.
//	    Naming a record.corrected block is refused.
//	 9. "The officer who signed" must still be active in that role and still have the case. After a change of IO
//	    neither the old IO nor the new one can correct the registration.
//	10. The actor is that officer and signs first; the Lab Manager named in "lab_manager" signs second. He is an
//	    active Lab Manager, not necessarily the one who accepted.
//	11. Refused before acceptance (submitted, rejected: resubmission is the way) with ErrOutOfOrder. The rules
//	    table and Next stay as they are (next_test pins them), so this is a check of the action.
//
// Sentinels: ErrInvalid (data, block, field, value), ErrOutOfOrder (state), ErrHeld, ErrRole, ErrWrongKind
// (kind or number of signatures). The sentinel for "not the officer who signed" is not fixed.

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	corrA = "70/2026"
	corrB = "71/2026"

	imeiOld = "490154203237518" // as in regReal
	imeiNew = "356938035643809" // a second number with a correct check digit
	why     = "Typing mistake at entry"
)

var (
	lm2 = actor{"u-lm2", auth.LabManager, 90}
	io9 = actor{"u-io9", auth.IO, 91}
)

// corrReg is regReal with every correctable field of an item filled: M-1 has colour and damage, M-2 the other
// identity numbers.
func corrReg() map[string]any {
	return version(func(d map[string]any) {
		m1, m2 := itemOf(d, 0), itemOf(d, 1)
		m1["colour"] = "blu"
		m1["condition_seized"].(map[string]any)["damage"] = "scrtch on back"
		m2["uin"], m2["uid"], m2["cloud_id"], m2["mac"] = "UIN-1", "UID-1", "cloud-1", "aa:bb:cc:dd:ee:01"
	})
}

func corrAccept() map[string]any {
	d := acceptData("M-1", "M-2")
	checksOf(d)["notes"] = "Seals inatct"
	condOf(d)["damage"] = "crak on screen"
	return d
}

// correctable registers corrReg as case ref and accepts it. It returns the two blocks that can be corrected.
func (e env) correctable(ref string) (reg, acc int64) {
	e.t.Helper()
	r, err := cases.Register(e.ctx, e.app, dsc(e.t, io, ref, "case.registered", corrReg()), now, pki().pool, e.lists)
	if err != nil {
		e.t.Fatalf("register %s: %v", ref, err)
	}
	a := e.mustApply(dsc(e.t, lm, ref, "case.accepted", corrAccept()))
	return r.N, a.N
}

func chg(field string, value any) map[string]any {
	return map[string]any{"field": field, "value": value}
}

func chgItem(mark, field string, value any) map[string]any {
	return map[string]any{"field": field, "mark": mark, "value": value}
}

func corr(block int64, changes ...map[string]any) map[string]any {
	list := []any{}
	for _, c := range changes {
		list = append(list, c)
	}
	return map[string]any{"block": block, "reason": why, "changes": list}
}

// approvedBy names the Lab Manager whose second signature an identity field needs.
func approvedBy(d map[string]any, m actor) map[string]any {
	d["lab_manager"] = m.ID
	return d
}

// fix is a correction signed by one officer.
func fix(t testing.TB, by actor, ref string, data map[string]any) ledger.Signed {
	t.Helper()
	return dsc(t, by, ref, "record.corrected", data)
}

// fixTwo is a correction signed by the officer and then the Lab Manager, over the same content.
func fixTwo(t testing.TB, ref string, data map[string]any, signers ...actor) ledger.Signed {
	t.Helper()
	return jointly(t, ref, "record.corrected", data, signers...)
}

func (e env) secondLabManager() {
	e.t.Helper()
	p := e.userBlock("user.proposed", sa, userRec(lm2, "Second Lab Manager"))
	e.userBlock("user.confirmed", au, map[string]any{"proposal": p})
}

// table is the working rows keyed "case <ref>" and "item <ref> <mark>".
func (e env) table() map[string]map[string]any {
	e.t.Helper()
	out := map[string]map[string]any{}
	for _, rows := range e.dump() {
		for _, s := range rows {
			var m map[string]any
			if err := json.Unmarshal([]byte(s), &m); err != nil {
				e.t.Fatal(err)
			}
			key := "case " + m["case_ref"].(string)
			if mark, ok := m["mark"].(string); ok {
				key = "item " + m["case_ref"].(string) + " " + mark
			}
			out[key] = m
		}
	}
	return out
}

// wantOnly checks that the working rows are before with exactly the given columns changed. A column written
// "condition_seized.damage" is one key inside a condition.
func (e env) wantOnly(before map[string]map[string]any, changes map[string]map[string]any) {
	e.t.Helper()
	for key, cols := range changes {
		row, ok := before[key]
		if !ok {
			e.t.Fatalf("no row %q", key)
		}
		for col, v := range cols {
			if outer, inner, nested := strings.Cut(col, "."); nested {
				row[outer].(map[string]any)[inner] = v
			} else {
				row[col] = v
			}
		}
	}
	got := e.table()
	for key, row := range before {
		if !reflect.DeepEqual(got[key], row) {
			e.t.Errorf("row %q\n got %v\nwant %v", key, got[key], row)
		}
	}
	if len(got) != len(before) {
		e.t.Errorf("%d rows, want %d", len(got), len(before))
	}
}

// corrected applies s: exactly one new block holding the signed data, and every earlier block as it was.
func (e env) corrected(ref string, s ledger.Signed, data map[string]any) ledger.Block {
	e.t.Helper()
	old, state := e.caseBlocks(ref), e.stateOf(ref)
	b := e.applied(s, data)
	got := e.caseBlocks(ref)
	if len(got) != len(old)+1 || !reflect.DeepEqual(got[:len(old)], old) {
		e.t.Fatal("the earlier blocks of the case must stay as they were")
	}
	if after := e.stateOf(ref); !reflect.DeepEqual(after, state) {
		e.t.Fatalf("a correction changed the state: %+v -> %+v", state, after)
	}
	return b
}

func (e env) free(ref string, by actor, data map[string]any) ledger.Block {
	e.t.Helper()
	return e.corrected(ref, fix(e.t, by, ref, data), data)
}

func (e env) identity(ref string, data map[string]any, signers ...actor) ledger.Block {
	e.t.Helper()
	return e.corrected(ref, fixTwo(e.t, ref, data, signers...), data)
}

func num(n int64) float64 { return float64(n) }

// ---------- the happy paths ----------

func TestApply_IOCorrectsFreeTextOfTheRegistrationAndTheRowsShowTheNewValue_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	before := e.table()

	data := corr(reg,
		chg("offence", "Cheating and forgery"), chg("exam_required", "Extract chats only"),
		chg("priority_reason", "Suspect is on bail"), chg("due_reason", "Next court hearing"),
		chgItem("M-1", "colour", "blue"), chgItem("M-1", "damage", "scratch on back"),
		chgItem("M-2", "seized_place", "Office"))
	b := e.free(corrA, io, data)

	env, _ := ledger.ParseEnvelope(b.Envelope)
	if len(env.Signatures) != 1 || env.Signatures[0].By != io.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the IO", env)
	}
	e.wantOnly(before, map[string]map[string]any{
		"case " + corrA: {"offence": "Cheating and forgery", "exam_required": "Extract chats only",
			"priority_reason": "Suspect is on bail", "due_reason": "Next court hearing", "last_block": num(b.N)},
		"item " + corrA + " M-1": {"colour": "blue", "condition_seized.damage": "scratch on back", "last_block": num(b.N)},
		"item " + corrA + " M-2": {"seized_place": "Office", "last_block": num(b.N)},
	})
	e.rebuildsAsLive()
}

func TestApply_IdentityFieldsAreCorrectedWithTheLabManagersSecondSignature_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	before := e.table()

	data := approvedBy(corr(reg,
		chg("pending_before_2024_07_01", true),
		chgItem("M-1", "make", "Acme Ltd"), chgItem("M-1", "model", "X2"), chgItem("M-1", "serial_no", "SN-2"),
		chgItem("M-1", "imei", imeiNew),
		chgItem("M-2", "uin", "UIN-2"), chgItem("M-2", "uid", "UID-2"), chgItem("M-2", "cloud_id", "cloud-2"),
		chgItem("M-2", "mac", "AA:BB:CC:DD:EE:02")), lm)
	b := e.identity(corrA, data, io, lm)

	env, _ := ledger.ParseEnvelope(b.Envelope)
	if len(env.Signatures) != 2 || env.Signatures[0].By != io.ID || env.Signatures[1].By != lm.ID {
		t.Fatalf("envelope = %+v, want the IO's signature and then the Lab Manager's", env)
	}
	e.wantOnly(before, map[string]map[string]any{
		"case " + corrA:          {"pending_before_2024_07_01": true, "last_block": num(b.N)},
		"item " + corrA + " M-1": {"make": "Acme Ltd", "model": "X2", "serial_no": "SN-2", "imei": imeiNew, "last_block": num(b.N)},
		// a MAC address is stored in lower case, as at registration
		"item " + corrA + " M-2": {"uin": "UIN-2", "uid": "UID-2", "cloud_id": "cloud-2", "mac": "aa:bb:cc:dd:ee:02", "last_block": num(b.N)},
	})
	e.rebuildsAsLive()
}

// One block with a free-text field and an identity field needs both signatures.
func TestApply_AMixedCorrectionNeedsBothSignatures_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	mixed := func() map[string]any {
		return corr(reg, chg("offence", "Forgery"), chgItem("M-1", "model", "X2"))
	}
	e.refusedRows(fix(t, io, corrA, mixed()), workflow.ErrInvalid)                   // no Lab Manager named
	e.refusedRows(fix(t, io, corrA, approvedBy(mixed(), lm)), workflow.ErrWrongKind) // named, did not sign
	e.identity(corrA, approvedBy(mixed(), lm), io, lm)
}

func TestApply_AnyActiveLabManagerMayGiveTheSecondSignature_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.secondLabManager()
	reg, _ := e.correctable(corrA)
	e.identity(corrA, approvedBy(corr(reg, chgItem("M-1", "model", "X2")), lm2), io, lm2)
}

func TestApply_LabManagerCorrectsTheConditionNotesOfTheAcceptance_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	_, acc := e.correctable(corrA)
	before := e.table()

	b := e.free(corrA, lm, corr(acc, chg("notes", "Seals intact"), chgItem("M-1", "damage", "crack on screen")))

	e.wantOnly(before, map[string]map[string]any{
		"case " + corrA:          {"last_block": num(b.N)},
		"item " + corrA + " M-1": {"condition_arrived.damage": "crack on screen", "last_block": num(b.N)},
	})
	e.rebuildsAsLive()
}

// The registration that counts is the resubmission; an earlier version cannot be corrected.
func TestApply_AResubmittedRegistrationIsCorrectedAndTheEarlierVersionIsNot_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	first := e.registerReal(corrA, "routine")
	e.reject(corrA)
	d := version(func(d map[string]any) { itemOf(d, 1)["mark"] = "M-3" }) // M-2 is left out
	again := e.mustApply(resubmit(t, io, corrA, d))
	e.accept3(corrA)

	e.refusedRows(fix(t, io, corrA, corr(first.N, chg("offence", "Forgery"))), workflow.ErrInvalid)
	e.refusedRows(fix(t, io, corrA, approvedBy(corr(again.N, chgItem("M-2", "model", "X2")), lm)), workflow.ErrInvalid)
	e.free(corrA, io, corr(again.N, chg("offence", "Forgery")))
	e.rebuildsAsLive()
}

func (e env) accept3(ref string) {
	e.t.Helper()
	e.mustApply(dsc(e.t, lm, ref, "case.accepted", acceptData("M-1", "M-3")))
}

func TestApply_ACorrectionIsCorrectedByNamingTheOriginalBlockAgain_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	first := e.free(corrA, io, corr(reg, chg("offence", "Forgry")))

	// not by naming the correction
	e.refusedRows(fix(t, io, corrA, corr(first.N, chg("offence", "Forgery"))), workflow.ErrInvalid)
	// the value that counts now is the corrected one
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Forgry"))), workflow.ErrInvalid)

	before := e.table()
	second := e.free(corrA, io, corr(reg, chg("offence", "Forgery")))
	e.wantOnly(before, map[string]map[string]any{"case " + corrA: {"offence": "Forgery", "last_block": num(second.N)}})

	// back to the value of the original block is a change, and allowed
	e.free(corrA, io, corr(reg, chg("offence", "Cheating by personation")))
	e.rebuildsAsLive()
}

// A correction of one field leaves an earlier correction of another field in place.
func TestApply_ALaterCorrectionKeepsTheEarlierOnes_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, acc := e.correctable(corrA)
	e.free(corrA, io, corr(reg, chgItem("M-1", "damage", "scratch on back")))
	e.free(corrA, lm, corr(acc, chgItem("M-1", "damage", "crack on screen")))
	before := e.table()
	b := e.free(corrA, io, corr(reg, chgItem("M-1", "colour", "blue")))
	e.wantOnly(before, map[string]map[string]any{
		"case " + corrA:          {"last_block": num(b.N)},
		"item " + corrA + " M-1": {"colour": "blue", "last_block": num(b.N)},
	})
	row := e.table()["item "+corrA+" M-1"]
	if d := row["condition_seized"].(map[string]any)["damage"]; d != "scratch on back" {
		t.Errorf("condition_seized.damage = %v, want the first correction", d)
	}
	if d := row["condition_arrived"].(map[string]any)["damage"]; d != "crack on screen" {
		t.Errorf("condition_arrived.damage = %v, want the second correction", d)
	}
	e.rebuildsAsLive()
}

// ---------- who ----------

func TestApply_OnlyTheOfficerWhoSignedTheBlockMayCorrectIt_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.secondLabManager()
	e.addUser(io9, "Another IO")
	reg, acc := e.correctable(corrA)
	e.mustApply(dsc(t, tl, corrA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	offence := corr(reg, chg("offence", "Forgery"))
	notes := corr(acc, chg("notes", "Seals intact"))

	// A role that corrects nothing is refused for its role; one that does, for not having signed the block.
	for _, a := range []actor{lm, io9} {
		e.refusedBuilt(fix(t, a, corrA, offence), cases.ErrRefused)
	}
	for _, a := range []actor{io, lm2} {
		e.refusedBuilt(fix(t, a, corrA, notes), cases.ErrRefused)
	}
	for _, a := range []actor{tl, an} {
		e.refusedBuilt(fix(t, a, corrA, offence), workflow.ErrRole)
		e.refusedBuilt(fix(t, a, corrA, notes), workflow.ErrRole)
	}
	for _, a := range []actor{sa, au} {
		e.refusedRows(fix(t, a, corrA, offence), workflow.ErrRole)
		e.refusedRows(fix(t, a, corrA, notes), workflow.ErrRole)
	}
	// an identity field: the Lab Manager cannot take the officer's place, nor start it
	ident := approvedBy(corr(reg, chgItem("M-1", "model", "X2")), lm)
	e.refusedBuilt(fixTwo(t, corrA, ident, lm, lm), cases.ErrRefused)
	e.refusedBuilt(fixTwo(t, corrA, ident, lm, io), cases.ErrRefused)
	e.refusedBuilt(fixTwo(t, corrA, ident, tl, lm), workflow.ErrRole)

	// the controls
	e.free(corrA, io, offence)
	e.free(corrA, lm, notes)
}

func TestApply_TheSecondSignatureIsByTheNamedActiveLabManager_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.secondLabManager()
	reg, _ := e.correctable(corrA)
	model := func() map[string]any { return corr(reg, chgItem("M-1", "model", "X2")) }

	e.refusedRows(fix(t, io, corrA, model()), workflow.ErrInvalid)                               // nobody named
	e.refusedRows(fix(t, io, corrA, approvedBy(model(), lm)), workflow.ErrWrongKind)             // only the IO signs
	e.refusedRows(fixTwo(t, corrA, approvedBy(model(), lm), io, lm2), workflow.ErrInvalid)       // another signs
	e.refusedRows(fixTwo(t, corrA, approvedBy(model(), lm), io, io), workflow.ErrInvalid)        // the IO twice
	e.refusedRows(fixTwo(t, corrA, approvedBy(model(), tl), io, tl), workflow.ErrInvalid)        // not a Lab Manager
	e.refusedRows(fixTwo(t, corrA, approvedBy(model(), io), io, io), workflow.ErrInvalid)        // himself
	e.refusedRows(fixTwo(t, corrA, approvedBy(model(), lm), io, lm, lm2), workflow.ErrWrongKind) // three signatures

	s := fixTwo(t, corrA, approvedBy(model(), lm), io, lm)
	s.Signatures[1] = sign(t, tl.Cert, lm.ID, s.Content) // the Lab Manager's name, another key
	e.refusedBuilt(s, cases.ErrRefused)

	gone := userRec(lm2, "Second Lab Manager")
	gone["active"] = false
	p := e.userBlock("user.proposed", sa, gone)
	e.userBlock("user.confirmed", au, map[string]any{"proposal": p}) // a Lab Manager's record is confirmed by the Auditor
	e.refusedRows(fixTwo(t, corrA, approvedBy(model(), lm2), io, lm2), workflow.ErrInvalid)

	e.identity(corrA, approvedBy(model(), lm), io, lm)
}

func TestApply_ACorrectionIsSignedByTheRightNumberOfDSCsAndNeverASession_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	data := corr(reg, chg("offence", "Forgery"))

	e.refusedRows(sess(t, io, corrA, "record.corrected", data), workflow.ErrWrongKind)
	e.refusedRows(fixTwo(t, corrA, data, io, lm), workflow.ErrWrongKind) // free text has one signer
	// a Lab Manager is named only when an identity field needs him
	e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, chg("offence", "Forgery")), lm), io, lm), workflow.ErrInvalid)
	s := fix(t, io, corrA, data)
	s.Signatures = []ledger.Signature{sign(t, lm.Cert, io.ID, s.Content)}
	e.refusedBuilt(s, cases.ErrRefused)

	e.free(corrA, io, data)
}

func TestApply_AfterAChangeOfIONobodyCorrectsTheRegistration_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.addUser(io9, "Another IO")
	reg, acc := e.correctable(corrA)
	e.mustApply(ioChange(t, corrA, io9))
	offence := corr(reg, chg("offence", "Forgery"))
	e.refusedBuilt(fix(t, io, corrA, offence), workflow.ErrNotIO) // lost access
	e.refusedBuilt(fix(t, io9, corrA, offence), cases.ErrRefused) // did not sign it
	e.free(corrA, lm, corr(acc, chg("notes", "Seals intact")))
}

// The rights are read from the ledger, not from the working rows.
func TestApply_TheRightToCorrectAndTheCurrentValueAreReadFromTheLedger_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.addUser(io9, "Another IO")
	reg, _ := e.correctable(corrA)
	e.free(corrA, io, corr(reg, chg("offence", "Forgery")))
	for _, q := range []string{
		`UPDATE cases SET io = 'u-io9', offence = 'Theft'`,
		`UPDATE items SET model = 'Z9' WHERE mark = 'M-1'`,
	} {
		if _, err := e.super.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	e.refusedBuilt(fix(t, io9, corrA, corr(reg, chg("offence", "Fraud"))), cases.ErrRefused)
	// "Forgery" and "X1" are what the ledger holds: no change
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Forgery"))), workflow.ErrInvalid)
	e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, chgItem("M-1", "model", "X1")), lm), io, lm), workflow.ErrInvalid)
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Fraud"))), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE cases SET io = $1, offence = 'Forgery'`, io.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.super.Exec(`UPDATE items SET model = 'X1' WHERE mark = $1`, "M-1"); err != nil {
		t.Fatal(err)
	}
	e.free(corrA, io, corr(reg, chg("offence", "Fraud")))
}

// A correction changes no right: the IO and the analyst go on as before.
func TestApply_TheAnalystAndTheIOKeepTheirRightsAfterACorrection_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.addUser(io9, "Another IO")
	reg, _ := e.correctable(corrA)
	e.mustApply(dsc(t, tl, corrA, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)))
	e.identity(corrA, approvedBy(corr(reg, chgItem("M-1", "model", "X2")), lm), io, lm)

	e.refusedRows(dsc(t, an2, corrA, "items.received", recvData(false, devEntry("M-1"))), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, an, corrA, "items.received", recvData(false, devEntry("M-1"))))
	e.refusedRows(sess(t, io9, corrA, "comment.added", comment("note")), workflow.ErrNotIO)
	e.mustApply(sess(t, io, corrA, "comment.added", comment("note")))
	e.rebuildsAsLive()
}

func TestRevealSecret_ACorrectionDoesNotTouchTheLockSecret_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	reg := e.registerLocked(k, recvA)
	e.examine(recvA)
	e.identity(recvA, approvedBy(corr(reg, chgItem("M-1", "model", "X2")), lm), io, lm)
	got, _, err := e.reveal(k, revealBlock(t, an, recvA, "M-1"))
	if err != nil || string(got) != lockPIN {
		t.Fatalf("RevealSecret after a correction = %d bytes, %v", len(got), err)
	}
}

// ---------- which block ----------

func TestApply_ACorrectionMustNameACorrectableBlockOfItsOwnCase_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	otherReg, otherAcc := e.correctable(corrB)
	e.storeReportFiles()
	assigned := e.mustApply(dsc(t, tl, corrA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID))).N
	received := e.mustApply(dsc(t, an, corrA, "items.received", recvData(false, devEntry("M-1"), devEntry("M-2")))).N
	imaged := e.mustApply(dsc(t, an, corrA, "item.imaged", imagedData("M-1", photoABC, photoABC))).N
	report := e.mustApply(dsc(t, an, corrA, "report.signed", goodReport("M-1"))).N
	said := e.mustApply(sess(t, io, corrA, "comment.added", comment("note"))).N
	head := int64(e.countBlocks())

	offence := chg("offence", "Forgery")
	for name, n := range map[string]int64{
		"no such block": 100000, "the block about to be saved": head + 1, "zero": 0, "negative": -1,
		"a user block": 1, "another case": otherReg, "another case's acceptance": otherAcc,
		"an assignment": assigned, "a receipt": received, "an imaging": imaged, "a report": report, "a comment": said,
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			// The Lab Manager may correct, so the block named is what refuses; the others may not.
			e.refusedBuilt(fix(t, lm, corrA, corr(n, offence)), workflow.ErrInvalid)
			e.refusedBuilt(fix(t, tl, corrA, corr(n, offence)), workflow.ErrRole)
			e.refusedBuilt(fix(t, an, corrA, corr(n, offence)), workflow.ErrRole)
			e.refusedRows(fix(t, io, corrA, corr(n, offence)), workflow.ErrInvalid)
		})
	}
	// the officer of the block is refused too: no analyst signs a block that can be corrected (D-41)
	e.refusedRows(fix(t, an, corrA, corr(received, chg("notes", "x"))), workflow.ErrRole)
	e.refusedRows(fix(t, an, corrA, corr(report, chgItem("M-1", "tool", "Other"))), workflow.ErrRole)
	e.free(corrA, io, corr(reg, offence))
}

// ---------- the data ----------

func TestApply_ACorrectionIsRefusedForABadShape_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	good := func() map[string]any { return corr(reg, chg("offence", "Forgery")) }
	entry := func(d map[string]any) map[string]any { return d["changes"].([]any)[0].(map[string]any) }

	for name, spoil := range map[string]func(d map[string]any){
		"no reason":                  func(d map[string]any) { delete(d, "reason") },
		"empty reason":               func(d map[string]any) { d["reason"] = "" },
		"blank reason":               func(d map[string]any) { d["reason"] = "   " },
		"reason not text":            func(d map[string]any) { d["reason"] = int64(1) },
		"reason too long":            func(d map[string]any) { d["reason"] = strings.Repeat("a", 501) },
		"no block":                   func(d map[string]any) { delete(d, "block") },
		"block as text":              func(d map[string]any) { d["block"] = "1" },
		"no changes":                 func(d map[string]any) { delete(d, "changes") },
		"empty changes":              func(d map[string]any) { d["changes"] = []any{} },
		"changes not a list":         func(d map[string]any) { d["changes"] = "offence" },
		"unknown key":                func(d map[string]any) { d["note"] = "x" },
		"key in other letter case":   func(d map[string]any) { d["Reason"] = why },
		"unknown key in a change":    func(d map[string]any) { entry(d)["from"] = "x" },
		"change without field":       func(d map[string]any) { delete(entry(d), "field") },
		"change without value":       func(d map[string]any) { delete(entry(d), "value") },
		"same field twice":           func(d map[string]any) { d["changes"] = append(d["changes"].([]any), chg("offence", "Fraud")) },
		"mark on a case field":       func(d map[string]any) { entry(d)["mark"] = "M-1" },
		"item field without mark":    func(d map[string]any) { d["changes"] = []any{chg("colour", "blue")} },
		"unknown mark":               func(d map[string]any) { d["changes"] = []any{chgItem("M-9", "colour", "blue")} },
		"mark in other letter case":  func(d map[string]any) { d["changes"] = []any{chgItem("m-1", "colour", "blue")} },
		"lab manager on free text":   func(d map[string]any) { d["lab_manager"] = lm.ID },
		"field in other letter case": func(d map[string]any) { entry(d)["field"] = "Offence" },
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			d := good()
			spoil(d)
			e.refusedRows(fix(t, io, corrA, d), workflow.ErrInvalid)
		})
	}
	e.free(corrA, io, good())
}

func TestApply_ACorrectionThatChangesNothingIsRefused_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, acc := e.correctable(corrA)
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Cheating by personation"))), workflow.ErrInvalid)
	e.refusedRows(fix(t, io, corrA, corr(reg, chgItem("M-1", "colour", "blu"))), workflow.ErrInvalid)
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Forgery"), chgItem("M-1", "colour", "blu"))), workflow.ErrInvalid)
	e.refusedRows(fix(t, lm, corrA, corr(acc, chg("notes", "Seals inatct"))), workflow.ErrInvalid)
	for _, c := range []map[string]any{
		chg("pending_before_2024_07_01", false),
		chgItem("M-1", "imei", imeiOld),
		chgItem("M-2", "mac", "AA:BB:CC:DD:EE:01"), // the same address in other letter case
	} {
		e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, c), lm), io, lm), workflow.ErrInvalid)
	}
	e.free(corrA, io, corr(reg, chgItem("M-1", "colour", "blue")))
}

// Fingerprints, seal numbers, decisions, assignments, users and every field not listed.
func TestApply_FieldsThatAreNeverCorrectedAreRefused_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, acc := e.correctable(corrA)
	e.mustApply(dsc(t, tl, corrA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))

	// Each is tried with one and with two signatures, so no refusal is only a matter of signatures.
	refuse := func(by actor, block int64, c map[string]any) {
		t.Helper()
		e.refusedRows(fix(t, by, corrA, corr(block, c)), workflow.ErrInvalid)
		second := lm
		e.refusedBuilt(fixTwo(t, corrA, approvedBy(corr(block, c), second), by, second), workflow.ErrInvalid)
	}
	for _, c := range []map[string]any{
		chg("registered_on", "2026-12-09"), chg("unit", "Other Unit"), chg("police_station", "North PS"),
		chg("court", "Other Court"), chg("sections", "BNS 319"), chg("fir", "124/2026"), chg("due_date", "2026-12-31"),
		chg("priority_requested", "critical"), chg("priority_approved", "critical"), chg("priority", "critical"),
		chg("case_ref", "72/2026"), chg("io", io9.ID), chg("status", "closed"), chg("documents", photoABC),
		chg("sha256", photoABC), chg("role", "lab_manager"), chg("cert_sha256", photoABC),
		chgItem("M-1", "seal_no", "S-9"), chgItem("M-1", "mark", "M-9"), chgItem("M-1", "type", "computer"),
		chgItem("M-1", "seized_at", "2026-12-09T09:30:00+05:30"), chgItem("M-1", "seized_by", "SI A. Singh"),
		chgItem("M-1", "lock_held", true), chgItem("M-1", "type_fields", "x"), chgItem("M-1", "power", "on"),
		chgItem("M-1", "isolation", "none"), chgItem("M-1", "battery", int64(50)),
		chgItem("M-1", "photographs", photoABCDBC), chgItem("M-1", "analyst", an2.ID),
		chgItem("M-1", "new_seal_no", "S-9"), chgItem("M-1", "fingerprint", photoABC),
	} {
		refuse(io, reg, c)
	}
	for _, c := range []map[string]any{
		chg("priority", "critical"), chg("seals_intact", false), chg("handed_over_by", "Someone"),
		chg("received_by", "Someone"), chgItem("M-1", "photographs", photoABCDBC), chgItem("M-1", "power", "on"),
		chgItem("M-1", "model", "X2"), chg("offence", "Forgery"),
	} {
		refuse(lm, acc, c)
	}
	e.free(corrA, io, corr(reg, chg("offence", "Forgery")))
}

func TestApply_ACorrectedValuePassesTheRulesOfTheOriginal_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)

	for name, c := range map[string]map[string]any{
		"empty offence":      chg("offence", ""),
		"blank due reason":   chg("due_reason", "  "),
		"control character":  chg("exam_required", "line\nbreak"),
		"too long":           chg("priority_reason", strings.Repeat("a", 501)),
		"number for text":    chg("offence", int64(5)),
		"boolean for text":   chgItem("M-1", "colour", true),
		"empty damage":       chgItem("M-1", "damage", ""),
		"empty seized place": chgItem("M-1", "seized_place", ""),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(fix(t, io, corrA, corr(reg, c)), workflow.ErrInvalid)
		})
	}
	for name, c := range map[string]map[string]any{
		"imei with a wrong check digit": chgItem("M-1", "imei", "490154203237519"),
		"imei too short":                chgItem("M-1", "imei", "4901542032375"),
		"mac without colons":            chgItem("M-2", "mac", "aabbccddee02"),
		"empty make":                    chgItem("M-1", "make", ""),
		"empty model":                   chgItem("M-1", "model", ""),
		"flag as text":                  chg("pending_before_2024_07_01", "true"),
		// a value is only replaced: M-2 was registered without these
		"imei added":   chgItem("M-2", "imei", imeiNew),
		"colour added": chgItem("M-2", "colour", "black"),
		"damage added": chgItem("M-2", "damage", "dent"),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, c), lm), io, lm), workflow.ErrInvalid)
		})
	}
	// one bad change refuses the whole block
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Forgery"), chg("due_reason", ""))), workflow.ErrInvalid)
	e.free(corrA, io, corr(reg, chg("offence", "Forgery")))
}

func TestApply_NotesThatWereNeverWrittenCannotBeAdded_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.registerReal(corrA, "urgent")
	acc := e.accept(corrA, "urgent") // no notes, no damage
	e.refusedRows(fix(t, lm, corrA, corr(acc.N, chg("notes", "Seals intact"))), workflow.ErrInvalid)
	e.refusedRows(fix(t, lm, corrA, corr(acc.N, chgItem("M-1", "damage", "crack"))), workflow.ErrInvalid)
}

// ---------- when ----------

func TestApply_NoCorrectionBeforeAcceptance_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg := e.registerReal(corrA, "urgent").N
	data := corr(reg, chg("offence", "Forgery"))
	e.refusedRows(fix(t, io, corrA, data), workflow.ErrOutOfOrder) // submitted
	e.reject(corrA)
	e.refusedRows(fix(t, io, corrA, data), workflow.ErrOutOfOrder) // rejected: resubmit instead
}

func TestApply_CorrectionsAreAllowedFromAcceptanceUntilReleaseAndNotAfter_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, acc := e.correctable(corrA)
	e.storeReportFiles()
	stage := 0
	correct := func(want workflow.CaseState) {
		t.Helper()
		if got := e.stateOf(corrA).Case; got != want {
			t.Fatalf("fixture: case state %q, want %q", got, want)
		}
		stage++
		e.free(corrA, io, corr(reg, chg("offence", strings.Repeat("Forgery ", stage)+"case")))
	}
	correct(workflow.CaseAccepted)
	e.mustApply(dsc(t, tl, corrA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	correct(workflow.CaseAssigned)
	e.mustApply(dsc(t, an, corrA, "items.received", recvData(false, devEntry("M-1"), devEntry("M-2"))))
	correct(workflow.CaseInExamination)
	e.mustApply(dsc(t, an, corrA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(t, an, corrA, "item.imaged", imagedData("M-2", photoABC, photoABC)))
	e.mustApply(dsc(t, an, corrA, "report.signed", goodReport("M-1", "M-2")))
	correct(workflow.CaseTechReview)
	e.mustApply(dsc(t, tl, corrA, "review.approved", approveData()))
	correct(workflow.CaseFinalReview)
	e.mustApply(dsc(t, lm, corrA, "report.released", goodRelease()))

	refused := func(want workflow.CaseState) {
		t.Helper()
		if got := e.stateOf(corrA).Case; got != want {
			t.Fatalf("fixture: case state %q, want %q", got, want)
		}
		e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Fraud"))), workflow.ErrOutOfOrder)
		e.refusedRows(fix(t, lm, corrA, corr(acc, chg("notes", "Seals intact"))), workflow.ErrOutOfOrder)
		e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, chgItem("M-1", "model", "X2")), lm), io, lm), workflow.ErrOutOfOrder)
	}
	refused(workflow.CaseReleased)
	e.mustApply(dsc(t, lm, corrA, "item.kept", keptData(neReason("M-1", "Kept for court"), neReason("M-2", "Kept for court"))))
	refused(workflow.CaseClosed)
	e.rebuildsAsLive()
}

func TestApply_NoCorrectionWhileTheCaseIsOnHold_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	e.free(corrA, io, corr(reg, chg("offence", "Forgery")))
	e.place(corrA)
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", "Fraud"))), workflow.ErrHeld)
	e.release(corrA)
	e.free(corrA, io, corr(reg, chg("offence", "Fraud")))
}

// ---------- rebuild ----------

func TestRebuild_RefusesACorrectionThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	type forged struct {
		block func(t *testing.T, reg, acc int64) ledger.Signed
		want  error // nil: the sentinel is not fixed
	}
	offence := func(n int64) map[string]any { return corr(n, chg("offence", "Fraud")) }
	for name, c := range map[string]forged{
		"empty data": {func(t *testing.T, reg, acc int64) ledger.Signed {
			return fix(t, io, corrA, map[string]any{})
		}, workflow.ErrInvalid},
		"by another officer": {func(t *testing.T, reg, acc int64) ledger.Signed {
			return fix(t, tl, corrA, offence(reg))
		}, nil},
		"another key": {func(t *testing.T, reg, acc int64) ledger.Signed {
			s := fix(t, io, corrA, offence(reg))
			s.Signatures = []ledger.Signature{sign(t, lm.Cert, io.ID, s.Content)}
			return s
		}, nil},
		"a seal number": {func(t *testing.T, reg, acc int64) ledger.Signed {
			return fix(t, io, corrA, corr(reg, chgItem("M-1", "seal_no", "S-9")))
		}, workflow.ErrInvalid},
		"identity with one signature": {func(t *testing.T, reg, acc int64) ledger.Signed {
			return fix(t, io, corrA, approvedBy(corr(reg, chgItem("M-1", "model", "X2")), lm))
		}, workflow.ErrWrongKind},
		"identity approved by a team lead": {func(t *testing.T, reg, acc int64) ledger.Signed {
			return fixTwo(t, corrA, approvedBy(corr(reg, chgItem("M-1", "model", "X2")), tl), io, tl)
		}, workflow.ErrInvalid},
		"a block that is not correctable": {func(t *testing.T, reg, acc int64) ledger.Signed {
			return fix(t, io, corrA, offence(1))
		}, workflow.ErrInvalid},
		"no change": {func(t *testing.T, reg, acc int64) ledger.Signed {
			return fix(t, io, corrA, corr(reg, chg("offence", "Forgery")))
		}, workflow.ErrInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			reg, acc := e.correctable(corrA)
			e.free(corrA, io, corr(reg, chg("offence", "Forgery")))
			e.rebuildsAsLive() // the control: without the seeded block the ledger rebuilds
			e.seedAssigned(c.block(t, reg, acc))
			e.dropRows()
			err := e.rebuild()
			if err == nil || errors.Is(err, workflow.ErrNotBuilt) || (c.want != nil && !errors.Is(err, c.want)) {
				t.Fatalf("Rebuild: err = %v, want a refusal (%v)", err, c.want)
			}
			e.refusedRebuild(name)
		})
	}
}

// The rows built from the blocks alone show the corrected values. Everything else in them, and the block of the
// registration itself, stays as it was.
func TestProject_ShowsTheCorrectedValuesOfTheRegistration_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, acc := e.correctable(corrA)
	want, err := cases.Project(e.caseBlocks(corrA))
	if err != nil {
		t.Fatal(err)
	}
	e.free(corrA, io, corr(reg, chg("offence", "Forgery"), chgItem("M-1", "colour", "blue")))
	e.free(corrA, io, corr(reg, chg("offence", "Cheating")))
	e.identity(corrA, approvedBy(corr(reg, chgItem("M-1", "model", "X2")), lm), io, lm)
	e.free(corrA, lm, corr(acc, chg("notes", "Seals checked again")))

	want.Cases[0].Details.Offence = "Cheating" // the later correction counts
	for i := range want.Items {
		if want.Items[i].Item.Mark == "M-1" {
			want.Items[i].Item.Colour, want.Items[i].Item.Model = "blue", "X2"
		}
	}
	got, err := cases.Project(e.caseBlocks(corrA))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows\n got %+v\nwant %+v", got, want)
	}
}
