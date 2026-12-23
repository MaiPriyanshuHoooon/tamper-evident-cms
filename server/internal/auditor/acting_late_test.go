package auditor_test

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// The Auditor judges an acting block at the time it was saved, as a rebuild does, also when it reads it after the
// appointment has ended.
func TestReceive_JudgesAnActingBlockByItsOwnTime_FR_AUTH_06_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.FinalReview)
	c.AddUser(audittest.TL2)
	from, until := audittest.Time.Add(24*time.Hour), audittest.Time.Add(48*time.Hour)
	c.Appoint(audittest.AU, audittest.TL2, audittest.LM, from, until)
	c.At = from.Add(time.Hour)
	c.Push(c.Acting(audittest.TL2, audittest.LM, caseA, "report.released", audittest.ReleaseData()))
	e.clock.T = until.Add(72 * time.Hour)
	e.load(t, c)
}
