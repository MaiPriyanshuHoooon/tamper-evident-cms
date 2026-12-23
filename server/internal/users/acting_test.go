package users_test

// F10.1 (FR-AUTH-06, FR-ADM-04): the rules for appointing an acting officer, through users.Save and Rebuild.
//
// THE BLOCKS (one new action, "acting.proposed"; the confirmation is the existing "user.confirmed")
//
//	acting.proposed  {"user_id", "for", "role", "from", "until"}  who acts, for whom, in which role, and the
//	                  times in UTC (RFC 3339, "Z"): from is included, until is not.
//	acting.proposed  {"ends": "<id of the proposal of an appointment>"}  ends it early.
//	user.confirmed   {"proposal": id}, which may also repeat what is proposed, as for a user.
//
// THE RULES
//   - only after installation; the Super Admin proposes;
//   - the Lab Manager confirms an appointment for a Team Lead, the Auditor one for a Lab Manager (as FR-ADM-04),
//     and the same confirms its early end;
//   - "for" is an active Lab Manager or Team Lead, and "role" is that role;
//   - a Team Lead acts for a Lab Manager, an Analyst for a Team Lead; nobody acts for himself;
//   - from is later than the signed time of the proposal, and until is later than from;
//   - a confirmation signed at or after until is refused;
//   - two appointments whose times overlap may not share the acting officer or the person acted for, and nobody
//     is acted for and acting at the same time.

