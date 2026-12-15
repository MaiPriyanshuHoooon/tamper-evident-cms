package workflow_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.6; FR-WF-17, FR-WF-12, FR-WF-09, FR-LED-04; SDS 10.1 and 10.3 row item.not_examined; D-16).
//
// SRS FR-WF-17: "After a fingerprint mismatch, let the Lab Manager sign an item as 'Not examined' with the reason; it
// counts as finished for FR-WF-12" (FR-WF-12 is the move to technical review). SDS 10.3, step 6: item.not_examined is
// DSC-signed by the Lab Manager "After item.mismatch. The reason; counts as finished for FR-WF-12".
//
// API: no new exported name. The action is tested through Apply and Rebuild. The rules table row of item.not_examined
// already holds the role (Lab Manager), the state (items in "mismatch" only, case before release) and the new item state
// ("not_examined"); what F4.6 adds is the data check and the working rows (the same hooks as item.mismatch, F4.5).
//
// DATA SHAPE (decision 1; strict, as D-14/D-17/D-19/D-20). "items" keeps the F4.1 meaning (list of marks, at least one,
// no repeats). The reason is one entry for each item, as item.mismatch has one entry for each mark and items.assigned one
// assignment for each mark: the SRS says "the reason" and one block may cover several items, and an item has its own
// reason. The SDS gives no block number or other reference to the mismatch block, and the state machine already requires
// the item to be in "mismatch" (ErrOutOfOrder otherwise), so the block holds no reference to it.
//
//	item.not_examined
//	  {"items": ["M-1", "M-2"],
//	   "reasons": [ exactly one entry for each mark in items, none for another mark, none twice:
//	     {"mark": "M-1", "reason": "..."} ]}       // reason: text, 1 to 500 characters, not blank, no control characters
//	                                               // (cases.Text, as the rejection reason of F4.2)
//	Missing, unknown and repeated keys, nulls, wrong types, blank reasons and an empty "reasons" list are ErrInvalid. A
//	"upload" key is unknown here, so it is ErrInvalid too. A mark in "reasons" that is not in "items" is ErrInvalid.
//
// CHECK ORDER (unchanged): state (ErrOutOfOrder / ErrUnknownItem, from Next), role (ErrRole), data (ErrInvalid), signature.
// So an item that is not in "mismatch" is ErrOutOfOrder for any data, and an Analyst on an item in "mismatch" is ErrRole.
// All items of the block must be in "mismatch"; if one is not, no item changes and no block is saved.
// No analyst check: the Lab Manager signs for an item whoever its analyst is (SDS 10.3 "Who": Lab Manager).
//
// WORKING ROWS. Through writeDecision (the hook of F4.3-F4.5): each item named gets status = "not_examined" and
// last_block = the block number; the case gets status = the state Next gave (technical review once every item is reported
// or not examined, FR-WF-12) and last_block = the block number. items.analyst is not changed. A refused action changes no row.
//
// workflow.Rebuild writes the same rows from the stored blocks and, for this action too, repeats what Apply checked: a DSC
// block, signed by a Lab Manager active at that block, valid data, a valid signature. Nothing is written if one check fails.
//
// report.signed (F4.7) is built: these tests send it with valid report data (goodReport, report_test.go) and the files it
// names stored (storeReportFiles).
//
// EXISTING TESTS CHANGED (F4.7, setup only): m1Reported and TestApply_NotExaminedIsOutOfOrderForAnItemThatIsNotInMismatch_FR_WF_17
// send goodReport("M-1") instead of itemsData("M-1") and store the report files first.

const (
	neWhy  = "Fingerprint of the file differs from the registered one; the file cannot be relied on."
	neWhy2 = "Seal number differs from the registered one; the device was not examined."
)

// neReason is one entry of "reasons".
func neReason(mark, reason string) map[string]any {
	return map[string]any{"mark": mark, "reason": reason}
}

// notExaminedData is the data of item.not_examined: the marks are those of the entries, in order.
func notExaminedData(entries ...map[string]any) map[string]any {
	rs := []any{}
	for _, en := range entries {
		rs = append(rs, en)
	}
	return map[string]any{"items": marksOf(entries), "reasons": rs}
}

