package workflow_test

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F10.2; FR-WF-16, FR-WF-09, FR-WF-10, FR-LED-04, FR-LED-05; SDS 3.5, 10.3).
//
//	case.reopened   DSC, Lab Manager alone. Data: exactly {"items": [mark, ...], "reason": text}.
//
//   - From "released" or "closed" only. Not from "resealed": the IO collects first (SDS 10.3: released or closed).
//   - Each item named had a report in the latest release. It goes to Verified; the case to "in_examination".
//     The other items keep their state.
//   - The same three steps are done again: report.signed (the assigned analyst), review.approved, report.released.
//     Approval and release list every item with its latest report.
//   - report.signed of a reopened item carries "changes", a text that is not blank, and a report file that no
//     earlier report.signed block of the item names. A first report has no "changes" key.
//   - A review returns only reopened items.
//   - At the new release each reopened item takes back the state it had before (reported, re-sealed, returned or
//     kept), and the case state follows: nothing is re-sealed or returned twice.
//   - While reopened: corrections stay refused (SDS 3.5: after release nothing), and a reopened item cannot be
//     given to another analyst (that would lead to a receipt of a device that may have left) or have its lock
//     code shown.

const (
	reopenWhy = "The court asked for the deleted messages also."
	changed   = "Adds the deleted messages recovered from the image."
)

func reopenData(why string, marks ...string) map[string]any {
	items := []any{}
	for _, m := range marks {
		items = append(items, m)
	}
	return map[string]any{"items": items, "reason": why}
}

// amended is the report of M-1 after a reopening: the second report file and the statement of what changed.
func amended(changes string) map[string]any {
	en := repEntry("M-1", tool1, ver1)
	en["report"] = hashOf(repSHA1v2)
	en["changes"] = changes
	return reportData(en)
}

func amendedRelease() map[string]any {
	return releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))
}

// closedDevices readies case ref (devices M-1 of an, M-2 of an2) released, re-sealed, returned and so closed.
func (e env) closedDevices(ref string) {
	e.t.Helper()
	e.resealedDevices(ref)
	e.mustApply(dsc(e.t, io, ref, "items.returned", goodReturn1()))
	e.mustApply(dsc(e.t, io, ref, "items.returned", goodReturn2()))
}

// amend takes a reopened M-1 through report, technical review and release, and returns the three blocks.
func (e env) amend(ref string) (report, release ledger.Block) {
	e.t.Helper()
	e.storeReport1v2()
	report = e.mustApply(dsc(e.t, an, ref, "report.signed", amended(changed)))
	e.wantCaseState(ref, workflow.CaseTechReview, workflow.ItemReported, e.stateOf(ref).Items["M-2"])
	e.mustApply(dsc(e.t, tl, ref, "review.approved", amendedRelease()))
	release = e.mustApply(dsc(e.t, lm, ref, "report.released", amendedRelease()))
	return report, release
}

func TestApply_AClosedCaseIsReopenedAmendedAndClosedAgainWithoutASecondReturn_FR_WF_16(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	m2, cols := e.itemRow(recvA, "M-2"), e.resealCols(recvA, "M-1")
	old := e.caseBlocks(recvA)

	data := reopenData(reopenWhy, "M-1")
	b := e.applied(dsc(t, lm, recvA, "case.reopened", data), data)
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemVerified, workflow.ItemReturned)
	e.wantCase(recvA, "in_examination", b.N)
	e.wantItem(recvA, "M-1", "verified", an.ID, b.N)
	if e.itemRow(recvA, "M-2") != m2 {
		t.Fatal("reopening M-1 changed the row of M-2")
	}

	_, release := e.amend(recvA)
	e.wantCaseState(recvA, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemReturned)
	e.wantCase(recvA, "closed", release.N)
	if got := e.itemRow(recvA, "M-1").status; got != "returned" {
		t.Errorf("M-1 = %q after the amended release, want returned", got)
	}
	if got := e.resealCols(recvA, "M-1"); got.newSeal != cols.newSeal {
		t.Errorf("the seal of the returned item changed: %+v, was %+v", got, cols)
	}
	// The old blocks, the first report and release among them, are as they were: add-only.
	for i, was := range old {
		if got := e.caseBlocks(recvA)[i]; got.Code != was.Code {
			t.Errorf("block %d of the case changed", i+1)
		}
	}
	e.rebuildsAsLive()
}

func TestApply_AReleasedCaseIsAmendedAndItsItemsKeepWhereTheyWere_FR_WF_16(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.mustApply(dsc(t, an, recvA, "items.resealed", goodReseal1())) // M-1 sealed, M-2 not yet
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	// Nothing is re-sealed or returned while the case is in examination again.
	e.refusedRows(dsc(t, an2, recvA, "items.resealed", goodReseal2()), workflow.ErrOutOfOrder)
	e.amend(recvA)
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemResealed, workflow.ItemReported)
	e.mustApply(dsc(t, an2, recvA, "items.resealed", goodReseal2()))
	e.wantCaseState(recvA, workflow.CaseResealed, workflow.ItemResealed, workflow.ItemResealed)
	e.rebuildsAsLive()
}

