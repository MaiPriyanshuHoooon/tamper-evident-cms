package workflow_test

// F4.20 (FR-WF-11, D-77): whoever was the analyst of an item of the case, that is, signed its receipt, does neither
// the technical review nor the final review, also after a change of analyst. Who was only assigned is not barred.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// handedOver readies case recvA until both items are reported by an2: an received M-1 first and gave it up.
func (e env) handedOver() {
	e.t.Helper()
	e.ready(recvA, an, an2)
	e.storeReportFiles()
	e.mustApply(recvM1(e.t, an, recvA))
	e.mustApply(reassign(e.t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2))
	e.mustApply(recvM1(e.t, an2, recvA))
	e.mustApply(imageM1(e.t, an2, recvA))
	e.mustApply(recvM2(e.t, an2, recvA))
	e.mustApply(dsc(e.t, an2, recvA, "report.signed", goodReport("M-1", "M-2")))
}

func TestApply_AnEarlierAnalystOfAnItemDoesNoTechnicalReview_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.handedOver()
	anTL := e.promote(an, auth.TeamLead, "Analyst")
	for _, s := range []struct {
		action string
		data   map[string]any
	}{{"review.approved", approveData()}, {"review.returned", returnData(returnReason("M-1", retWhy1))}} {
		e.refusedRows(dsc(t, anTL, recvA, s.action, s.data), workflow.ErrSelfReview)
	}
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	e.rebuildsAsLive()
}

func TestApply_AnEarlierAnalystOfAnItemDoesNoFinalReview_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.handedOver()
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	anLM := e.promote(an, auth.LabManager, "Analyst")
	e.refusedRows(dsc(t, anLM, recvA, "report.released", goodRelease()), workflow.ErrSelfReview)
	e.refusedRows(dsc(t, anLM, recvA, "final.returned", returnData(returnReason("M-1", retWhy1))), workflow.ErrSelfReview)
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))
}

// Assigned and given to another before receipt: never the analyst who held the item.
func TestApply_WhoWasOnlyAssignedMayReview_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an2)
	e.storeReportFiles()
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl))
	e.mustApply(recvM1(t, an2, recvA))
	e.mustApply(imageM1(t, an2, recvA))
	e.mustApply(recvM2(t, an2, recvA))
	e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-1", "M-2")))
	anTL := e.promote(an, auth.TeamLead, "Analyst")
	e.mustApply(dsc(t, anTL, recvA, "review.approved", approveData()))
}

// With one Team Lead who examined an item before, an analyst with no part in the case acts as Team Lead.
func TestActing_AnEarlierAnalystDoesNoTechnicalReviewAsActingTeamLead_FR_AUTH_06_FR_WF_11(t *testing.T) {
	e := actingWorld(t)
	e.appoint(an, tl)
	e.handedOver()
	e.refusedAt(actingSigned(t, an, auth.TeamLead, tl.ID, during, recvA, "review.approved", approveData()), during,
		workflow.ErrSelfReview, "review.approved by an earlier analyst who acts as Team Lead")
}

func TestRebuild_RefusesATechnicalReviewByAnEarlierAnalyst_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.handedOver()
	anTL := e.promote(an, auth.TeamLead, "Analyst")
	e.seedAssigned(dsc(t, anTL, recvA, "review.approved", approveData())) // as someone with insert rights could
	e.refusedRebuildIs(workflow.ErrSelfReview, "a technical review by an earlier analyst")
}