// neWith is the data of one item (M-1), changed by f.
func neWith(f func(m map[string]any)) map[string]any {
	m := notExaminedData(neReason("M-1", neWhy))
	f(m)
	return m
}

// bothMismatched readies case ref (M-1 a device, M-2 an uploaded file, both to an) and records a mismatch for each
// item, as the analyst does: a seal mismatch for M-1 (from assigned), a fingerprint mismatch for M-2.
func (e env) bothMismatched(ref string) (b1, b2 ledger.Block) {
	e.t.Helper()
	e.ready(ref, an, an)
	b1 = e.mustApply(dsc(e.t, an, ref, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))))
	b2 = e.mustApply(dsc(e.t, an, ref, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	return b1, b2
}

// m1Reported takes M-1 through receipt, imaging and the report, so that only M-2 is unfinished.
func (e env) m1Reported(ref string) {
	e.t.Helper()
	e.storeReportFiles()
	e.mustApply(dsc(e.t, an, ref, "items.received", recvData(false, devEntry("M-1"))))
	e.mustApply(dsc(e.t, an, ref, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(e.t, an, ref, "report.signed", goodReport("M-1")))
}

// ---------- the happy path ----------

func TestApply_LabManagerSignsNotExaminedAfterAMismatchAndTheReasonIsInTheBlock_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	_, mis := e.bothMismatched(recvA)
	data := notExaminedData(neReason("M-2", neWhy))
	b := e.applied(dsc(t, lm, recvA, "item.not_examined", data), data)

	if env, _ := ledger.ParseEnvelope(b.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != lm.ID {
		t.Fatalf("signatures = %+v, want one, by the lab manager", env.Signatures)
	}
	e.wantItem(recvA, "M-2", "not_examined", an.ID, b.N) // the analyst column is not touched
	if r := e.itemRow(recvA, "M-1"); r.status != "mismatch" {
		t.Fatalf("M-1 = %+v, want mismatch (not named)", r)
	}
	// M-1 is still in mismatch, so the case is not finished: its row follows the state Next gave.
	if r := e.caseRow(recvA); r.status != "assigned" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want assigned at block %d", r, b.N)
	}
	if got := e.stateOf(recvA); got.Items["M-2"] != workflow.ItemNotExamined || got.Items["M-1"] != workflow.ItemMismatch {
		t.Fatalf("state = %+v", got)
	}
	if mis.N >= b.N {
		t.Fatalf("mismatch block %d is not before block %d", mis.N, b.N)
	}
}

func TestApply_NotExaminedKeepsTheReasonOfEachItemInOneBlock_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	e.bothMismatched(recvA)
	data := notExaminedData(neReason("M-1", neWhy2), neReason("M-2", neWhy))
	b := e.applied(dsc(t, lm, recvA, "item.not_examined", data), data)
	rs := signedData(t, b)["reasons"].([]any)
	if len(rs) != 2 || rs[0].(map[string]any)["reason"] != neWhy2 || rs[1].(map[string]any)["reason"] != neWhy {
		t.Fatalf("reasons in the block = %v", rs)
	}
	e.wantItem(recvA, "M-1", "not_examined", an.ID, b.N)
	e.wantItem(recvA, "M-2", "not_examined", an.ID, b.N)
}

// ---------- "done when": counts as finished for the technical review ----------

func TestApply_NotExaminedCountsAsFinishedSoTheCaseGoesToTechnicalReview_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.m1Reported(recvA)
	mis := e.mustApply(dsc(t, an, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))

	// A mismatch alone is not finished: the case is still in examination.
	if got := e.stateOf(recvA); got.Case != workflow.CaseInExamination || got.Items["M-2"] != workflow.ItemMismatch {
		t.Fatalf("state after the mismatch = %+v", got)
	}
	if r := e.caseRow(recvA); r.status != "in_examination" || r.lastBlock != mis.N {
		t.Fatalf("case row after the mismatch = %+v", r)
	}

	data := notExaminedData(neReason("M-2", neWhy))
	b := e.applied(dsc(t, lm, recvA, "item.not_examined", data), data)

	want := workflow.State{Case: workflow.CaseTechReview, Items: two(workflow.ItemReported, workflow.ItemNotExamined)}
	if got := e.stateOf(recvA); !reflect.DeepEqual(got, want) {
		t.Fatalf("state = %+v, want %+v", got, want)
	}
	e.wantItem(recvA, "M-2", "not_examined", an.ID, b.N)
	if r := e.caseRow(recvA); r.status != "tech_review" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want tech_review at block %d", r, b.N)
	}
}

