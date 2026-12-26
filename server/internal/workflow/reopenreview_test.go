package workflow_test

// F4.20 in a reopened case (FR-WF-11, FR-WF-16, D-77): a new analyst signs no receipt there, so whoever a change of
// analyst named after the reopening was the analyst of the item, also when replaced again.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// reassignedTwice reopens M-1 of a closed case: an gives it to an3, who gives it to an2, who reports it again.
func (e env) reassignedTwice() {
	e.t.Helper()
	e.addUser(an3, "Third Analyst")
	e.closedDevices(recvA)
	e.mustApply(dsc(e.t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.mustApply(reassign(e.t, recvA, reassignData(an3.ID, "M-1"), tl, an, an3))
	e.mustApply(reassign(e.t, recvA, reassignData(an2.ID, "M-1"), tl, an3, an2))
	e.storeReport1v2()
	e.mustApply(dsc(e.t, an2, recvA, "report.signed", amended(changed)))
}

func TestApply_AnAnalystOfAReopenedItemDoesNoTechnicalReview_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.reassignedTwice()
	an3TL := e.promote(an3, auth.TeamLead, "Third Analyst")
	for _, s := range []struct {
		action string
		data   map[string]any
	}{{"review.approved", amendedRelease()}, {"review.returned", returnData(returnReason("M-1", retWhy1))}} {
		e.refusedRows(dsc(t, an3TL, recvA, s.action, s.data), workflow.ErrSelfReview)
	}
	e.mustApply(dsc(t, tl, recvA, "review.approved", amendedRelease()))
	e.rebuildsAsLive()
}

func TestApply_AnAnalystOfAReopenedItemDoesNoFinalReview_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.reassignedTwice()
	e.mustApply(dsc(t, tl, recvA, "review.approved", amendedRelease()))
	an3LM := e.promote(an3, auth.LabManager, "Third Analyst")
	e.refusedRows(dsc(t, an3LM, recvA, "report.released", amendedRelease()), workflow.ErrSelfReview)
	e.refusedRows(dsc(t, an3LM, recvA, "final.returned", returnData(returnReason("M-1", retWhy1))), workflow.ErrSelfReview)
	e.mustApply(dsc(t, lm, recvA, "report.released", amendedRelease()))
}

func TestErasure_AnAnalystOfAReopenedItemSignsNoOrder_FR_RET_02_FR_WF_11(t *testing.T) {
	for name, signers := range map[string]func(e env) (first, second actor){
		"as Lab Manager": func(e env) (actor, actor) { return e.promote(an3, auth.LabManager, "Third Analyst"), tl },
		"as Team Lead":   func(e env) (actor, actor) { return lm, e.promote(an3, auth.TeamLead, "Third Analyst") },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.reassignedTwice()
			e.mustApply(dsc(t, tl, recvA, "review.approved", amendedRelease()))
			e.mustApply(dsc(t, lm, recvA, "report.released", amendedRelease()))
			e.wantCaseState(recvA, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemReturned)
			e.storeOrder()
			first, second := signers(e)
			data := courtOrder()
			data["team_lead"] = second.ID
			e.refusedRows(jointly(t, recvA, "erasure.ordered", data, first, second), workflow.ErrSelfReview)
		})
	}
}

func TestActing_AnAnalystOfAReopenedItemDoesNoTechnicalReviewAsActingTeamLead_FR_AUTH_06_FR_WF_11(t *testing.T) {
	e := actingWorld(t)
	e.addUser(an3, "Third Analyst")
	e.appoint(an3, tl)
	e.closedDevices(recvA)
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.mustApply(reassign(t, recvA, reassignData(an3.ID, "M-1"), tl, an, an3))
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an3, an2))
	e.storeReport1v2()
	e.mustApply(dsc(t, an2, recvA, "report.signed", amended(changed)))
	e.refusedAt(actingSigned(t, an3, auth.TeamLead, tl.ID, during, recvA, "review.approved", amendedRelease()), during,
		workflow.ErrSelfReview, "review.approved by an analyst of the reopened item who acts as Team Lead")
}

func TestRebuild_RefusesATechnicalReviewByAnAnalystOfAReopenedItem_FR_WF_11_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.reassignedTwice()
	an3TL := e.promote(an3, auth.TeamLead, "Third Analyst")
	e.seedAssigned(dsc(t, an3TL, recvA, "review.approved", amendedRelease())) // as someone with insert rights could
	e.refusedRebuildIs(workflow.ErrSelfReview, "a technical review by an analyst of a reopened item")
}
