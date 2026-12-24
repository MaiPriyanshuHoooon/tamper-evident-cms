package workflow_test

// M10 audit S2 (FR-WF-11, D-69): whoever signed a difference on an item of the case does not do its technical
// review, as an acting Team Lead or otherwise.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestActing_WhoSignedADifferenceDoesNoTechnicalReview_FR_AUTH_06_FR_WF_11(t *testing.T) {
	e := actingWorld(t)
	e.appoint(an2, tl)
	e.ready(recvA, an, an2)
	e.m1Reported(recvA)
	e.mustApply(dsc(t, an2, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	e.mustApply(dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-2", neWhy))))

	list := releaseData(relEntry("M-1", repSHA1), relNotExamined("M-2"))
	for action, data := range map[string]map[string]any{
		"review.approved": list,
		"review.returned": returnData(returnReason("M-1", retWhy1)),
	} {
		e.refusedAt(actingSigned(t, an2, auth.TeamLead, tl.ID, during, recvA, action, data), during,
			workflow.ErrSelfReview, action+" by whoever signed the difference")
	}
	b := e.acted(actingSigned(t, tl, auth.TeamLead, "", during, recvA, "review.approved", list), during)
	e.wantCase(recvA, "final_review", b.N)
}
