package auditor_test

// F6.2 (FR-AUD-11, SDS §3.6 checks 4 to 6): the Auditor checks the signer, the
// action, the state and the time before it stores a block. Every decision is made
// from the Auditor's own blocks: these tests give it no main database and no file.
//
// Interface assumed:
//
//	auditor.New(conn, key, now, roots *x509.CertPool) *Auditor
//	  Revocation lists are read from the table revocation_lists of the Auditor's own database.
//	(*Auditor).Receive(ctx, envelope, mainClock time.Time) (ledger.Receipt, error)
//	  mainClock is the main server's clock as sent with the request; zero means none was sent.
//	auditor.Refusal{Check int, ...}: returned (errors.As, *Refusal) when check 1 to 5 fails;
//	  errors.Is(err, ErrRefused) stays true. Nothing is stored.
//	Check 6 failing: the block is stored and the receipt has Late true.
//
// Not tested here: check 7 (holds reach the Auditor with F6.11), and what follows a
// refusal (whole-ledger hold, alert, full check: F6.4, F6.11, F6.16).

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const caseA = "318/2026"

// refusedAs sends a block that must be refused by one of the checks named, and
// checks that nothing was stored.
func (e env) refusedAs(t *testing.T, b ledger.Block, checks ...int) {
	t.Helper()
	refusedBy(t, e, e.a, b, checks...)
}

func refusedBy(t *testing.T, e env, a *auditor.Auditor, b ledger.Block, checks ...int) {
	t.Helper()
	before := dump(t, e.admin)
	_, err := a.Receive(context.Background(), b.Envelope, e.clock.T)
	if !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("Receive = %v, want ErrRefused", err)
	}
	var r *auditor.Refusal
	if !errors.As(err, &r) {
		t.Fatalf("Receive = %v (%T), want an *auditor.Refusal that names the check", err, err)
	}
	if !slices.Contains(checks, r.Check) {
		t.Fatalf("refused by check %d (%v), want one of %v", r.Check, err, checks)
	}
	if after := dump(t, e.admin); !reflect.DeepEqual(before, after) {
		t.Fatal("a refused block changed the Auditor database")
	}
}

// deliver sends the block with the Auditor's clock at now and the main server's at
// main, and checks that it is stored with a receipt that is late or not.
func (e env) deliver(t *testing.T, b ledger.Block, now, main time.Time, late bool) {
	t.Helper()
	e.clock.T = now
	r, err := e.a.Receive(context.Background(), b.Envelope, main)
	if err != nil {
		t.Fatalf("Receive block %d: %v (a failed time check stores the block)", b.N, err)
	}
	if r.Late != late {
		t.Errorf("block %d: late = %v, want %v", b.N, r.Late, late)
	}
	if err := r.Verify(e.key.Public()); err != nil {
		t.Fatalf("receipt %d: %v", b.N, err)
	}
	var stored bool
	if err := e.admin.QueryRow(`SELECT late FROM receipts WHERE n = $1`, b.N).Scan(&stored); err != nil {
		t.Fatalf("block %d has no stored receipt: %v", b.N, err)
	}
	if stored != r.Late {
		t.Errorf("block %d: stored late = %v, answered %v", b.N, stored, r.Late)
	}
}

// as is the officer under another role, with the same certificate.
func as(a audittest.Actor, role audittest.Actor) audittest.Actor {
	a.Role = role.Role
	return a
}

