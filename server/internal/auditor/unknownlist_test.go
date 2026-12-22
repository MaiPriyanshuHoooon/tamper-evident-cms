package auditor_test

// D-43 (second security audit of M4, T1): the two servers receive a new list of
// cancelled DSCs at different moments. A block that names a list the Auditor does
// not hold is stored and marked late, or the whole feed would wait behind it.
// Every other check still runs, with the newest list the Auditor does hold.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// notHeld is the name of a genuine newer list that only the main server has.
func (e env) notHeld() string {
	return audittest.ListHash(e.pki.List(audittest.Time))
}

// naming makes every signature of s name the lists given.
func naming(s ledger.Signed, names ...string) ledger.Signed {
	for i := range s.Signatures {
		s.Signatures[i].CRLs = names
	}
	return s
}

func TestReceive_BlockNamingAListNotHeldIsStoredLate_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.AddUser(audittest.IO2)
	c.Case(caseA, audittest.Accepted)
	e.load(t, c)
	held, newer := audittest.ListHash(e.pki.CRL), e.notHeld()
	now := audittest.Time
	late := func(s ledger.Signed) {
		t.Helper()
		e.deliver(t, c.Push(s), now, now, true)
	}

	// A registration, which has checks of its own, and an acceptance.
	late(naming(c.DSC(audittest.IO, "9/2026", "case.registered", audittest.RegData()), newer))
	late(naming(c.DSC(audittest.LM, "9/2026", "case.accepted", audittest.AcceptData()), newer))
	// The held list named beside the one not held.
	late(naming(c.DSC(audittest.IO, "10/2026", "case.registered", audittest.RegData()), held, newer))
	// One of two signatures names it.
	joint := c.DSC(audittest.LM, caseA, "case.io_changed",
		map[string]any{"new_io": audittest.IO2.ID, "reason": "Transferred"}, audittest.IO2)
	joint.Signatures[1].CRLs = []string{newer}
	late(joint)
	// User blocks: a proposal and its confirmation.
	a := audittest.Actor{ID: "u-new", Role: audittest.AN.Role, Cert: 120}
	p := naming(c.DSC(audittest.SA, "", "user.proposed", c.UserData(a, "New Analyst", true)), newer)
	late(p)
	late(naming(c.Confirmation(audittest.LM, contentID(t, p.Content)), newer))

	// The feed goes on: a later block that names the held list is on time.
	e.deliver(t, c.Push(c.Session(audittest.IO2, caseA, "comment.added", map[string]any{"text": "n"})), now, now, false)
}

// Only the missing list is excused.
func TestReceive_ListNotHeldHidesNoOtherFailure_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.AddUser(audittest.IO2)
	c.Case(caseA, audittest.Accepted)
	c.Case("9/2026", audittest.Registered)
	e.load(t, c)
	newer := e.notHeld()
	foreign := audittest.NewPKI(t)
	const other = "9/2026"
	accept := func() ledger.Signed { return c.DSC(audittest.LM, other, "case.accepted", audittest.AcceptData()) }
	signedBy := func(p *audittest.PKI, cert byte, by string) ledger.Signed {
		s := accept()
		s.Signatures = []ledger.Signature{p.Sign(cert, by, s.Content)}
		return s
	}
	wrongSecond := c.DSC(audittest.LM, caseA, "case.io_changed",
		map[string]any{"new_io": audittest.IO2.ID, "reason": "Transferred"}, audittest.IO2)
	wrongSecond.Signatures[0].CRLs = []string{newer}
	wrongSecond.Signatures[1] = e.pki.Sign(audittest.IO.Cert, audittest.IO2.ID, wrongSecond.Content)

	for name, v := range map[string]struct {
		s     ledger.Signed
		check int
	}{
		"signature over other bytes": {func() ledger.Signed {
			s := accept()
			s.Signatures = accept().Signatures
			return naming(s, newer)
		}(), 4},
		"another officer's certificate":  {naming(signedBy(e.pki, audittest.TL.Cert, audittest.LM.ID), newer), 4},
		"certificate from another root":  {naming(signedBy(foreign, audittest.LM.Cert, audittest.LM.ID), newer), 4},
		"role the signer does not hold":  {naming(c.DSC(as(audittest.TL, audittest.LM), other, "case.accepted", audittest.AcceptData()), newer), 4},
		"role that may not accept":       {naming(c.DSC(audittest.IO, other, "case.accepted", audittest.AcceptData()), newer), 5},
		"step out of order":              {naming(c.DSC(audittest.LM, other, "report.released", audittest.ReleaseData()), newer), 5},
		"name that is not a fingerprint": {naming(accept(), "no-such-list"), 4},
		"second signature wrong":         {wrongSecond, 4},
	} {
		t.Run(name, func(t *testing.T) { e.refusedAs(t, c.Make(v.s), v.check) })
	}
}

// The newest list the Auditor does hold still counts.
func TestReceive_ListNotHeldDoesNotHideAWithdrawnCertificate_FR_SIG_02(t *testing.T) {
	t.Parallel()
	for name, issued := range map[string]time.Duration{"list issued before saving": -30 * time.Minute, "list issued after saving": 30 * time.Second} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			c := e.chain(t)
			c.Case(caseA, audittest.Registered)
			e.load(t, c)
			audittest.StoreList(t, e.admin, e.pki.List(audittest.Time.Add(issued), e.pki.Revoked(audittest.LM.Cert, audittest.Time.Add(-40*time.Minute))))
			e.refusedAs(t, c.Make(naming(c.DSC(audittest.LM, caseA, "case.accepted", audittest.AcceptData()), e.notHeld())), 4)
		})
	}
}