func TestApply_AnAmendedReportWithoutAStatementOfWhatChangedIsRefused_FR_WF_16(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.storeReport1v2()

	without := amended(changed)
	delete(without["reports"].([]any)[0].(map[string]any), "changes")
	sameFile := amended(changed)
	sameFile["reports"].([]any)[0].(map[string]any)["report"] = hashOf(repSHA1)
	for name, d := range map[string]map[string]any{"no statement": without, "blank statement": amended("  "), "the old report file again": sameFile} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, an, recvA, "report.signed", d), workflow.ErrInvalid)
		})
	}

	// After a return in the second round the statement is still needed, and only reopened items can be returned.
	e.mustApply(dsc(t, an, recvA, "report.signed", amended(changed)))
	e.refusedRows(dsc(t, tl, recvA, "review.returned", returnData(returnReason("M-2", retWhy1))), workflow.ErrOutOfOrder)
	e.mustApply(dsc(t, tl, recvA, "review.returned", returnData(returnReason("M-1", retWhy1))))
	e.refusedRows(dsc(t, an, recvA, "report.signed", without), workflow.ErrInvalid)
	e.mustApply(dsc(t, an, recvA, "report.signed", amended(changed))) // the new file, not yet released, may be named again

	// The release names the latest report, not the one released before.
	e.refusedRows(dsc(t, tl, recvA, "review.approved", goodRelease()), workflow.ErrInvalid)

	// A third version may not be one of the files already released.
	e.mustApply(dsc(t, tl, recvA, "review.approved", amendedRelease()))
	e.mustApply(dsc(t, lm, recvA, "report.released", amendedRelease()))
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.refusedRows(dsc(t, an, recvA, "report.signed", sameFile), workflow.ErrInvalid)
}

func TestApply_ReopeningIsForTheLabManagerWithAReasonOnAReportedItemOfAReleasedCase_FR_WF_16(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.releasedNotExamined(recvB)
	e.finalReview(recvC)
	good := reopenData(reopenWhy, "M-1")

	for _, a := range []actor{tl, an, io} {
		e.refusedRows(dsc(t, a, recvA, "case.reopened", good), workflow.ErrRole)
	}
	e.refusedRows(sess(t, lm, recvA, "case.reopened", good), workflow.ErrWrongKind)
	e.refusedRows(dsc(t, lm, recvC, "case.reopened", good), workflow.ErrOutOfOrder) // not released yet
	e.refusedRows(dsc(t, lm, recvB, "case.reopened", reopenData(reopenWhy, "M-2")), workflow.ErrOutOfOrder)

	extra := reopenData(reopenWhy, "M-1")
	extra["note"] = "x"
	for _, c := range []struct {
		name string
		data map[string]any
		want error
	}{
		{"no reason", map[string]any{"items": []any{"M-1"}}, workflow.ErrInvalid},
		{"blank reason", reopenData(" ", "M-1"), workflow.ErrInvalid},
		{"unknown key", extra, workflow.ErrInvalid},
		{"an item twice", reopenData(reopenWhy, "M-1", "M-1"), workflow.ErrInvalid},
		{"no item", reopenData(reopenWhy), workflow.ErrUnknownItem},
		{"not an item", reopenData(reopenWhy, "M-9"), workflow.ErrUnknownItem},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, lm, recvA, "case.reopened", c.data), c.want)
		})
	}

	e.mustApply(dsc(t, lm, recvA, "case.reopened", good))
	e.refusedRows(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-2")), workflow.ErrOutOfOrder) // already open
}

func TestApply_AResealedCaseIsNotReopenedBeforeItsItemsAreCollected_FR_WF_16(t *testing.T) {
	e := newEnv(t)
	e.resealedDevices(recvA)
	e.refusedRows(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")), workflow.ErrOutOfOrder)
}

// The records of a released case stay closed to change while it is amended: only a new report is made.
func TestApply_WhileReopenedNothingElseOfTheCaseIsOpenedAgain_FR_WF_16_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.refusedRows(dsc(t, lm, recvA, "record.corrected", map[string]any{}), workflow.ErrOutOfOrder)
	e.refusedRows(reassign(t, recvA, absentData(an2.ID, "On leave", "M-1"), tl, an2), workflow.ErrOutOfOrder)
	// The IO may still fetch the report that was released; the old one stays.
	e.mustApply(sess(t, io, recvA, "report.downloaded", goodRelease()))
	if workflow.CheckRole("case.reopened", auth.Auditor) == nil {
		t.Error("the Auditor may reopen a case")
	}
}

func TestRevealSecret_RefusedForAReopenedItem_FR_WF_16_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.storeReportFiles()
	e.registerLocked(k, recvA)
	e.examine(recvA)
	for _, m := range []string{"M-1", "M-2"} {
		e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData(m, photoABC, photoABC)))
		e.mustApply(dsc(t, an, recvA, "report.signed", goodReport(m)))
	}
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrOutOfOrder)
}

// A block that did not come through Apply is judged by Rebuild (and by the Auditor, which uses the same checks).
func TestRebuild_RefusesAnAmendedReportWithoutAStatementOfWhatChanged_FR_WF_16_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.storeReport1v2()
	d := amended(changed)
	delete(d["reports"].([]any)[0].(map[string]any), "changes")
	e.seedAssigned(dsc(t, an, recvA, "report.signed", d))
	e.refusedRebuildIs(workflow.ErrInvalid, "an amended report without a statement of what changed")
}