// The whole life of a case, with two users added on the way and one change of IO.
// The Auditor holds none of the files the blocks name: that a named file exists is
// the file check's work (SDS §5.4), not check 5.
func TestReceive_AcceptsEveryHonestStepOfACase_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.AddUser(audittest.IO2)
	c.Case(caseA, audittest.Released)
	e.load(t, c)

	person := map[string]any{"name": "A. Khan"}
	photo := func(h string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": h} }
	c.Push(c.Session(audittest.IO, caseA, "report.downloaded", audittest.ReleaseData()))
	c.Push(c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "Report received."}))
	c.Push(c.DSC(audittest.LM, caseA, "case.io_changed", map[string]any{"new_io": audittest.IO2.ID, "reason": "Transferred"}, audittest.IO2))
	c.Push(c.DSC(audittest.AN, caseA, "items.resealed", map[string]any{"items": []any{"M-1"}, "reseals": []any{map[string]any{
		"mark": "M-1", "new_seal_no": "S-2001", "seal_impression": photo(audittest.PhotoABCDBC),
		"condition_resealed": audittest.Condition(audittest.PhotoABC)}}}))
	c.Push(c.DSC(audittest.LM, caseA, "item.kept", map[string]any{"items": []any{"M-2"},
		"reasons": []any{map[string]any{"mark": "M-2", "reason": "Appeal pending"}}}))
	c.Push(c.DSC(audittest.IO2, caseA, "items.returned", map[string]any{"items": []any{"M-1"}, "handed_over_by": person,
		"returns": []any{map[string]any{"mark": "M-1", "seal_no": "S-2001"}}}))
	e.load(t, c)
	if got := count(t, e.admin, "receipts"); got != len(c.Blocks) {
		t.Fatalf("%d receipts for %d blocks", got, len(c.Blocks))
	}
}

// Checks 4 and 5 against one submitted case. Every block here is otherwise the
// honest next block, so only the thing named is wrong.
func TestReceive_RefusesWrongSignerOrActionAndStoresNothing_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.AddUser(audittest.IO2)
	c.Case(caseA, audittest.Assigned) // also adds TL, AN and AN2
	c.Case("9/2026", audittest.Registered)
	e.load(t, c)

	const other = "9/2026" // submitted: the Lab Manager may accept it
	accept := func() ledger.Signed { return c.DSC(audittest.LM, other, "case.accepted", audittest.AcceptData()) }
	signedOtherwise := func(change func(s *ledger.Signed)) ledger.Signed {
		s := accept()
		change(&s)
		return s
	}
	stranger := audittest.Actor{ID: "u-nobody", Role: audittest.LM.Role, Cert: 90}
	foreign := audittest.NewPKI(t)
	comment := map[string]any{"text": "n"}

	for name, v := range map[string]struct {
		s      func() ledger.Signed
		checks []int
	}{
		// check 4: the signature, and who held which role and certificate
		"signature over other bytes": {func() ledger.Signed {
			return signedOtherwise(func(s *ledger.Signed) { s.Signatures = accept().Signatures })
		}, []int{4}},
		"another officer's certificate": {func() ledger.Signed {
			return signedOtherwise(func(s *ledger.Signed) {
				s.Signatures = []ledger.Signature{e.pki.Sign(audittest.TL.Cert, audittest.LM.ID, s.Content)}
			})
		}, []int{4}},
		"certificate from another root": {func() ledger.Signed {
			return signedOtherwise(func(s *ledger.Signed) {
				s.Signatures = []ledger.Signature{foreign.Sign(audittest.LM.Cert, audittest.LM.ID, s.Content)}
			})
		}, []int{4}},
		"role the signer does not hold": {func() ledger.Signed {
			return c.DSC(as(audittest.TL, audittest.LM), other, "case.accepted", audittest.AcceptData())
		}, []int{4}},
		"signer who is not a user": {func() ledger.Signed {
			return c.DSC(stranger, other, "case.accepted", audittest.AcceptData())
		}, []int{4}},
		"signature by someone else than the actor": {func() ledger.Signed {
			return signedOtherwise(func(s *ledger.Signed) {
				s.Signatures = []ledger.Signature{e.pki.Sign(audittest.TL.Cert, audittest.TL.ID, s.Content)}
			})
		}, []int{4, 5}},
		"two signatures where one is needed": {func() ledger.Signed {
			return c.DSC(audittest.LM, other, "case.accepted", audittest.AcceptData(), audittest.TL)
		}, []int{4, 5}},
		"DSC action sent as a session block": {func() ledger.Signed {
			return c.Session(audittest.LM, other, "case.accepted", audittest.AcceptData())
		}, []int{4}},
		"session action sent as a signed block": {func() ledger.Signed {
			return c.DSC(audittest.IO, other, "comment.added", comment)
		}, []int{4, 5}},
		// check 5: role, case and state
		"role that may not accept": {func() ledger.Signed {
			return c.DSC(audittest.TL, other, "case.accepted", audittest.AcceptData())
		}, []int{5}},
		"step out of order": {func() ledger.Signed {
			return c.DSC(audittest.LM, caseA, "report.released", audittest.ReleaseData())
		}, []int{5}},
		"action that does not exist": {func() ledger.Signed {
			return c.DSC(audittest.LM, other, "evidence.add", comment)
		}, []int{5}},
		"case that was never registered": {func() ledger.Signed {
			return c.Session(audittest.IO, "999/2026", "comment.added", comment)
		}, []int{5}},
		"comment by an IO of another case": {func() ledger.Signed {
			return c.Session(audittest.IO2, other, "comment.added", comment)
		}, []int{5}},
		"analyst who is not the item's": {func() ledger.Signed {
			return c.DSC(audittest.AN2, caseA, "items.received", map[string]any{"items": []any{"M-1"},
				"handed_over_by": map[string]any{"name": "A. Khan"},
				"receipts": []any{map[string]any{"mark": "M-1",
					"seal": map[string]any{"intact": true, "seen": "S-1001", "registered": "S-1001"}}}})
		}, []int{5}},
		"case registered twice": {func() ledger.Signed {
			return c.DSC(audittest.IO, other, "case.registered", audittest.RegData())
		}, []int{5}},
		"registration by an analyst": {func() ledger.Signed {
			return c.DSC(audittest.AN, "77/2026", "case.registered", audittest.RegData())
		}, []int{5}},
		"registration by an analyst claiming to be an IO": {func() ledger.Signed {
			return c.DSC(as(audittest.AN, audittest.IO), "77/2026", "case.registered", audittest.RegData())
		}, []int{4}},
		"registration with another officer's certificate": {func() ledger.Signed {
			s := c.DSC(audittest.IO, "77/2026", "case.registered", audittest.RegData())
			s.Signatures = []ledger.Signature{e.pki.Sign(audittest.IO2.Cert, audittest.IO.ID, s.Content)}
			return s
		}, []int{4}},
	} {
		t.Run(name, func(t *testing.T) { e.refusedAs(t, c.Make(v.s()), v.checks...) })
	}
	// Nothing above left a trace: the honest blocks are still the next ones. The
	// first names a revocation list the Auditor does not hold: stored, late (D-43).
	unknown := signedOtherwise(func(s *ledger.Signed) { s.Signatures[0].CRLs = []string{audittest.FileSHA} })
	e.deliver(t, c.Push(unknown), e.clock.T, e.clock.T, true)
	c.Push(c.DSC(audittest.IO, "77/2026", "case.registered", audittest.RegData()))
	e.load(t, c)
}

