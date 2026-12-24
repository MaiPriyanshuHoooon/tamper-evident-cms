package workflow_test

// M10 audit S6 (FR-AUTH-06, ADR-035): somebody who can add rows to the ledger and has two DSCs first writes two
// users that no officer signed, and lets them appoint an acting officer. That appointment gives no rights.

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// forge writes a block past every check.
func (e env) forge(s ledger.Signed) {
	e.t.Helper()
	_, err := ledger.AppendChecked(context.Background(), e.app, s, now,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil })
	if err != nil {
		e.t.Fatalf("append the forged block: %v", err)
	}
}

func TestActing_AnAppointmentByForgedUsersGivesNoRights_FR_AUTH_06(t *testing.T) {
	e := actingWorld(t)
	e.acceptedCase(recvA)
	// The two DSCs are of nobody in the system.
	admin, manager := actor{"u-forged-sa", auth.SuperAdmin, 70}, actor{"u-forged-lm", auth.LabManager, 71}
	// Each user change is in the names of the officers who may make it, with their certificates, which are in every
	// signed block, and with signatures of nothing.
	for _, x := range []struct{ who, proposer, confirmer actor }{{admin, lm, au}, {manager, sa, au}} {
		proposed, id := userSigned(t, "user.proposed", x.proposer, userRec(x.who, "Forged"))
		proposed.Signatures[0] = sign(t, x.proposer.Cert, x.proposer.ID, []byte("another text"))
		e.forge(proposed)
		confirmed, _ := userSigned(t, "user.confirmed", x.confirmer, map[string]any{"proposal": id})
		confirmed.Signatures[0] = sign(t, x.confirmer.Cert, x.confirmer.ID, []byte("another text"))
		e.forge(confirmed)
	}
	proposed, id := userSigned(t, "acting.proposed", admin, map[string]any{"user_id": an2.ID, "for": tl.ID,
		"role": string(auth.TeamLead), "from": actFrom.Format(time.RFC3339), "until": actUntil.Format(time.RFC3339)})
	e.forge(proposed)
	confirmed, _ := userSigned(t, "user.confirmed", manager, map[string]any{"proposal": id})
	e.forge(confirmed)

	tx, err := e.app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	a, ok, err := workflow.ActingAt(e.ctx, tx, an2.ID, during, pki().pool, e.lists.In(tx))
	if err != nil || ok {
		t.Errorf("ActingAt = %+v, %v, %v, want no appointment", a, ok, err)
	}
}
