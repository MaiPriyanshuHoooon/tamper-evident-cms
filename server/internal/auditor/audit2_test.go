package auditor_test

// Second security audit of M4 (T2, T10, T11; D-43) as the Auditor sees it.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// A signed time more than 60 seconds after saving is a failed time check: stored, late.
func TestReceive_MarksActionSignedMoreThanAMinuteAheadLate_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	now := audittest.Time
	ahead := func(d time.Duration, a audittest.Actor, ref, action string, data map[string]any, late bool) {
		t.Helper()
		c.At = now.Add(d)
		s := c.DSC(a, ref, action, data)
		c.At = now
		t.Logf("%s signed %v ahead", action, d)
		e.deliver(t, c.Push(s), now, now, late)
	}
	const s, m = time.Second, time.Minute

	ahead(60*s, audittest.IO, caseA, "case.registered", audittest.RegData(), false)
	ahead(61*s, audittest.IO, "9/2026", "case.registered", audittest.RegData(), true)
	ahead(61*s, audittest.LM, caseA, "case.accepted", audittest.AcceptData(), true)
	ahead(11*m, audittest.LM, "9/2026", "case.accepted", audittest.AcceptData(), true)
	a := audittest.Actor{ID: "u-new", Role: audittest.AN.Role, Cert: 120}
	ahead(61*s, audittest.SA, "", "user.proposed", c.UserData(a, "New Analyst", true), true)
}

// The time rule for user blocks does not excuse a wrong signature.
func TestReceive_UserBlockSignedAtTheWrongTimeKeepsItsSignatureCheck_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	a := audittest.Actor{ID: "u-new", Role: audittest.AN.Role, Cert: 120}
	for _, d := range []time.Duration{-12 * time.Minute, 2 * time.Minute} {
		c.At = audittest.Time.Add(d)
		s := c.DSC(audittest.SA, "", "user.proposed", c.UserData(a, "New Analyst", true))
		c.At = audittest.Time
		s.Signatures = []ledger.Signature{e.pki.Sign(audittest.LM.Cert, audittest.SA.ID, s.Content)}
		e.refusedAs(t, c.Make(s), 4)
	}
}

// A case number with a leading zero or an impossible year is refused at registration.
func TestReceive_RefusesImpossibleCaseNumber_FR_CASE_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	for _, ref := range []string{"0318/2026", "318/1999", "318/2027", "318/0000"} {
		t.Run(ref, func(t *testing.T) {
			e.refusedAs(t, c.Make(c.DSC(audittest.IO, ref, "case.registered", audittest.RegData())), 5)
		})
	}
}