// A block changed after it was signed fails check 4 even with a fresh code and number.
func TestReceive_RefusesContentChangedAfterSigning_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	s := c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData())
	s.Content = bytes.Replace(s.Content, []byte("Cheating by personation"), []byte("Cheating by persuasion"), 1)
	e.refusedAs(t, c.Make(s), 4)
}

func TestReceive_RefusesSessionBlockWithoutSignInNumber_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Add(caseA)
	e.load(t, c)
	good := c.Make(c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "n"}))
	for name, to := range map[string]string{"zero": `"session":{"no":0}`, "empty": `"session":{}`} {
		bad := bytes.Replace(good.Envelope, []byte(`"session":{"no":7}`), []byte(to), 1)
		if bytes.Equal(bad, good.Envelope) {
			t.Fatal("test did not change the envelope")
		}
		t.Run(name, func(t *testing.T) { e.refused(t, bad) })
	}
	e.receive(t, good)
}

// FR-WF-11 and FR-AUD-11: one person does not sign two steps of a case, even after
// a change of role. The change of role is known to the Auditor from its own blocks.
func TestReceive_OnePersonDoesNotSignTwoSteps_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.FinalReview)
	c.Case("9/2026", audittest.Registered)
	promotedTL, promotedIO := as(audittest.TL, audittest.LM), as(audittest.IO, audittest.LM)
	c.Confirm(audittest.AU, c.Propose(audittest.SA, promotedTL, "Team Lead", true))
	c.Confirm(audittest.AU, c.Propose(audittest.SA, promotedIO, "IO", true))
	e.load(t, c)

	// The technical reviewer may not release; the author may not accept.
	e.refusedAs(t, c.Make(c.DSC(promotedTL, caseA, "report.released", audittest.ReleaseData())), 5)
	e.refusedAs(t, c.Make(c.DSC(promotedIO, "9/2026", "case.accepted", audittest.AcceptData())), 5)
	// The old role is gone.
	e.refusedAs(t, c.Make(c.DSC(audittest.IO, "77/2026", "case.registered", audittest.RegData())), 4)

	c.Push(c.DSC(audittest.LM, caseA, "report.released", audittest.ReleaseData()))
	c.Push(c.DSC(audittest.LM, "9/2026", "case.accepted", audittest.AcceptData()))
	e.load(t, c)
}