func TestApply_EveryItemNotExaminedInOneBlockSendsTheCaseToTechnicalReview_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	e.bothMismatched(recvA)
	data := notExaminedData(neReason("M-1", neWhy2), neReason("M-2", neWhy))
	b := e.applied(dsc(t, lm, recvA, "item.not_examined", data), data)
	want := workflow.State{Case: workflow.CaseTechReview, Items: both(workflow.ItemNotExamined)}
	if got := e.stateOf(recvA); !reflect.DeepEqual(got, want) {
		t.Fatalf("state = %+v, want %+v", got, want)
	}
	if r := e.caseRow(recvA); r.status != "tech_review" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v", r)
	}
}

// ---------- who ----------

func TestApply_OnlyTheLabManagerMaySignNotExamined_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	e.bothMismatched(recvA)
	data := notExaminedData(neReason("M-2", neWhy))
	for name, a := range map[string]actor{"analyst of the item": an, "team lead": tl, "investigating officer": io,
		"super admin": sa, "auditor": au} {
		if a.Role == auth.LabManager {
			t.Fatal("test setup")
		}
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, a, recvA, "item.not_examined", data), workflow.ErrRole)
		})
	}
	e.mustApply(dsc(t, lm, recvA, "item.not_examined", data)) // the same data, by the lab manager
}

// ---------- only after a mismatch ----------

func TestApply_NotExaminedIsOutOfOrderForAnItemThatIsNotInMismatch_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)                                                                  // M-1 and M-2 assigned
	e.mustApply(dsc(t, an, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC)))) // M-2 in mismatch only
	notM2 := notExaminedData(neReason("M-2", neWhy))
	notM1 := notExaminedData(neReason("M-1", neWhy))
	notBoth := notExaminedData(neReason("M-1", neWhy), neReason("M-2", neWhy))

	run := func(name string, s ledger.Signed, want error) {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(s, want)
		})
	}
	run("assigned", dsc(t, lm, recvA, "item.not_examined", notM1), workflow.ErrOutOfOrder)
	// One item in mismatch is not enough: every item named must be in mismatch, and then nothing changes.
	run("one of two items is not in mismatch", dsc(t, lm, recvA, "item.not_examined", notBoth), workflow.ErrOutOfOrder)
	run("an item that is not in the case", dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-9", neWhy))),
		workflow.ErrUnknownItem)

	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	run("received", dsc(t, lm, recvA, "item.not_examined", notM1), workflow.ErrOutOfOrder)
	e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	run("verified", dsc(t, lm, recvA, "item.not_examined", notM1), workflow.ErrOutOfOrder)
	e.storeReportFiles()
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	run("reported", dsc(t, lm, recvA, "item.not_examined", notM1), workflow.ErrOutOfOrder)

	e.mustApply(dsc(t, lm, recvA, "item.not_examined", notM2))
	run("not examined already", dsc(t, lm, recvA, "item.not_examined", notM2), workflow.ErrOutOfOrder)
}

func TestApply_NotExaminedBeforeAnyMismatchOrOnACaseNotInExaminationIsOutOfOrder_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseP, "urgent") // submitted
	e.refusedRows(dsc(t, lm, caseP, "item.not_examined", notExaminedData(neReason("M-1", neWhy))), workflow.ErrOutOfOrder)
	e.accept(caseP, "urgent") // accepted, items registered
	e.refusedRows(dsc(t, lm, caseP, "item.not_examined", notExaminedData(neReason("M-1", neWhy))), workflow.ErrOutOfOrder)
}

// ---------- bad data: refused, no block, no row ----------

