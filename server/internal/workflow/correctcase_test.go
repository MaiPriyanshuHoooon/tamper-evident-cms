package workflow_test

// D-76 (Q8; FR-LED-05, SDS 3.5): the legal details of the case form are corrected with the signature of the IO and
// the second signature of the Lab Manager: FIR, General Diary and court-order number and date, sections of law,
// forwarding court and police station. Never the case reference, the unit, the IO or the registration day. The
// corrected form passes the rules of the case form.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// legalReg registers a case with all three legal numbers and accepts it.
func (e env) legalReg(ref string) int64 {
	e.t.Helper()
	d := corrReg()
	form := d["case"].(map[string]any)
	form["gd"] = map[string]any{"no": "14", "date": "2026-12-02"}
	form["order"] = map[string]any{"no": "CJM/9", "date": "2026-12-03"}
	r, err := cases.Register(e.ctx, e.app, dsc(e.t, io, ref, "case.registered", d), now, pki().pool, e.lists)
	if err != nil {
		e.t.Fatalf("register %s: %v", ref, err)
	}
	e.mustApply(dsc(e.t, lm, ref, "case.accepted", corrAccept()))
	return r.N
}

func legalChanges() []map[string]any {
	return []map[string]any{
		chg("fir_no", "132/2026"), chg("fir_date", "2026-12-04"), chg("gd_no", "41"), chg("gd_date", "2026-12-05"),
		chg("order_no", "CJM/10"), chg("order_date", "2026-12-06"), chg("sections", []any{"BNS 318", "IT Act 66D"}),
		chg("court", "Sessions Court, Lucknow"), chg("police_station", "Hazratganj PS"),
	}
}

func TestApply_TheLegalDetailsAreCorrectedWithTheLabManagersSecondSignature_D76(t *testing.T) {
	e := newEnv(t)
	reg := e.legalReg(corrA)
	before := e.table()

	data := approvedBy(corr(reg, legalChanges()...), lm)
	b := e.identity(corrA, data, io, lm)

	e.wantOnly(before, map[string]map[string]any{"case " + corrA: {
		"fir_no": "132/2026", "fir_date": "2026-12-04", "gd_no": "41", "gd_date": "2026-12-05",
		"order_no": "CJM/10", "order_date": "2026-12-06", "sections": []any{"BNS 318", "IT Act 66D"},
		"court": "Sessions Court, Lucknow", "police_station": "Hazratganj PS", "last_block": num(b.N),
	}})
	// a later correction starts from the corrected value
	e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, chg("sections", []any{"BNS 318", "IT Act 66D"})), lm), io, lm), workflow.ErrInvalid)
	e.identity(corrA, approvedBy(corr(reg, chg("sections", []any{"BNS 319"})), lm), io, lm)
	e.rebuildsAsLive()
}

func TestApply_ALegalDetailNeedsBothSignatures_D76(t *testing.T) {
	e := newEnv(t)
	reg := e.legalReg(corrA)
	for _, c := range legalChanges() {
		e.refusedRows(fix(t, io, corrA, corr(reg, c)), workflow.ErrInvalid)                   // no Lab Manager named
		e.refusedRows(fix(t, io, corrA, approvedBy(corr(reg, c), lm)), workflow.ErrWrongKind) // named, did not sign
	}
}

func TestApply_ACorrectedCaseFormKeepsTheRulesOfTheForm_D76(t *testing.T) {
	e := newEnv(t)
	reg := e.legalReg(corrA)
	for name, c := range map[string]map[string]any{
		"the case reference":            chg("case_ref", "99/2026"),
		"the unit":                      chg("unit", "Another Unit"),
		"the IO":                        chg("io", "u-io9"),
		"the registration day":          chg("registered_on", "2026-12-09"),
		"a date after the registration": chg("fir_date", "2026-12-11"),
		"no date":                       chg("gd_date", "5 December"),
		"an empty number":               chg("order_no", ""),
		"no section":                    chg("sections", []any{}),
		"a section twice":               chg("sections", []any{"BNS 318", "BNS 318"}),
		"sections as one text":          chg("sections", "BNS 319"),
		"a list for another field":      chg("court", []any{"Sessions Court"}),
		"an empty court":                chg("court", " "),
		"the value that already counts": chg("police_station", "Central PS"),
		"sections that already count":   chg("sections", []any{"BNS 318"}),
		"a legal detail of an item":     chgItem("M-1", "court", "Sessions Court"),
		"the law of 2024 given as text": chg("pending_before_2024_07_01", "yes"),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, c), lm), io, lm), workflow.ErrInvalid)
		})
	}
}

// A number the registration does not hold is not added: a correction only replaces a value.
func TestApply_ALegalNumberThatWasNotRecordedIsNotAdded_D76(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA) // FIR only
	e.refusedRows(fixTwo(t, corrA, approvedBy(corr(reg, chg("gd_no", "41")), lm), io, lm), workflow.ErrInvalid)
}
