package auditor_test

// Q28 (d) (FR-AUTH-06, FR-LED-05, FR-AUD-11): the Auditor judges the correction of an acting officer's acceptance by
// the Lab Manager as the main server does.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestReceive_TheLabManagerCorrectsAnActingAcceptanceOnlyAfterTheDates_FR_AUTH_06_FR_LED_05(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.Registered)
	c.AddUser(audittest.TL2)
	from, until := audittest.Time.Add(24*time.Hour), audittest.Time.Add(48*time.Hour)
	c.Appoint(audittest.AU, audittest.TL2, audittest.LM, from, until)
	c.At = from.Add(time.Hour)
	data := audittest.AcceptData()
	data["checks"].(map[string]any)["notes"] = "Box dented"
	accept := c.Push(c.Acting(audittest.TL2, audittest.LM, caseA, "case.accepted", data))
	e.clock.T = c.At
	e.load(t, c)

	fix := func() ledger.Signed {
		return c.DSC(audittest.LM, caseA, "record.corrected", map[string]any{"block": accept.N, "reason": "Typing mistake",
			"changes": []any{map[string]any{"field": "notes", "value": "Box torn"}}})
	}
	e.refusedAs(t, c.Make(fix()), 4, 5)
	c.At, e.clock.T = until, until
	c.Push(fix())
	e.load(t, c)
}
