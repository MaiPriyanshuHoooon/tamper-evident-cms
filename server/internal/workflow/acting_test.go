package workflow_test

// F10.1 (FR-AUTH-06, FR-WF-11, FR-WF-09, FR-LED-04): case actions by an acting officer.
//
// THE BLOCK. The acting officer signs with the own DSC. The signed content holds "actor" (the acting officer),
// "role" (the role acted in) and "for" (the user ID of the person acted for). Content without "for" is an action
// in one's own role. "for" is used only when the own role may not take the action.
//
// WHEN. An appointment gives its rights from the confirming block on, while from <= saved_at < until and it is
// not ended; both persons must be active and hold the roles they held. saved_at is the time of the block, so
// Apply, Rebuild, the Auditor and cms-verify judge the same moment.
//
// The appointment blocks are those of users/acting_test.go. No new exported name in package workflow.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

var (
	actFrom  = now.Add(24 * time.Hour)
	actUntil = now.Add(72 * time.Hour)
	during   = actFrom.Add(time.Hour)
)

// actingSigned is content in which a acts in role for forID, signed at at by a's DSC.
func actingSigned(t testing.TB, a actor, role auth.Role, forID string, at time.Time, ref, action string, data map[string]any) ledger.Signed {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ledger.Content{Action: action, Actor: a.ID, Case: ref, Data: data, ID: id, Role: string(role), Time: at}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if forID != "" {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		m["for"], _ = json.Marshal(forID)
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if raw, err = ledger.Canonical(b); err != nil {
			t.Fatal(err)
		}
	}
	return ledger.Signed{Content: raw, Signatures: []ledger.Signature{sign(t, a.Cert, a.ID, raw)}}
}

func (e env) acted(s ledger.Signed, at time.Time) ledger.Block {
	e.t.Helper()
	b, err := e.applyAt(s, at)
	if err != nil {
		e.t.Fatalf("Apply: %v", err)
	}
	return b
}

func (e env) refusedAt(s ledger.Signed, at time.Time, want error, why string) {
	e.t.Helper()
	n := e.countBlocks()
	_, err := e.applyAt(s, at)
	if !errors.Is(err, want) {
		e.t.Errorf("%s: err = %v, want %v", why, err, want)
	}
	if e.countBlocks() != n {
		e.t.Errorf("%s: a block was saved", why)
	}
}

func (e env) propose(data map[string]any) string {
	e.t.Helper()
	return e.userBlock("acting.proposed", sa, data)
}

// appoint makes who act for forActor between actFrom and actUntil and returns the proposal's ID.
func (e env) appoint(who, forActor actor) string {
	e.t.Helper()
	id := e.propose(map[string]any{"user_id": who.ID, "for": forActor.ID, "role": string(forActor.Role),
		"from": actFrom.Format(time.RFC3339), "until": actUntil.Format(time.RFC3339)})
	confirmer := lm
	if forActor.Role == auth.LabManager {
		confirmer = au
	}
	e.userBlock("user.confirmed", confirmer, map[string]any{"proposal": id})
	return id
}

func actingWorld(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	e.addUser(tl2, "Team Lead Two")
	return e
}

// assignAs is the acting Team Lead a (for tl) assigning both items to analyst at at.
func assignAs(t testing.TB, a actor, ref, analyst string, at time.Time) ledger.Signed {
	return actingSigned(t, a, auth.TeamLead, tl.ID, at, ref, "items.assigned", assignData("M-1", analyst, "M-2", analyst))
}

func TestActing_AnAnalystActingForATeamLeadTakesHisStepWithOwnDSC_FR_AUTH_06_FR_WF_09(t *testing.T) {
	e := actingWorld(t)
	e.appoint(an2, tl)
	e.acceptedCase(recvA)
	b := e.acted(assignAs(t, an2, recvA, an.ID, during), during)
	env, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Actor, Role, For string }
	if err := json.Unmarshal(env.Content, &c); err != nil {
		t.Fatal(err)
	}
	if c.Actor != an2.ID || c.Role != "team_lead" || c.For != tl.ID || len(env.Signatures) != 1 || env.Signatures[0].By != an2.ID {
		t.Errorf("block: actor %s, role %s, for %s, signatures %d", c.Actor, c.Role, c.For, len(env.Signatures))
	}
	e.wantItem(recvA, "M-1", "assigned", an.ID, b.N)
}

