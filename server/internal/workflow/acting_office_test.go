package workflow_test

// Q28 (d) (FR-AUTH-06, FR-LED-05, ADR-035): when the appointment under which an acting Lab Manager accepted a case is
// no longer in force, the Lab Manager in office may correct that acceptance, with his or her own signature. The acting
// officer's rights are unchanged.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// actingAcceptance is a case accepted by tl as acting Lab Manager, with notes, and the number of that block.
func actingAcceptance(e env) int64 {
	e.t.Helper()
	e.registerReal(recvA, "urgent")
	data := acceptData("M-1", "M-2")
	data["checks"].(map[string]any)["notes"] = "Box dented"
	return e.acted(actingSigned(e.t, tl, auth.LabManager, lm.ID, during, recvA, "case.accepted", data), during).N
}

func notesFix(block int64, value string) map[string]any {
	return map[string]any{"block": block, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "notes", "value": value}}}
}

// signedNow is an action of a in role, for forID ("" for the own role), signed at at.
func signedNow(t *testing.T, a actor, role auth.Role, forID string, at time.Time, data map[string]any) ledger.Signed {
	t.Helper()
	return actingSigned(t, a, role, forID, at, recvA, "record.corrected", data)
}

func TestActing_TheLabManagerCorrectsAnAcceptanceAfterTheDates_FR_AUTH_06_FR_LED_05(t *testing.T) {
	e := actingWorld(t)
	e.appoint(tl, lm)
	n := actingAcceptance(e)
	byLM := func(at time.Time, value string) ledger.Signed {
		return signedNow(t, lm, auth.LabManager, "", at, notesFix(n, value))
	}
	e.refusedAt(byLM(during, "Box torn"), during, cases.ErrRefused, "during the dates")
	last := actUntil.Add(-time.Second)
	e.refusedAt(byLM(last, "Box torn"), last, cases.ErrRefused, "one second before the end")

	e.refusedAt(signedNow(t, tl, auth.LabManager, lm.ID, actUntil, notesFix(n, "Box torn")), actUntil, auth.ErrSigner,
		"the acting officer after the dates")
	e.refusedAt(signedNow(t, tl, auth.TeamLead, "", actUntil, notesFix(n, "Box torn")), actUntil, workflow.ErrRole,
		"the acting officer in the own role")
	e.refusedAt(signedNow(t, io, auth.IO, "", actUntil, notesFix(n, "Box torn")), actUntil, cases.ErrRefused, "the IO")

	b := e.acted(byLM(actUntil, "Box torn"), actUntil)
	// And again: the block corrected is still the acceptance.
	later := actUntil.Add(time.Hour)
	b = e.acted(byLM(later, "Box torn at one corner"), later)
	e.wantCase(recvA, "accepted", b.N)
	e.rebuildsAsLive()
}

func TestActing_AnEarlyEndOpensTheAcceptanceToTheLabManager_FR_AUTH_06_FR_LED_05(t *testing.T) {
	e := actingWorld(t)
	id := e.appoint(tl, lm)
	n := actingAcceptance(e)
	end := e.propose(map[string]any{"ends": id})
	e.userBlock("user.confirmed", au, map[string]any{"proposal": end})
	e.acted(signedNow(t, lm, auth.LabManager, "", during, notesFix(n, "Box torn")), during)

	// A later appointment of the same officer takes nothing from the Lab Manager.
	next := e.propose(map[string]any{"user_id": tl.ID, "for": lm.ID, "role": "lab_manager",
		"from": actUntil.Format(time.RFC3339), "until": actUntil.Add(24 * time.Hour).Format(time.RFC3339)})
	e.userBlock("user.confirmed", au, map[string]any{"proposal": next})
	later := actUntil.Add(time.Hour)
	e.acted(signedNow(t, lm, auth.LabManager, "", later, notesFix(n, "Box torn at one corner")), later)
	e.rebuildsAsLive()
}

// No wider right than for an own acceptance: the acting officer's own steps and other records stay closed, and an
// acceptance that a Lab Manager signed is corrected by that Lab Manager alone, as before.
func TestActing_TheNewRightIsOnlyForTheAcceptance_FR_AUTH_06_FR_LED_05(t *testing.T) {
	e := actingWorld(t)
	e.appoint(tl, lm)
	n := actingAcceptance(e)
	var registered int64
	if err := e.app.QueryRow(`SELECT min(n) FROM ledger_blocks WHERE case_ref = $1`, recvA).Scan(&registered); err != nil {
		t.Fatal(err)
	}
	offence := map[string]any{"block": registered, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "offence", "value": "Forgery"}}}
	e.refusedAt(signedNow(t, lm, auth.LabManager, "", actUntil, offence), actUntil, cases.ErrRefused,
		"the registration")
	// The acting officer corrects during the dates, as before.
	e.acted(signedNow(t, tl, auth.LabManager, lm.ID, during, notesFix(n, "Box torn")), during)
}
