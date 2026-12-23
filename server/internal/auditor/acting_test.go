package auditor_test

// F10.1 (FR-AUTH-06, FR-AUD-11): the Auditor judges an appointment by the rules for it, and an acting block by
// the appointment in force at the time of saving, from its own blocks only.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestReceive_AcceptsAnActingStepOnlyInItsDates_FR_AUTH_06_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.FinalReview)
	c.AddUser(audittest.TL2)
	from, until := audittest.Time.Add(24*time.Hour), audittest.Time.Add(48*time.Hour)
	c.Appoint(audittest.AU, audittest.TL2, audittest.LM, from, until)
	e.load(t, c)

	release := func(a audittest.Actor) ledger.Signed {
		return c.Acting(a, audittest.LM, caseA, "report.released", audittest.ReleaseData())
	}
	refuse := func(at time.Time, s func() ledger.Signed, why string, checks ...int) {
		t.Helper()
		c.At, e.clock.T = at, at
		t.Log(why)
		e.refusedAs(t, c.Make(s()), checks...)
	}
	inside := from.Add(time.Hour)
	refuse(from.Add(-time.Second), func() ledger.Signed { return release(audittest.TL2) }, "before the start", 4, 5)
	refuse(until, func() ledger.Signed { return release(audittest.TL2) }, "at the end", 4, 5)
	refuse(inside, func() ledger.Signed { return release(audittest.TL) }, "without an appointment", 4, 5)
	refuse(inside, func() ledger.Signed {
		return c.DSC(as(audittest.TL2, audittest.LM), caseA, "report.released", audittest.ReleaseData())
	}, `the role without "for"`, 4)

	c.At = inside
	c.Push(release(audittest.TL2))
	e.load(t, c)
}

func TestReceive_RefusesAnAppointmentThatBreaksTheRules_FR_AUTH_06_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.Assigned)
	e.load(t, c)
	from, until := audittest.Time.Add(24*time.Hour), audittest.Time.Add(48*time.Hour)
	data := map[string]any{"user_id": audittest.TL.ID, "for": audittest.LM.ID, "role": "lab_manager",
		"from": from.Format(time.RFC3339), "until": until.Format(time.RFC3339)}
	// Signed by the person acted for, not by the Super Admin.
	e.refusedAs(t, c.Make(c.DSC(audittest.LM, "", "acting.proposed", data)), 4, 5)
	p := c.DSC(audittest.SA, "", "acting.proposed", data)
	c.Push(p)
	e.load(t, c)
	// A Lab Manager does not confirm a stand-in for his or her own post.
	e.refusedAs(t, c.Make(c.Confirmation(audittest.LM, contentID(t, p.Content))), 4, 5)
	c.Confirm(audittest.AU, contentID(t, p.Content))
	e.load(t, c)
}
