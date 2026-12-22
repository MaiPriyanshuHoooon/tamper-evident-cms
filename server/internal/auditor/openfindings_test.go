package auditor_test

// Findings N1 and N2 of the check of the M4 fixes (docs/08-reviews/M4-workflow.md; REVIEW.md D-48, D-43).
//
// N1 (SDS §3.6, §5.3): a list of cancelled DSCs that reaches the Auditor after a full check has matched must be
// applied to the blocks already checked. A certificate withdrawn at or before the saving of a block is refused,
// even if the list was issued after the saving.
//
// N2 (SDS §3.6, table of results, "6 fails"): a block stored as late also stores one alert.
//
// The Kind of that alert is "late" (auditor.AlertLate, to be added). Its Differences hold one entry that names the block:
// Table "ledger_blocks", Block n, Case the case of the block.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ---------- N1 ----------

// signedBy is the numbers of the blocks of the chain that carry a signature of the officer.
func signedBy(t *testing.T, c *audittest.Chain, a audittest.Actor) []int64 {
	t.Helper()
	var out []int64
	for _, b := range c.Blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(e.Signatures, func(s ledger.Signature) bool { return s.By == a.ID }) {
			out = append(out, b.N)
		}
	}
	return out
}

// badSignatures is the numbers of the blocks a result names for their signature. Any other difference fails the test.
func badSignatures(t *testing.T, res auditor.Result) []int64 {
	t.Helper()
	var out []int64
	for _, d := range res.Differences {
		if d.Table != "ledger_blocks" || d.Field != "signature" {
			t.Errorf("unexpected difference %+v", d)
			continue
		}
		out = append(out, d.Block)
	}
	slices.Sort(out)
	return out
}

// checkedSite is a site whose first full check has matched: every signature of every block is checked.
func checkedSite(t *testing.T) *site {
	t.Helper()
	s := newSite(t)
	if res := s.check(t); len(res.Differences) != 0 {
		t.Fatalf("first check = %+v, want a match", res.Differences)
	}
	s.clk.advance(time.Hour)
	return s
}

// withdraw puts into the Auditor's database a list issued at issued (from audittest.Time, when every block was
// saved) that withdraws the officer's certificate from revoked on.
func (s *site) withdraw(t *testing.T, a audittest.Actor, issued, revoked time.Duration) {
	t.Helper()
	audittest.StoreList(t, s.admin, s.pki.List(audittest.Time.Add(issued), s.pki.Revoked(a.Cert, audittest.Time.Add(revoked))))
}

func (s *site) wantNamed(t *testing.T, a audittest.Actor) {
	t.Helper()
	want := signedBy(t, s.c, a)
	if len(want) == 0 {
		t.Fatalf("fixture: %s signed no block", a.ID)
	}
	if got := badSignatures(t, s.check(t)); !slices.Equal(got, want) {
		t.Fatalf("blocks named for their signature = %v, want %v (signed by %s)", got, want, a.ID)
	}
}

func TestCheck_AListThatArrivesLaterIsAppliedToCheckedBlocks_FR_SIG_02(t *testing.T) {
	t.Parallel()
	for name, v := range map[string]struct {
		who             audittest.Actor
		issued, revoked time.Duration
	}{
		// AN2 signs case blocks only; LM signs user blocks, which belong to no case, and case blocks.
		"list issued before the saving":                {audittest.AN2, -30 * time.Minute, -40 * time.Minute},
		"list issued after the saving":                 {audittest.AN2, 30 * time.Minute, -40 * time.Minute},
		"signer of user blocks and case blocks":        {audittest.LM, 30 * time.Minute, -40 * time.Minute},
		"withdrawn at the very moment of the saving":   {audittest.AN2, 30 * time.Minute, 0},
		"list issued before, read after a new process": {audittest.LM, -30 * time.Minute, -40 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := checkedSite(t)
			s.withdraw(t, v.who, v.issued, v.revoked)
			// A process that was not running when the list arrived must apply it too.
			s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool)
			s.wantNamed(t, v.who)
			if got := ofKind(s.alerts(t), auditor.AlertMismatch); len(got) != 1 {
				t.Fatalf("mismatch alerts = %+v, want one", got)
			}
			// The finding is not forgotten: the next check, with no further list, still names the blocks.
			s.clk.advance(time.Hour)
			s.wantNamed(t, v.who)
			if got := ofKind(s.alerts(t), auditor.AlertMismatch); len(got) != 1 {
				t.Fatalf("mismatch alerts after the second check = %+v, want one for one incident", got)
			}
			var result string
			if err := s.admin.QueryRow(`SELECT result FROM checks WHERE kind = 'full' ORDER BY id DESC LIMIT 1`).Scan(&result); err != nil || result != "mismatch" {
				t.Fatalf("last full check = %q (%v), want mismatch", result, err)
			}
		})
	}
}

// Lists can be loaded out of order: the one that arrives now need not be the newest by date.
func TestCheck_AnOlderListLoadedAfterANewerOneIsApplied_FR_SIG_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	audittest.StoreList(t, s.admin, s.pki.List(audittest.Time.Add(30*time.Minute)))
	if res := s.check(t); len(res.Differences) != 0 {
		t.Fatalf("first check = %+v, want a match", res.Differences)
	}
	s.clk.advance(time.Hour)
	s.withdraw(t, audittest.AN2, -30*time.Minute, -40*time.Minute)
	s.wantNamed(t, audittest.AN2)
}