// case.io_changed needs the Lab Manager and the new IO, and nobody else.
func TestReceive_NeedsExactlyTheSignersOfAJointAction_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.AddUser(audittest.IO2)
	c.Case(caseA, audittest.Accepted)
	e.load(t, c)
	data := map[string]any{"new_io": audittest.IO2.ID, "reason": "Transferred"}
	change := func(more ...audittest.Actor) ledger.Block {
		return c.Make(c.DSC(audittest.LM, caseA, "case.io_changed", data, more...))
	}
	e.refusedAs(t, change(), 4, 5)
	e.refusedAs(t, change(audittest.LM), 4, 5)
	e.refusedAs(t, change(audittest.IO), 4, 5)
	wrongCert := audittest.IO2
	wrongCert.Cert = audittest.IO.Cert
	e.refusedAs(t, change(wrongCert), 4)

	c.Push(c.DSC(audittest.LM, caseA, "case.io_changed", data, audittest.IO2))
	e.load(t, c)
	// The old IO has lost the case.
	e.refusedAs(t, c.Make(c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "n"})), 5)
	c.Push(c.Session(audittest.IO2, caseA, "comment.added", map[string]any{"text": "n"}))
	e.load(t, c)
}

// A signature held back: signed before the last block of the case was saved.
func TestReceive_RefusesActionSignedBeforeTheLastStep_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.Registered)
	e.load(t, c)
	c.At = audittest.Time.Add(-time.Minute)
	held := c.DSC(audittest.LM, caseA, "case.accepted", audittest.AcceptData())
	c.At = audittest.Time
	e.refusedAs(t, c.Make(held), 5)
}

// The first blocks and the two-person rule for users (FR-ADM-04, SDS §12).
func TestReceive_RefusesWrongFirstUserBlocks_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := audittest.EmptyChain(t, e.pki)
	foreign := audittest.EmptyChain(t, audittest.NewPKI(t))
	e.refusedAs(t, foreign.Make(foreign.DSC(audittest.SA, "", "user.proposed", foreign.UserData(audittest.SA, "SA", true))), 4)
	e.refusedAs(t, c.Make(c.Confirmation(audittest.LM, audittest.FileSHA[:32])), 4, 5)
	e.refusedAs(t, c.Make(c.DSC(audittest.SA, "", "user.proposed", c.UserData(audittest.IO, "IO", true))), 4, 5)
	// No case can be registered before there are users.
	e.refusedAs(t, c.Make(c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData())), 4, 5)
	p := c.Propose(audittest.SA, audittest.SA, "Super Admin", true)
	e.load(t, c)
	e.refusedAs(t, c.Make(c.Confirmation(audittest.SA, p)), 5) // the proposer
}

