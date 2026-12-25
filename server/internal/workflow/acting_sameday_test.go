package workflow_test

// Q28 (a) (FR-AUTH-06, ADR-035): an appointment may name the day of its proposal. Its rights begin when the
// confirming block is saved, never earlier: an action signed or saved before that stays refused.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestActing_TheSameDayFromTheConfirmationAndNeverEarlier_FR_AUTH_06(t *testing.T) {
	e := actingWorld(t)
	for _, ref := range []string{recvA, recvB} {
		e.acceptedCase(ref)
	}
	// now is 01:30 in India on 16 December, so that day began at 18:30 UTC on the 15th, before now.
	today := time.Date(2026, 12, 15, 18, 30, 0, 0, time.UTC)
	id := e.propose(map[string]any{"user_id": an2.ID, "for": tl.ID, "role": "team_lead",
		"from": today.Format(time.RFC3339), "until": actUntil.Format(time.RFC3339)})
	confirmed := now.Add(2 * time.Minute)
	s, _ := userSigned(t, "user.confirmed", lm, map[string]any{"proposal": id})
	if _, err := users.Save(e.ctx, e.app, s, confirmed, pki().pool, e.lists); err != nil {
		t.Fatal(err)
	}

	before := confirmed.Add(-time.Minute)
	e.refusedAt(assignAs(t, an2, recvA, an.ID, before), before, auth.ErrSigner, "saved before the confirmation")
	e.refusedAt(assignAs(t, an2, recvA, an.ID, before), confirmed.Add(time.Minute), auth.ErrSigner,
		"signed before the confirmation and saved after it")
	e.acted(assignAs(t, an2, recvA, an.ID, confirmed), confirmed)
	e.refusedAt(assignAs(t, an2, recvB, an.ID, actUntil), actUntil, auth.ErrSigner, "at the end")
	e.rebuildsAsLive()
}