// Each case has its own database, so one refusal that is wrongly accepted cannot change what the next one meets.
// (The ledger itself refuses null and numbers in a block, so those forms cannot reach Apply.)
func TestApply_NotExaminedWithBadDataIsInvalidAndSavesNothing_FR_WF_17(t *testing.T) {
	e := newEnv(t)
	e.bothMismatched(recvA)
	cases := map[string]map[string]any{
		"no reasons key":              neWith(func(m map[string]any) { delete(m, "reasons") }),
		"reasons empty":               neWith(func(m map[string]any) { m["reasons"] = []any{} }),
		"reasons is an object":        neWith(func(m map[string]any) { m["reasons"] = neReason("M-1", neWhy) }),
		"reasons is text":             neWith(func(m map[string]any) { m["reasons"] = neWhy }),
		"a single reason key instead": {"items": []any{"M-1"}, "reason": neWhy},
		"reason beside reasons":       neWith(func(m map[string]any) { m["reason"] = neWhy }),
		"unknown top-level key":       neWith(func(m map[string]any) { m["mismatch_block"] = "19" }),
		"upload key":                  neWith(func(m map[string]any) { m["upload"] = true }),
		"entry without a reason":      neWith(func(m map[string]any) { m["reasons"] = []any{map[string]any{"mark": "M-1"}} }),
		"entry without a mark":        neWith(func(m map[string]any) { m["reasons"] = []any{map[string]any{"reason": neWhy}} }),
		"entry with an unknown key": neWith(func(m map[string]any) {
			m["reasons"] = []any{map[string]any{"mark": "M-1", "reason": neWhy, "by": "u-lm"}}
		}),
		"reason is a boolean":        neWith(func(m map[string]any) { m["reasons"] = []any{map[string]any{"mark": "M-1", "reason": true}} }),
		"reason is empty":            notExaminedData(neReason("M-1", "")),
		"reason is blank":            notExaminedData(neReason("M-1", "   \t ")),
		"reason has a control char":  notExaminedData(neReason("M-1", "bad\x07reason")),
		"reason is too long":         notExaminedData(neReason("M-1", strings.Repeat("a", 501))),
		"entry is not an object":     neWith(func(m map[string]any) { m["reasons"] = []any{neWhy} }),
		"mark in reasons not listed": neWith(func(m map[string]any) { m["reasons"] = []any{neReason("M-1", neWhy), neReason("M-2", neWhy)} }),
		"other mark in reasons":      neWith(func(m map[string]any) { m["reasons"] = []any{neReason("M-2", neWhy)} }),
		"mark twice in reasons": neWith(func(m map[string]any) {
			m["reasons"] = []any{neReason("M-1", neWhy), neReason("M-1", neWhy2)}
		}),
		"no entry for one of two items": {"items": []any{"M-1", "M-2"}, "reasons": []any{neReason("M-1", neWhy)}},
		"mark twice in items": {"items": []any{"M-1", "M-1"},
			"reasons": []any{neReason("M-1", neWhy)}},
	}
	for name, d := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.bothMismatched(recvA)
			e.refusedRows(dsc(t, lm, recvA, "item.not_examined", d), workflow.ErrInvalid)
		})
	}
	// No item named at all: refused by the state check (ErrUnknownItem), whatever the reasons.
	for name, s := range map[string]map[string]any{"no items key": {"reasons": []any{neReason("M-1", neWhy)}}, "empty object": {},
		"items is empty": {"items": []any{}, "reasons": []any{neReason("M-1", neWhy)}}} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.bothMismatched(recvA)
			e.refusedRows(dsc(t, lm, recvA, "item.not_examined", s), nil)
		})
	}
	// The good form is accepted (in a case that was not touched by the refusals).
	e.mustApply(dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-1", neWhy), neReason("M-2", neWhy2))))
}

func TestApply_NotExaminedAsASessionBlockOrWithAnotherKeyIsRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.bothMismatched(recvA)
	data := notExaminedData(neReason("M-2", neWhy))
	e.refusedRows(sess(t, lm, recvA, "item.not_examined", data), workflow.ErrWrongKind)
	s := dsc(t, lm, recvA, "item.not_examined", data)
	s.Signatures = []ledger.Signature{sign(t, an.Cert, lm.ID, s.Content)} // the lab manager's name, the analyst's key
	e.refusedRows(s, nil)
	s = dsc(t, lm, recvA, "item.not_examined", data)
	s.Signatures = nil
	e.refusedRows(s, workflow.ErrWrongKind)
}

// ---------- Rebuild ----------