func TestReceive_RefusesUserChangeThatBreaksTheTwoPersonRule_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	p := c.Propose(audittest.SA, audittest.TL, "Team Lead", true)
	e.load(t, c)

	e.refusedAs(t, c.Make(c.Confirmation(audittest.SA, p)), 5) // the proposer confirms
	e.refusedAs(t, c.Make(c.Confirmation(audittest.IO, p)), 5) // a role that may not
	e.refusedAs(t, c.Make(c.DSC(audittest.LM, "", "user.proposed", c.UserData(audittest.AN, "An", true))), 5)
	bad := c.Confirmation(audittest.LM, p)
	bad.Signatures = []ledger.Signature{e.pki.Sign(audittest.IO.Cert, audittest.LM.ID, bad.Content)}
	e.refusedAs(t, c.Make(bad), 4)
	session := c.Confirmation(audittest.LM, p)
	session.Signatures, session.Session = nil, 7
	e.refusedAs(t, c.Make(session), 4, 5)

	c.Confirm(audittest.LM, p)
	e.load(t, c)
}

// ---------- check 6: time ----------

// A signed (DSC) block. Every one is stored; only the late mark differs.
func TestReceive_MarksSignedBlockLateOutsideTheTimeLimits_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	const s, m = time.Second, time.Minute
	none := time.Duration(1<<62 - 1)
	// saved and main are offsets from the Auditor's clock, signed from saved_at.
	// The Auditor's clock reads half a second past the whole second.
	for i, v := range []struct {
		name                string
		saved, main, signed time.Duration
		late                bool
	}{
		{"on time", 0, 0, 0, false},
		{"saved 59 s before", -59 * s, 0, 0, false},
		{"saved 62 s before", -62 * s, 0, 0, true},
		{"saved 59 s after", 59 * s, 0, 0, false},
		{"saved 62 s after", 62 * s, 0, 0, true},
		{"main clock 59 s behind", 0, -59 * s, 0, false},
		{"main clock 62 s behind", 0, -62 * s, 0, true},
		{"main clock 62 s ahead", 0, 62 * s, 0, true},
		{"main clock not sent", 0, none, 0, true},
		{"signed 11 min before saving", 0, 0, -11 * m, false},
		{"signed over 11 min before saving", 0, 0, -11*m - s, true},
		{"signed 60 s after saving", 0, 0, 60 * s, false},
		{"signed over 11 min after saving", 0, 0, 11*m + s, true},
		{"queued for two hours", -2 * time.Hour, 0, 0, true},
	} {
		now := audittest.Time.Add(time.Duration(i+1) * 3 * time.Hour)
		c.At = now.Add(v.saved + v.signed)
		a := audittest.Actor{ID: "u-t" + string(rune('a'+i)), Role: audittest.AN.Role, Cert: byte(150 + i)}
		signed := c.DSC(audittest.SA, "", "user.proposed", c.UserData(a, a.ID, true))
		c.At = now.Add(v.saved)
		main := now.Add(v.main)
		if v.main == none {
			main = time.Time{}
		}
		t.Log(v.name)
		e.deliver(t, c.Push(signed), now, main, v.late)
	}
}

// Check 6 also covers case actions: the block is stored and the case moves on.
func TestReceive_StoresLateCaseStepAndKeepsItsReceipt_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)

	// A registration signed 12 minutes before it was saved.
	now := audittest.Time.Add(time.Hour)
	c.At = now.Add(-12 * time.Minute)
	old := c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData())
	c.At = now
	b := c.Push(old)
	e.deliver(t, b, now, now, true)

	// Sent again when the clocks are right, it gets the same late receipt.
	e.clock.T = now.Add(time.Hour)
	r, err := e.a.Receive(context.Background(), b.Envelope, e.clock.T)
	if err != nil || !r.Late || !r.Time.Equal(now) {
		t.Fatalf("resent block: receipt %+v, err %v; want the first, late receipt", r, err)
	}

	// The late step counts: the case is submitted, so it can be accepted.
	now = now.Add(2 * time.Hour)
	c.At = now.Add(12 * time.Minute)
	ahead := c.DSC(audittest.LM, caseA, "case.accepted", audittest.AcceptData())
	c.At = now
	e.deliver(t, c.Push(ahead), now, now, true)
}

// ioComment is a session block of the case's IO.
func ioComment(c *audittest.Chain) ledger.Signed {
	return c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "n"})
}