func TestActing_OnlyFromTheStartToTheEnd_FR_AUTH_06(t *testing.T) {
	e := actingWorld(t)
	e.appoint(an2, tl)
	for _, ref := range []string{recvA, recvB} {
		e.acceptedCase(ref)
	}
	for why, at := range map[string]time.Time{"the day before": now.Add(time.Hour), "one second before": actFrom.Add(-time.Second)} {
		e.refusedAt(assignAs(t, an2, recvA, an.ID, at), at, auth.ErrSigner, why)
	}
	e.acted(assignAs(t, an2, recvA, an.ID, actFrom), actFrom)
	last := actUntil.Add(-time.Second)
	// Signed before the end and saved at it: the time of the block counts.
	e.refusedAt(assignAs(t, an2, recvB, an.ID, last), actUntil, auth.ErrSigner, "saved at the end")
	e.refusedAt(assignAs(t, an2, recvB, an.ID, actUntil.Add(time.Hour)), actUntil.Add(time.Hour), auth.ErrSigner, "after the end")
	e.acted(assignAs(t, an2, recvB, an.ID, last), last)
}

func TestActing_NothingWithoutAConfirmedAppointmentThatSaysSo_FR_AUTH_06_FR_ADM_04(t *testing.T) {
	e := actingWorld(t)
	e.acceptedCase(recvA)
	e.refusedAt(assignAs(t, an2, recvA, an.ID, during), during, auth.ErrSigner, "no appointment")
	// A proposal alone: one person.
	e.propose(map[string]any{"user_id": an2.ID, "for": tl.ID, "role": "team_lead",
		"from": actFrom.Format(time.RFC3339), "until": actUntil.Format(time.RFC3339)})
	e.refusedAt(assignAs(t, an2, recvA, an.ID, during), during, auth.ErrSigner, "a proposal that is not confirmed")
	e.appoint(an2, tl)
	data := assignData("M-1", an.ID, "M-2", an.ID)
	e.refusedAt(actingSigned(t, an2, auth.TeamLead, "", during, recvA, "items.assigned", data), during, auth.ErrSigner,
		`the role without "for"`)
	e.refusedAt(actingSigned(t, an2, auth.TeamLead, tl2.ID, during, recvA, "items.assigned", data), during, auth.ErrSigner,
		"for another person")
	e.refusedAt(actingSigned(t, an, auth.TeamLead, tl.ID, during, recvA, "items.assigned", assignData("M-1", an2.ID)),
		during, auth.ErrSigner, "by another analyst")
	e.refusedAt(actingSigned(t, tl, auth.TeamLead, tl2.ID, during, recvA, "items.assigned", data), during, auth.ErrSigner,
		`"for" in one's own role`)
	// Only the duties of the role acted in.
	e.registerReal(recvB, "urgent")
	e.refusedAt(actingSigned(t, an2, auth.TeamLead, tl.ID, during, recvB, "case.accepted", acceptData("M-1", "M-2")),
		during, workflow.ErrRole, "an acting Team Lead accepting a case")
	// The person acted for keeps the role.
	e.acted(actingSigned(t, tl, auth.TeamLead, "", during, recvA, "items.assigned", assignData("M-1", an.ID)), during)
}

func TestActing_AnEarlyEndNeedsTwoPersonsAndThenStops_FR_AUTH_06(t *testing.T) {
	e := actingWorld(t)
	id := e.appoint(an2, tl)
	for _, ref := range []string{recvA, recvB} {
		e.acceptedCase(ref)
	}
	end := e.propose(map[string]any{"ends": id})
	e.acted(assignAs(t, an2, recvA, an.ID, during), during) // one person ends nothing
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": end})
	e.refusedAt(assignAs(t, an2, recvB, an.ID, during), during, auth.ErrSigner, "after the early end")
}

