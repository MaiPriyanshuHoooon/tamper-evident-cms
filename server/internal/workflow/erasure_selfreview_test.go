package workflow_test

// F11.2 (FR-RET-02, FR-WF-11): no officer whose own work in the case the order would remove signs the order. The
// Lab Manager is judged as at the final review and the Team Lead as at the technical review.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestErasure_NoOfficerWhoWorkedOnTheCaseSignsTheOrder_FR_RET_02_FR_WF_11(t *testing.T) {
	// order is the court order signed by first and second.
	order := func(t *testing.T, first, second actor) ledger.Signed {
		data := courtOrder()
		data["team_lead"] = second.ID
		return jointly(t, recvA, "erasure.ordered", data, first, second)
	}
	for name, signers := range map[string]func(e env) (first, second actor){
		"the analyst as Lab Manager": func(e env) (actor, actor) { return e.promote(an, auth.LabManager, "Analyst"), tl },
		"the analyst as Team Lead":   func(e env) (actor, actor) { return lm, e.promote(an2, auth.TeamLead, "Analyst") },
		"the IO as Lab Manager":      func(e env) (actor, actor) { return e.promote(io, auth.LabManager, "IO"), tl },
		"the IO as Team Lead":        func(e env) (actor, actor) { return lm, e.promote(io, auth.TeamLead, "IO") },
		"the reviewer as Lab Manager": func(e env) (actor, actor) {
			e.addUser(tl2, "Team Lead Two")
			return e.promote(tl, auth.LabManager, "Team Lead"), tl2
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.closedDevices(recvA) // an and an2 examined, tl did the technical review, lm released
			e.storeOrder()
			first, second := signers(e)
			e.refusedRows(order(t, first, second), workflow.ErrSelfReview)
		})
	}
}