// A session block is timed against two receipts, with the 60 seconds allowed for
// the clocks on both sides (FR-AUD-11): saved_at may be up to 60 s before the
// receipt of the block before it and up to 60 s after its own receipt.
func TestReceive_TimesSessionBlockBetweenTwoReceipts_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Add(caseA)
	e.load(t, c)
	at := func(d time.Duration) time.Time { return audittest.Time.Add(d) }
	const s, h = time.Second, time.Hour
	// send adds a comment saved at saved, received when both clocks read received.
	send := func(saved, received time.Duration, late bool) {
		t.Helper()
		c.At = at(saved)
		b := c.Push(ioComment(c))
		t.Logf("block %d: saved %v, received %v", b.N, saved, received)
		e.deliver(t, b, at(received), at(received), late)
	}

	// A busy day: the second is saved before the receipt of the first is signed.
	send(0, 2*s, false)
	send(1*s, 3*s, false)
	// The main server's clock a few seconds ahead of the Auditor's.
	send(8*s, 5*s, false)

	// 60 s before the receipt of the block before it: in time. 61 s: late.
	// Each pair starts with a block that sets that receipt.
	send(1*h, 1*h+600*s, false)
	send(1*h+540*s, 1*h+600*s, false)
	send(2*h, 2*h+600*s, false)
	send(2*h+539*s, 2*h+600*s, true)

	// 60 s after its own receipt: in time. 61 s: late.
	send(3*h+60*s, 3*h, false)
	send(4*h+61*s, 4*h, true)

	// Two queued during an outage, received two hours later. The first is on
	// time. The second is more than 60 s before the receipt of the first, so it
	// is stored and marked late: late is true of it.
	send(5*h, 7*h, false)
	send(5*h+2*s, 7*h, true)

	// The main server's clock is checked for a session block too.
	c.At = at(8 * h)
	e.deliver(t, c.Push(ioComment(c)), at(8*h), at(8*h+62*s), true)
}

// ---------- the 11 minutes between signing and saving, against the other checks ----------

// A signed time out by more than 11 minutes is check 6 only when nothing else is
// wrong: the block is still refused for its signature (check 4), and for being
// signed before the last step of its case (check 5).
func TestReceive_OldSignedTimeDoesNotHideOtherFailures_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case("9/2026", audittest.Registered)
	e.load(t, c)
	now := audittest.Time
	signedAt := func(offset time.Duration, a audittest.Actor, ref, action string, data map[string]any) ledger.Signed {
		c.At = now.Add(offset)
		s := c.DSC(a, ref, action, data)
		c.At = now
		return s
	}
	forge := func(s ledger.Signed, cert byte, by string) ledger.Signed {
		s.Signatures = []ledger.Signature{e.pki.Sign(cert, by, s.Content)}
		return s
	}

	// Signed 12 minutes ahead, so not before the last step; wrong certificate.
	reg := signedAt(12*time.Minute, audittest.IO, caseA, "case.registered", audittest.RegData())
	e.refusedAs(t, c.Make(forge(reg, audittest.LM.Cert, audittest.IO.ID)), 4)
	accept := signedAt(12*time.Minute, audittest.LM, "9/2026", "case.accepted", audittest.AcceptData())
	e.refusedAs(t, c.Make(forge(accept, audittest.IO.Cert, audittest.LM.ID)), 4)

	// Held back: signed 12 minutes ago, before the registration was saved.
	held := signedAt(-12*time.Minute, audittest.LM, "9/2026", "case.accepted", audittest.AcceptData())
	e.refusedAs(t, c.Make(held), 5)
}

// ---------- a revocation list past its next-update date ----------

// staleEnv is an Auditor whose only list is good until 30 s after audittest.Time.
func staleEnv(t *testing.T) (env, *audittest.Chain) {
	t.Helper()
	u, admin := audittest.NewDB(t)
	pki := audittest.NewPKI(t)
	pki.FirstListUntil(audittest.Time.Add(30 * time.Second))
	e := envWith(t, u, admin, dbtest.As(t, u, "cms_auditor"), pki)
	c := e.chain(t)
	e.load(t, c) // the list is good when these are saved
	return e, c
}

