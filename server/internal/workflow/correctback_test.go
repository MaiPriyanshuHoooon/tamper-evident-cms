package workflow_test

// D-77, Q10 (FR-LED-05, SDS 3.5): after the technical review and before release, a correction of what identifies a
// device, or of the examination asked, sends the case back to the Team Lead. The reports stay; a new technical
// review is needed before release. Any other correction changes nothing.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// approvedCase is a case in final review; it returns the registration and the acceptance block.
func (e env) approvedCase(ref string) (reg, acc int64) {
	e.t.Helper()
	reg, acc = e.correctable(ref)
	e.storeReportFiles()
	e.mustApply(dsc(e.t, tl, ref, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.mustApply(dsc(e.t, an, ref, "items.received", recvData(false, devEntry("M-1"), devEntry("M-2"))))
	e.mustApply(dsc(e.t, an, ref, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(e.t, an, ref, "item.imaged", imagedData("M-2", photoABC, photoABC)))
	e.mustApply(dsc(e.t, an, ref, "report.signed", goodReport("M-1", "M-2")))
	e.mustApply(dsc(e.t, tl, ref, "review.approved", approveData()))
	return reg, acc
}

func TestApply_ACorrectionOfTheDeviceOrTheExaminationSendsTheCaseBackToTheTeamLead_D77(t *testing.T) {
	for name, c := range map[string]struct {
		change  map[string]any
		signers []actor
	}{
		"what identifies a device": {chgItem("M-1", "model", "X2"), []actor{io, lm}},
		"the examination asked":    {chg("exam_required", "Extract photographs"), []actor{io}},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			reg, _ := e.approvedCase(corrA)
			items := e.stateOf(corrA).Items
			data := corr(reg, c.change)
			if len(c.signers) == 2 {
				data = approvedBy(data, lm)
			}
			before := e.table()
			b := e.applied(fixTwo(t, corrA, data, c.signers...), data)

			after := e.stateOf(corrA)
			if after.Case != workflow.CaseTechReview {
				t.Fatalf("case %q, want %q", after.Case, workflow.CaseTechReview)
			}
			for mark, s := range items {
				if after.Items[mark] != s {
					t.Errorf("item %s: %q, was %q", mark, after.Items[mark], s)
				}
			}
			if got := e.table()["case "+corrA]; got["status"] != "tech_review" || got["last_block"] != num(b.N) || before["case "+corrA]["status"] != "final_review" {
				t.Errorf("case row %v", got)
			}
			e.refusedRows(dsc(t, lm, corrA, "report.released", goodRelease()), workflow.ErrOutOfOrder)
			// whoever did the technical review still may not release, and the Team Lead reviews again
			e.mustApply(dsc(t, tl, corrA, "review.approved", approveData()))
			e.mustApply(dsc(t, lm, corrA, "report.released", goodRelease()))
			e.rebuildsAsLive()
			if _, err := workflow.StateOf(e.caseBlocks(corrA)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestApply_AnyOtherCorrectionLeavesTheTechnicalReviewStanding_D77(t *testing.T) {
	e := newEnv(t)
	reg, acc := e.approvedCase(corrA)
	// the helpers refuse a change of state
	e.free(corrA, io, corr(reg, chg("offence", "Forgery"), chg("priority_reason", "Victim at risk"), chgItem("M-1", "colour", "blue")))
	e.free(corrA, lm, corr(acc, chg("notes", "Seals intact")))
	e.identity(corrA, approvedBy(corr(reg, chg("court", "Sessions Court"), chg("fir_no", "132/2026"), chg("pending_before_2024_07_01", true)), lm), io, lm)
	e.mustApply(dsc(t, lm, corrA, "report.released", goodRelease()))
	e.rebuildsAsLive()
}