func TestActing_StopsWhenEitherPersonIsNoLongerWhoWasAppointed_FR_AUTH_06(t *testing.T) {
	for name, change := range map[string]func(e env){
		"the acting officer's account is closed": func(e env) { e.deactivate(an2, "Analyst Two") },
		"the person acted for has another role":  func(e env) { e.promote(tl, auth.Analyst, "Team Lead") },
		"the person acted for is closed":         func(e env) { e.deactivate(tl, "Team Lead") },
	} {
		t.Run(name, func(t *testing.T) {
			e := actingWorld(t)
			e.appoint(an2, tl)
			e.acceptedCase(recvA)
			change(e)
			e.refusedAt(assignAs(t, an2, recvA, an.ID, during), during, auth.ErrSigner, name)
		})
	}
}

func TestActing_NobodyTakesBothSidesOfAStep_FR_AUTH_06_FR_WF_11(t *testing.T) {
	e := actingWorld(t)
	e.appoint(an, tl) // an analyst who will write reports
	e.acceptedCase(recvA)
	e.refusedAt(assignAs(t, an, recvA, an.ID, during), during, workflow.ErrSelfReview, "assigning the items to oneself")
	e.refusedAt(actingSigned(t, an, auth.TeamLead, tl.ID, during, recvA, "items.assigned",
		assignData("M-1", an2.ID, "M-2", an.ID)), during, workflow.ErrSelfReview, "one of the items to oneself")

	// The acting Team Lead may not review the own report.
	e.reported(recvB, an, an)
	e.refusedAt(actingSigned(t, an, auth.TeamLead, tl.ID, during, recvB, "review.approved", approveData()), during,
		workflow.ErrSelfReview, "reviewing the own report")
}

func TestActing_TheTechnicalReviewerIsNotAlsoTheActingLabManager_FR_AUTH_06_FR_WF_11(t *testing.T) {
	e := actingWorld(t)
	e.appoint(tl, lm)
	e.reported(recvA, an, an)
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	as := func(a actor, action string, data map[string]any) ledger.Signed {
		return actingSigned(t, a, auth.LabManager, lm.ID, during, recvA, action, data)
	}
	e.refusedAt(as(tl, "report.released", goodRelease()), during, workflow.ErrSelfReview, "release after own technical review")
	e.refusedAt(as(tl, "final.returned", returnData(returnReason("M-1", "again"))), during, workflow.ErrSelfReview,
		"return at final review after own technical review")

	// Another Team Lead, appointed for later, may.
	id := e.propose(map[string]any{"user_id": tl2.ID, "for": lm.ID, "role": "lab_manager",
		"from": actUntil.Format(time.RFC3339), "until": actUntil.Add(24 * time.Hour).Format(time.RFC3339)})
	e.userBlock("user.confirmed", au, map[string]any{"proposal": id})
	later := actUntil.Add(time.Hour)
	b := e.acted(actingSigned(t, tl2, auth.LabManager, lm.ID, later, recvA, "report.released", goodRelease()), later)
	e.wantCase(recvA, "released", b.N)
}

func TestRebuild_JudgesAnActingBlockByItsOwnTime_FR_AUTH_06_FR_LED_04(t *testing.T) {
	e := actingWorld(t)
	id := e.appoint(an2, tl)
	e.acceptedCase(recvA)
	e.acceptedCase(recvB)
	e.acted(assignAs(t, an2, recvA, an.ID, during), during)
	// Ended after the block: the block stays good.
	end := e.propose(map[string]any{"ends": id})
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": end})
	live := e.dump()
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
	// A block written past the checks, after the end.
	_, err := ledger.AppendChecked(context.Background(), e.app, assignAs(t, an2, recvB, an.ID, during), during,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil })
	if err != nil {
		t.Fatalf("append the forged block: %v", err)
	}
	e.refusedRebuildIs(auth.ErrSigner, "an action of an ended appointment")
}