// The list is judged as at saved_at, not at receipt.
func TestReceive_ListThatEndsAfterSavingIsOnTime_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e, c := staleEnv(t)
	c.At = audittest.Time.Add(10 * time.Second)
	received := audittest.Time.Add(50 * time.Second)
	e.deliver(t, c.Add(""), received, received, false)
}

// The Auditor holds no list that was valid at saved_at: an honest officer cannot
// help that, so the block is stored and marked late, and the feed goes on. This
// also covers a block that names a newer list, which the main server has and the
// Auditor does not.
func TestReceive_NoValidListAtSavingStoresTheBlockLate_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e, c := staleEnv(t)
	now := audittest.Time.Add(40 * time.Second)
	c.At = now
	e.deliver(t, c.Push(c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData())), now, now, true)
	e.deliver(t, c.Add(""), now, now, true) // a user block

	newer := e.pki.List(audittest.Time.Add(35 * time.Second))
	accept := c.DSC(audittest.LM, caseA, "case.accepted", audittest.AcceptData())
	accept.Signatures[0].CRLs = []string{audittest.ListHash(newer)}
	e.deliver(t, c.Push(accept), now, now, true)
}

// A stale list excuses nothing else.
func TestReceive_StaleListDoesNotHideOtherFailures_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e, c := staleEnv(t)
	sec := func(n int) time.Time { return audittest.Time.Add(time.Duration(n) * time.Second) }
	c.At = sec(40)
	e.clock.T = sec(40)
	bad := c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData())
	bad.Signatures = []ledger.Signature{e.pki.Sign(audittest.LM.Cert, audittest.IO.ID, bad.Content)}
	e.refusedAs(t, c.Make(bad), 4)

	// The newest list held, stale as it is, says the IO was withdrawn before saving.
	audittest.StoreList(t, e.admin, e.pki.ListUntil(sec(25), sec(30), e.pki.Revoked(audittest.IO.Cert, sec(20))))
	e.refusedAs(t, c.Make(c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData())), 4)
}

// ---------- certificates that end or are withdrawn around the signing ----------

// acceptAt registers a case, then has the Lab Manager accept it: saved 10 s after
// the start and received 50 s after it, so no clock limit is passed.
func acceptAt(t *testing.T, e env, c *audittest.Chain, list []byte) ledger.Block {
	t.Helper()
	c.Case(caseA, audittest.Registered)
	e.load(t, c)
	if list != nil {
		audittest.StoreList(t, e.admin, list)
	}
	c.At = audittest.Time.Add(10 * time.Second)
	b := c.Make(c.DSC(audittest.LM, caseA, "case.accepted", audittest.AcceptData()))
	e.clock.T = audittest.Time.Add(50 * time.Second)
	return b
}

// A certificate that expired or was withdrawn between saving and receipt is check
// 6 (late), not check 4. One that had ended when the block was saved is check 4.
func TestReceive_CertificateEndedBeforeOrAfterSaving_FR_AUD_11(t *testing.T) {
	t.Parallel()
	sec := func(n int) time.Time { return audittest.Time.Add(time.Duration(n) * time.Second) }
	for name, v := range map[string]struct {
		expires time.Time
		list    func(p *audittest.PKI) []byte
		refused bool
		late    bool
	}{
		"expired between saving and receipt": {expires: sec(30), late: true},
		"expired before saving":              {expires: sec(5), refused: true},
		"expires after receipt":              {expires: sec(600)},
		"withdrawn between saving and receipt": {list: func(p *audittest.PKI) []byte {
			return p.List(sec(40), p.Revoked(audittest.LM.Cert, sec(30)))
		}, late: true},
		"withdrawn before saving, list issued before": {list: func(p *audittest.PKI) []byte {
			return p.List(sec(8), p.Revoked(audittest.LM.Cert, sec(5)))
		}, refused: true},
		"withdrawn before saving, list issued after": {list: func(p *audittest.PKI) []byte {
			return p.List(sec(40), p.Revoked(audittest.LM.Cert, sec(5)))
		}, refused: true},
		"another certificate withdrawn": {list: func(p *audittest.PKI) []byte {
			return p.List(sec(40), p.Revoked(audittest.IO2.Cert, sec(5)))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			if !v.expires.IsZero() {
				e.pki.Issue(audittest.LM.Cert, v.expires)
			}
			c := e.chain(t)
			var list []byte
			if v.list != nil {
				list = v.list(e.pki)
			}
			b := acceptAt(t, e, c, list)
			if v.refused {
				e.refusedAs(t, b, 4)
				return
			}
			e.deliver(t, b, e.clock.T, e.clock.T, v.late)
		})
	}
}