import (
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

var (
	ioRec  = rec{"u-io", "Inspector", auth.IO, 40, true}
	tlRec  = rec{"u-tl", "Lead One", auth.TeamLead, 30, true}
	tl2Rec = rec{"u-tl2", "Lead Two", auth.TeamLead, 31, true}

	saActor = actor{"u-sa", auth.SuperAdmin, 1}

	actFrom  = t0.Add(24 * time.Hour)
	actUntil = t0.Add(72 * time.Hour)
)

func actingData(who, forID string, role auth.Role, from, until time.Time) map[string]any {
	return map[string]any{"user_id": who, "for": forID, "role": string(role),
		"from": from.UTC().Format(time.RFC3339), "until": until.UTC().Format(time.RFC3339)}
}

// The two appointments that the rules allow: a Team Lead for the Lab Manager, an Analyst for a Team Lead.
func forManager() map[string]any {
	return actingData("u-tl", "u-lm", auth.LabManager, actFrom, actUntil)
}

func forLead() map[string]any {
	return actingData("u-an", "u-tl2", auth.TeamLead, actFrom, actUntil)
}

func actingEnv(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	e.install()
	for _, r := range []rec{ioRec, tlRec, tl2Rec, analyst, analyst2} {
		e.change(sa, lm, r)
	}
	return e
}

func (e env) actingBlock(action string, a actor, data map[string]any, at time.Time) (string, error) {
	e.t.Helper()
	s, id := mkContent(e.t, a, ledger.Content{Action: action, Actor: a.ID, Data: data, Role: string(a.Role), Time: at})
	_, err := users.Save(e.ctx, e.app, s, at, pki().pool, e.lists)
	return id, err
}

func (e env) mustAct(a actor, data map[string]any) string {
	e.t.Helper()
	id, err := e.actingBlock("acting.proposed", a, data, t0)
	if err != nil {
		e.t.Fatalf("acting.proposed %v: %v", data, err)
	}
	return id
}

// appoint is a proposal of the Super Admin and its confirmation by c.
func (e env) appoint(c actor, data map[string]any) string {
	e.t.Helper()
	id := e.mustAct(saActor, data)
	e.mustConfirm(c, id)
	return id
}

func (e env) blockCount() (n int) {
	e.t.Helper()
	if err := e.super.QueryRow(`SELECT count(*) FROM ledger_blocks`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// refusedBlock expects the rules to refuse the block and to save nothing.
func (e env) refusedBlock(action string, a actor, data map[string]any, at time.Time, why string) {
	e.t.Helper()
	n := e.blockCount()
	_, err := e.actingBlock(action, a, data, at)
	if !errors.Is(err, users.ErrRefused) {
		e.t.Errorf("%s: err = %v, want users.ErrRefused", why, err)
	}
	if e.blockCount() != n {
		e.t.Errorf("%s: a block was saved", why)
	}
}

func TestActing_ProposedByTheSuperAdminAndConfirmedAsAUserChangeIs_FR_AUTH_06_FR_ADM_04(t *testing.T) {
	e := actingEnv(t)
	before := snapshot(t, e.app)
	e.appoint(au, forManager())
	e.appoint(lm, forLead())
	after := snapshot(t, e.app)
	if len(before) != len(after) {
		t.Fatalf("an appointment changed the number of users: %d, then %d", len(before), len(after))
	}
	for i := range before {
		if before[i].Role != after[i].Role || before[i].LastBlock != after[i].LastBlock {
			t.Errorf("an appointment changed the record of %s", before[i].UserID)
		}
	}
	// The ledger with the appointments rebuilds.
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
}

func TestActing_TheConfirmationMayShowWhatIsConfirmedAndMustNotDiffer_FR_ADM_04(t *testing.T) {
	e := actingEnv(t)
	id := e.mustAct(saActor, forLead())
	shown := forLead()
	shown["proposal"] = id
	other := forLead()
	other["proposal"] = id
	other["until"] = actUntil.Add(24 * time.Hour).Format(time.RFC3339)
	e.refusedBlock("user.confirmed", lm, other, t0, "a confirmation that shows another end")
	if _, err := e.actingBlock("user.confirmed", lm, shown, t0); err != nil {
		t.Fatalf("a confirmation that shows the appointment: %v", err)
	}
	e.refusedBlock("user.confirmed", lm, map[string]any{"proposal": id}, t0, "confirmed twice")
}

func TestActing_OnlyTheRightTwoPersons_FR_AUTH_06_FR_ADM_04(t *testing.T) {
	e := actingEnv(t)
	for name, a := range map[string]actor{"the Lab Manager": lm, "the Auditor": au,
		"the Team Lead acted for": {"u-tl2", auth.TeamLead, 31}, "the acting officer": {"u-an", auth.Analyst, 10}} {
		e.refusedBlock("acting.proposed", a, forLead(), t0, "proposed by "+name)
	}
	lead := e.mustAct(saActor, forLead())
	manager := e.mustAct(saActor, forManager())
	for name, v := range map[string]struct {
		a  actor
		id string
	}{
		"a Team Lead's, by the Auditor":          {au, lead},
		"a Team Lead's, by the proposer":         {saActor, lead},
		"a Team Lead's, by the one acted for":    {actor{"u-tl2", auth.TeamLead, 31}, lead},
		"a Lab Manager's, by that Lab Manager":   {lm, manager},
		"a Lab Manager's, by the acting officer": {actor{"u-tl", auth.TeamLead, 30}, manager},
		"a Lab Manager's, by the proposer":       {saActor, manager},
	} {
		e.refusedBlock("user.confirmed", v.a, map[string]any{"proposal": v.id}, t0, name)
	}
	e.mustConfirm(lm, lead)
	e.mustConfirm(au, manager)
}

func TestActing_WhoMayBeActedForAndByWhom_FR_AUTH_06(t *testing.T) {
	e := actingEnv(t)
	gone := analyst2
	gone.Active = false
	e.change(sa, lm, gone)
	gone = tl2Rec
	gone.ID, gone.Cert, gone.Active = "u-tl3", 32, false
	e.change(sa, lm, gone)
	d := func(who, forID string, role auth.Role) map[string]any {
		return actingData(who, forID, role, actFrom, actUntil)
	}
	for name, data := range map[string]map[string]any{
		"for an analyst":                      d("u-tl", "u-an", auth.Analyst),
		"for an IO":                           d("u-an", "u-io", auth.IO),
		"for the Auditor":                     d("u-tl", "u-au", auth.Auditor),
		"for the Super Admin":                 d("u-tl", "u-sa", auth.SuperAdmin),
		"an IO for a Team Lead":               d("u-io", "u-tl", auth.TeamLead),
		"an IO for the Lab Manager":           d("u-io", "u-lm", auth.LabManager),
		"an Auditor for a Team Lead":          d("u-au", "u-tl", auth.TeamLead),
		"a Super Admin for the Lab Manager":   d("u-sa", "u-lm", auth.LabManager),
		"an analyst for the Lab Manager":      d("u-an", "u-lm", auth.LabManager),
		"a Team Lead for another Team Lead":   d("u-tl", "u-tl2", auth.TeamLead),
		"the Lab Manager for a Team Lead":     d("u-lm", "u-tl", auth.TeamLead),
		"for oneself":                         d("u-tl", "u-tl", auth.TeamLead),
		"a role the person does not have":     d("u-tl", "u-lm", auth.TeamLead),
		"an acting officer who is not a user": d("u-none", "u-tl", auth.TeamLead),
		"a person who is not a user":          d("u-an", "u-none", auth.TeamLead),
		"a closed account acting":             d("u-an2", "u-tl", auth.TeamLead),
		"for a closed account":                d("u-an", "u-tl3", auth.TeamLead),
	} {
		e.refusedBlock("acting.proposed", saActor, data, t0, name)
	}
	e.mustAct(saActor, forLead()) // the control: the same form, allowed
}

func TestActing_TheDatesStartInTheFutureAndEndAfterTheyStart_FR_AUTH_06(t *testing.T) {
	e := actingEnv(t)
	d := func(from, until time.Time) map[string]any {
		return actingData("u-an", "u-tl2", auth.TeamLead, from, until)
	}
	with := func(k string, v any) map[string]any {
		m := forLead()
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	for name, data := range map[string]map[string]any{
		"from now":                d(t0, actUntil),
		"from the past":           d(t0.Add(-time.Hour), actUntil),
		"ends when it starts":     d(actFrom, actFrom),
		"ends before it starts":   d(actUntil, actFrom),
		"a time with an offset":   with("from", "2026-12-16T14:30:00+05:30"),
		"a date without a time":   with("until", "2026-12-18"),
		"no end":                  with("until", nil),
		"a key that is not known": with("note", "leave"),
	} {
		e.refusedBlock("acting.proposed", saActor, data, t0, name)
	}
	// An appointment that has ended can no longer be confirmed; up to then it can.
	late := e.mustAct(saActor, forLead())
	e.refusedBlock("user.confirmed", lm, map[string]any{"proposal": late}, actUntil, "confirmed at its end")
	if _, err := e.actingBlock("user.confirmed", lm, map[string]any{"proposal": late}, actUntil.Add(-time.Second)); err != nil {
		t.Fatalf("confirmed a second before its end: %v", err)
	}
}

func TestActing_AppointmentsDoNotOverlapOrChain_FR_AUTH_06_FR_WF_11(t *testing.T) {
	e := actingEnv(t)
	d := func(who, forID string, role auth.Role) map[string]any {
		return actingData(who, forID, role, actFrom.Add(time.Hour), actUntil.Add(time.Hour))
	}
	// Both proposed while neither is in force: the second confirmation is the one refused.
	first := e.mustAct(saActor, forManager())
	chained := e.mustAct(saActor, d("u-an", "u-tl", auth.TeamLead))
	e.mustConfirm(au, first)
	e.refusedBlock("user.confirmed", lm, map[string]any{"proposal": chained}, t0, "confirms acting for a person who acts")

	e.refusedBlock("acting.proposed", saActor, d("u-an", "u-tl", auth.TeamLead), t0, "acting for a person who acts")
	e.refusedBlock("acting.proposed", saActor, d("u-tl2", "u-lm", auth.LabManager), t0, "a second acting officer for one person")
	e.refusedBlock("acting.proposed", saActor, d("u-tl", "u-lm", auth.LabManager), t0, "the same appointment twice")

	e.appoint(lm, forLead()) // u-an for u-tl2
	e.refusedBlock("acting.proposed", saActor, d("u-an", "u-tl", auth.TeamLead), t0, "one officer acting for two")
	e.refusedBlock("acting.proposed", saActor, d("u-tl2", "u-lm", auth.LabManager), t0, "a person who is acted for, acting")

	// One that begins when the other ends is allowed.
	e.appoint(au, actingData("u-tl", "u-lm", auth.LabManager, actUntil, actUntil.Add(24*time.Hour)))
}

func TestActing_EarlyEndByTheSameTwoPersons_FR_AUTH_06(t *testing.T) {
	e := actingEnv(t)
	open := e.mustAct(saActor, forManager())
	e.refusedBlock("acting.proposed", saActor, map[string]any{"ends": open}, t0, "end of an appointment not confirmed")
	e.mustConfirm(au, open)
	e.refusedBlock("acting.proposed", saActor, map[string]any{"ends": "00000000000000000000000000000000"}, t0, "end of nothing")
	e.refusedBlock("acting.proposed", lm, map[string]any{"ends": open}, t0, "end proposed by the person acted for")
	e.refusedBlock("acting.proposed", saActor, map[string]any{"ends": open}, actUntil, "end of an appointment that is over")

	end := e.mustAct(saActor, map[string]any{"ends": open})
	// One person alone ends nothing: another for the same person still overlaps.
	e.refusedBlock("acting.proposed", saActor, forManager(), t0, "still in force")
	e.refusedBlock("user.confirmed", lm, map[string]any{"proposal": end}, t0, "end confirmed by the wrong person")
	e.mustConfirm(au, end)
	e.appoint(au, forManager())
}
