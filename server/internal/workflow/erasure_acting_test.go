package workflow_test

// F11.2 (FR-RET-02, FR-AUTH-06): an erasure is ordered by the Lab Manager and a Team Lead in person.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestErasure_AnActingLabManagerOrdersNoErasure_FR_RET_02_FR_AUTH_06(t *testing.T) {
	e := actingWorld(t)
	e.closedDevices(recvA)
	e.storeOrder()
	e.appoint(tl, lm)
	data := courtOrder()
	data["team_lead"] = tl2.ID
	s := actingSigned(t, tl, auth.LabManager, lm.ID, during, recvA, "erasure.ordered", data)
	s.Signatures = append(s.Signatures, ledger.Signature{})
	s.Signatures[1] = sign(t, tl2.Cert, tl2.ID, s.Content)
	e.refusedAt(s, during, workflow.ErrRole, "an acting Lab Manager ordering an erasure")
}