// The roots are the Auditor's own: under other roots not even the first block passes.
func TestReceive_TrustsOnlyItsOwnRoots_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.a = auditor.New(e.svc, e.key, e.clock.Now, x509.NewCertPool())
	e.refusedAs(t, c.Blocks[0], 4)
}

// ---------- the user history the Auditor keeps ----------

// deactivateIO adds the proposal that switches the IO off and returns the
// confirmation, not yet added. The case has one registered block.
func deactivateIO(t *testing.T, e env, c *audittest.Chain) ledger.Signed {
	t.Helper()
	p := c.Propose(audittest.SA, audittest.IO, "IO", false)
	e.load(t, c)
	return c.Confirmation(audittest.LM, p)
}

func TestReceive_RefusedUserBlockLeavesNoTrace_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Add(caseA)
	confirm := deactivateIO(t, e, c)
	bad := confirm
	bad.Signatures = []ledger.Signature{e.pki.Sign(audittest.IO.Cert, audittest.LM.ID, bad.Content)}
	e.refusedAs(t, c.Make(bad), 4)

	c.Push(ioComment(c)) // the IO is still active
	e.load(t, c)
	c.Push(confirm)
	e.load(t, c)
	e.refusedAs(t, c.Make(ioComment(c)), 4)
}

func TestReceive_RolledBackUserBlockLeavesNoTrace_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Add(caseA)
	confirm := c.Make(deactivateIO(t, e, c))
	// The transaction fails at COMMIT, after every check and every insert.
	for _, q := range []string{
		`CREATE FUNCTION fail_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'no space'; END $$`,
		`CREATE CONSTRAINT TRIGGER fail_commit AFTER INSERT ON receipts DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW EXECUTE FUNCTION fail_commit()`,
	} {
		if _, err := e.admin.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.a.Receive(context.Background(), confirm.Envelope, e.clock.T)
	if err == nil || errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("Receive = %v, want a storage fault", err)
	}
	if _, err := e.admin.Exec(`DROP TRIGGER fail_commit ON receipts`); err != nil {
		t.Fatal(err)
	}
	c.Push(ioComment(c)) // takes the number the lost block had; the IO is still active
	e.load(t, c)
}

// A restarted Auditor, and a second one on the same database, decide from what is
// stored now, not from what they read earlier.
func TestReceive_SecondProcessDoesNotActOnStaleUsers_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	second := e.restart(dbtest.As(t, e.url, "cms_auditor")) // started on the empty database
	receive := func(a *auditor.Auditor, b ledger.Block) {
		t.Helper()
		if _, err := a.Receive(context.Background(), b.Envelope, e.clock.T); err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
	c := e.chain(t)
	e.load(t, c)
	receive(second, c.Add(caseA)) // it learns of users it did not receive
	receive(second, c.Add(caseA))

	confirm := deactivateIO(t, e, c)
	c.Push(confirm)
	e.load(t, c) // the first switches the IO off
	refusedBy(t, e, second, c.Make(ioComment(c)), 4)

	c.AddUser(audittest.IO2)
	e.load(t, c)
	receive(second, c.Push(c.DSC(audittest.IO2, "9/2026", "case.registered", audittest.RegData())))

	restarted := e.restart(e.svc)
	refusedBy(t, e, restarted, c.Make(ioComment(c)), 4)
	receive(restarted, c.Push(c.DSC(audittest.IO2, "10/2026", "case.registered", audittest.RegData())))
}