func TestCheck_ACertificateWithdrawnAfterTheSavingRaisesNothing_FR_SIG_02(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	s.withdraw(t, audittest.LM, 30*time.Minute, time.Second)
	s.withdraw(t, audittest.AN2, 40*time.Minute, 30*time.Minute)
	if res := s.check(t); len(res.Differences) != 0 {
		t.Fatalf("Check = %+v, want a match: both certificates were good when the blocks were saved", res.Differences)
	}
	if got := s.alerts(t); len(got) != 0 {
		t.Fatalf("alerts = %+v, want none", got)
	}
}

// Without a new list the checked signatures are not checked again (SDS §5.3 step 4). The Auditor is restarted
// with a root certificate that no officer's certificate chains to: any signature checked again would be named.
// Loading a list that is already held is not a new list.
func TestCheck_WithNoNewListOldSignaturesAreNotCheckedAgain_FR_AUD_02(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	audittest.StoreList(t, s.admin, s.pki.CRL)
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, audittest.NewPKI(t).Pool)
	for range 2 {
		if res := s.check(t); len(res.Differences) != 0 {
			t.Fatalf("Check = %+v, want a match", res.Differences)
		}
		s.clk.advance(time.Hour)
	}
}

// ---------- N2 ----------

// alertLate is the Kind of the alert of a late block.
const alertLate = "late"

// lateBlocks is the block numbers of the late alerts, each of which must name exactly one block and its case.
func (e env) lateBlocks(t *testing.T, c *audittest.Chain) []int64 {
	t.Helper()
	alerts, err := e.a.Alerts(context.Background())
	if err != nil {
		t.Fatalf("Alerts: %v", err)
	}
	var out []int64
	for _, a := range ofKind(alerts, alertLate) {
		if len(a.Differences) != 1 {
			t.Fatalf("late alert %d holds %+v, want one entry", a.No, a.Differences)
		}
		d := a.Differences[0]
		if d.Table != "ledger_blocks" || d.Block < 1 || d.Block > int64(len(c.Blocks)) || d.Case != c.Blocks[d.Block-1].CaseRef {
			t.Fatalf("late alert %d names %+v, want a block of the ledger with its case", a.No, d)
		}
		out = append(out, d.Block)
	}
	if len(out) != len(alerts) {
		t.Fatalf("alerts = %+v, want late alerts only", alerts)
	}
	return out
}

func TestReceive_ALateBlockStoresOneAlertNamingIt_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.Registered)
	e.load(t, c)
	if got := e.lateBlocks(t, c); len(got) != 0 {
		t.Fatalf("late alerts after blocks in time = %v", got)
	}
	now := audittest.Time

	// The main server's clock is two minutes off: a case block.
	first := c.Push(c.DSC(audittest.LM, caseA, "case.accepted", audittest.AcceptData()))
	e.deliver(t, first, now, now.Add(2*time.Minute), true)
	if got := e.lateBlocks(t, c); !slices.Equal(got, []int64{first.N}) {
		t.Fatalf("late alerts = %v, want block %d", got, first.N)
	}

	// Another reason, a list the Auditor does not hold: a block of no case.
	a := audittest.Actor{ID: "u-new", Role: audittest.AN.Role, Cert: 120}
	second := c.Push(naming(c.DSC(audittest.SA, "", "user.proposed", c.UserData(a, "New Analyst", true)), e.notHeld()))
	e.deliver(t, second, now, now, true)
	want := []int64{first.N, second.N}
	if got := e.lateBlocks(t, c); !slices.Equal(got, want) {
		t.Fatalf("late alerts = %v, want %v", got, want)
	}

	// Sent again, to this process and to one restarted: the same receipt and no further alert.
	for _, au := range []*auditor.Auditor{e.a, e.restart(e.svc)} {
		for _, b := range []ledger.Block{first, second} {
			r, err := au.Receive(context.Background(), b.Envelope, now.Add(2*time.Minute))
			if err != nil || !r.Late {
				t.Fatalf("block %d sent again: late = %v, err = %v", b.N, r.Late, err)
			}
		}
	}
	if got := e.lateBlocks(t, c); !slices.Equal(got, want) {
		t.Fatalf("late alerts after a resend = %v, want %v", got, want)
	}
}

// A refused block is not stored, so it is not a late one.
func TestReceive_ARefusedBlockStoresNoLateAlert_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.Registered)
	e.load(t, c)
	e.clock.T = audittest.Time
	bad := c.Make(c.DSC(audittest.IO, caseA, "case.accepted", audittest.AcceptData()))
	if _, err := e.a.Receive(context.Background(), bad.Envelope, audittest.Time.Add(2*time.Minute)); err == nil {
		t.Fatal("Receive accepted an acceptance by the IO")
	}
	if got := e.lateBlocks(t, c); len(got) != 0 {
		t.Fatalf("late alerts = %v, want none", got)
	}
}
