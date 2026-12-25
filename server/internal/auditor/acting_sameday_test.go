package auditor_test

// Q28 (a) (FR-AUTH-06, FR-AUD-11): the Auditor judges an appointment of the same day as the main server does.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestReceive_AnAppointmentOfTheSameDayCountsFromItsConfirmation_FR_AUTH_06_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.FinalReview)
	c.AddUser(audittest.TL2)
	ist := time.FixedZone("IST", 5*3600+1800)
	d := audittest.Time.In(ist)
	today := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, ist)
	before := audittest.Time
	signedBefore := c.Acting(audittest.TL2, audittest.LM, caseA, "report.released", audittest.ReleaseData())
	c.At = before.Add(time.Minute)
	c.Appoint(audittest.AU, audittest.TL2, audittest.LM, today, today.Add(72*time.Hour))
	e.clock.T = c.At
	e.load(t, c)

	c.At = c.At.Add(time.Minute)
	e.clock.T = c.At
	e.refusedAs(t, c.Make(signedBefore), 4, 5)
	c.Push(c.Acting(audittest.TL2, audittest.LM, caseA, "report.released", audittest.ReleaseData()))
	e.load(t, c)
}