// notExaminedPaths makes case A (M-1 reported, M-2 mismatch then not examined: ends in technical review) and case B
// (both items mismatch, only M-1 not examined: ends in examination assigned). The evidence file must be stored first.
func (e env) notExaminedPaths() {
	e.t.Helper()
	e.registerRecv(recvA)
	e.accept(recvA, "urgent")
	e.mustApply(dsc(e.t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.registerRecv(recvB)
	e.accept(recvB, "routine")
	e.mustApply(dsc(e.t, tl, recvB, "items.assigned", assignData("M-1", an2.ID, "M-2", an2.ID)))

	e.m1Reported(recvA)
	e.mustApply(dsc(e.t, an, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	e.mustApply(dsc(e.t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-2", neWhy))))

	e.mustApply(dsc(e.t, an2, recvB, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))))
	e.mustApply(dsc(e.t, an2, recvB, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	e.mustApply(dsc(e.t, lm, recvB, "item.not_examined", notExaminedData(neReason("M-1", neWhy2))))
}

func TestRebuild_GivesTheSameRowsAsTheLiveNotExaminedBlocks_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeEvidenceFile()
	e.notExaminedPaths()
	live := e.dump()
	// Without this the comparison would prove nothing.
	if r := e.itemRow(recvA, "M-2"); r.status != "not_examined" {
		t.Fatalf("live rows do not hold the step: %+v", r)
	}
	if r := e.caseRow(recvA); r.status != "tech_review" {
		t.Fatalf("live case row = %+v", r)
	}
	if r := e.itemRow(recvB, "M-1"); r.status != "not_examined" {
		t.Fatalf("live rows do not hold the step: %+v", r)
	}
	if r := e.itemRow(recvB, "M-2"); r.status != "mismatch" {
		t.Fatalf("live rows do not hold the step: %+v", r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

func TestRebuild_RefusesANotExaminedBlockThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	good := notExaminedData(neReason("M-2", neWhy))
	t.Run("bad data: no reason", func(t *testing.T) {
		e := newEnv(t)
		e.bothMismatched(recvA)
		e.seedAssigned(dsc(t, lm, recvA, "item.not_examined", neWith(func(m map[string]any) {
			m["items"] = []any{"M-2"}
			m["reasons"] = []any{map[string]any{"mark": "M-2"}}
		})))
		e.refusedRebuild("an item.not_examined without a reason")
	})
	t.Run("bad data: blank reason", func(t *testing.T) {
		e := newEnv(t)
		e.bothMismatched(recvA)
		e.seedAssigned(dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-2", "  "))))
		e.refusedRebuild("an item.not_examined with a blank reason")
	})
	t.Run("bad data: reason for another mark", func(t *testing.T) {
		e := newEnv(t)
		e.bothMismatched(recvA)
		d := notExaminedData(neReason("M-2", neWhy))
		d["reasons"] = []any{neReason("M-1", neWhy)}
		e.seedAssigned(dsc(t, lm, recvA, "item.not_examined", d))
		e.refusedRebuild("an item.not_examined whose reasons are for another item")
	})
	t.Run("wrong role", func(t *testing.T) {
		e := newEnv(t)
		e.bothMismatched(recvA)
		e.seedAssigned(dsc(t, an, recvA, "item.not_examined", good))
		e.refusedRebuild("an item.not_examined signed by the analyst")
	})
	t.Run("wrong signature", func(t *testing.T) {
		e := newEnv(t)
		e.bothMismatched(recvA)
		s := dsc(t, lm, recvA, "item.not_examined", good)
		s.Signatures = []ledger.Signature{sign(t, an2.Cert, lm.ID, s.Content)} // the lab manager's name, another key
		e.seedAssigned(s)
		e.refusedRebuild("an item.not_examined with a wrong signature")
	})
	t.Run("session block", func(t *testing.T) {
		e := newEnv(t)
		e.bothMismatched(recvA)
		e.seedAssigned(sess(t, lm, recvA, "item.not_examined", good))
		e.refusedRebuild("an item.not_examined saved as a session block")
	})
	t.Run("item not in mismatch", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.seedAssigned(dsc(t, lm, recvA, "item.not_examined", good))
		e.refusedRebuild("an item.not_examined for an item that is not in mismatch")
	})
}
