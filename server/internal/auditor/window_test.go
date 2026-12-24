package auditor_test

// F6.17: the maintenance window (FR-AUD-10, FR-ADM-06; SDS 7.5, ADR-041).
//
// THE INTERFACE UNDER TEST
//
//	type WindowPlan struct{ What, Workers, Versions string; From, Until time.Time }
//	(*Auditor).PrepareWindow(ctx, plan, by) ([]byte, error)   content "maintenance.opened", by an active Auditor
//	(*Auditor).PrepareWindowEnd(ctx, by) ([]byte, error)      content "maintenance.closed"
//	(*Auditor).Sign                                            the Auditor first, then the Lab Manager, as a release
//	(*Auditor).EndWindows(ctx)                                 records that a window has passed its end
//	(*Auditor).Windows(ctx) ([]Window, error)                  oldest first
//	Window{ID, What, Workers, Versions, From, Until, Ended, EndedBy, Matched, Signers, Entries}
//
// While a window is open the main database is not compared. Records, receipts, the audit log and the check of the
// Auditor's own copy go on. A window ends by two signatures or by itself; then a full check runs, and the window is
// closed only by one that matches.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// plan is a window from ten minutes ahead, for an hour.
func (s *site) plan() auditor.WindowPlan {
	from := s.clk.Now().Truncate(time.Second).Add(10 * time.Minute)
	return auditor.WindowPlan{What: "Update of the program", Workers: "R. Nair", Versions: "1.3.0, migration 0231",
		From: from, Until: from.Add(time.Hour)}
}

func (s *site) prepareWindow(t *testing.T, p auditor.WindowPlan) []byte {
	t.Helper()
	content, err := s.aud.PrepareWindow(context.Background(), p, audittest.AU.ID)
	if err != nil {
		t.Fatalf("PrepareWindow: %v", err)
	}
	return content
}

// agreeWindow prepares a window and has both sign it. It is not yet open.
func (s *site) agreeWindow(t *testing.T) auditor.WindowPlan {
	t.Helper()
	p := s.plan()
	s.signed(t, s.prepareWindow(t, p), audittest.AU, audittest.LM)
	return p
}

// openWindow is agreeWindow and the clock at one minute into the window.
func (s *site) openWindow(t *testing.T) auditor.WindowPlan {
	t.Helper()
	p := s.agreeWindow(t)
	s.clk.advance(11 * time.Minute)
	return p
}

func (s *site) windows(t *testing.T) []auditor.Window {
	t.Helper()
	got, err := s.aud.Windows(context.Background())
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	return got
}

func (s *site) end(t *testing.T) {
	t.Helper()
	if err := s.aud.EndWindows(context.Background()); err != nil {
		t.Fatalf("EndWindows: %v", err)
	}
}

func (s *site) overdue(t *testing.T) {
	t.Helper()
	if err := s.aud.CheckOverdue(context.Background()); err != nil {
		t.Fatalf("CheckOverdue: %v", err)
	}
}

func (s *site) wantNoAlert(t *testing.T) {
	t.Helper()
	if got := s.alerts(t); len(got) != 0 {
		t.Fatalf("alerts %+v, want none", got)
	}
}

func TestWindow_OnlyTheTwoSignaturesOpenIt_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	p := s.plan()
	content := s.prepareWindow(t, p)
	for _, other := range []audittest.Actor{audittest.LM, audittest.IO} {
		if err := s.sign(content, other); !errors.Is(err, auditor.ErrRefused) {
			t.Fatalf("first signature by %s: %v, want a refusal", other.ID, err)
		}
	}
	s.signed(t, content, audittest.AU)
	for _, other := range []audittest.Actor{audittest.IO, audittest.SA, audittest.TL} {
		if err := s.sign(content, other); !errors.Is(err, auditor.ErrRefused) {
			t.Fatalf("second signature by %s: %v, want a refusal", other.ID, err)
		}
	}
	// One signature, also with the planned time reached, pauses nothing.
	s.clk.advance(11 * time.Minute)
	s.tamper(t, changeSeal, caseA)
	if res := s.compare(t); len(res.Differences) == 0 {
		t.Fatal("a window with one signature paused the comparison")
	}
}

func TestWindow_InsideItTheComparisonPausesAndTheRestGoesOn_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.openWindow(t)
	checks := s.countRows(t, "checks")
	s.tamper(t, changeSeal, caseA)
	if res := s.compare(t); len(res.Differences) != 0 {
		t.Fatalf("compared inside the window: %+v", res.Differences)
	}
	s.check(t)
	s.clk.advance(5 * time.Minute)
	s.overdue(t)
	s.wantNoAlert(t)
	s.wantHeld(t)
	if n := s.countRows(t, "checks"); n != checks {
		t.Errorf("%d checks written inside the window: no match may be on record without a comparison", n-checks)
	}
	// A record saved now is received and receipted.
	b := s.comment(caseA, "inside the window")
	if err := s.send(t, b); err != nil {
		t.Fatalf("Receive inside the window: %v", err)
	}
}

// A window can never hide a change: what changed in it is found after it.
func TestWindow_AChangeMadeInsideItIsFoundAfterIt_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	p := s.openWindow(t)
	restore := s.backup(t)
	s.tamper(t, changeSeal, caseA)
	s.clk.advance(p.Until.Sub(s.clk.Now()) + time.Second)
	s.end(t)
	s.check(t)
	s.wantHeld(t, caseA)
	if got := ofKind(s.alerts(t), auditor.AlertMismatch); len(got) != 1 {
		t.Fatalf("alerts %+v, want one mismatch", got)
	}
	w := s.windows(t)[0]
	if !w.Ended.Equal(p.Until) || w.EndedBy != "time" || !w.Matched.IsZero() {
		t.Fatalf("window %+v, want ended at its planned end and not matched", w)
	}
	// While it has not matched, and while the hold stands, no second window.
	if _, err := s.aud.PrepareWindow(context.Background(), s.plan(), audittest.AU.ID); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("a window while a hold stands: %v, want a refusal", err)
	}
	restore()
	s.clk.advance(time.Minute)
	s.check(t)
	if w := s.windows(t)[0]; !w.Matched.Equal(s.clk.Now()) {
		t.Fatalf("window %+v, want closed by the matching check", w)
	}
}

func TestWindow_EndsByItselfAndAMatchClosesIt_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	p := s.openWindow(t)
	s.clk.advance(2 * time.Hour)
	s.end(t)
	// The silence of the window is no missing comparison; the minute after it counts again.
	s.overdue(t)
	s.wantNoAlert(t)
	s.check(t)
	s.wantNoAlert(t)
	w := s.windows(t)[0]
	if !w.Ended.Equal(p.Until) || w.Matched.IsZero() || w.What != p.What || w.Workers != p.Workers ||
		len(w.Signers) != 2 || w.Signers[0] != audittest.AU.ID || w.Signers[1] != audittest.LM.ID {
		t.Fatalf("window %+v", w)
	}
	s.clk.advance(2 * time.Minute)
	s.overdue(t)
	if got := ofKind(s.alerts(t), auditor.AlertNoComparison); len(got) != 1 {
		t.Fatalf("alerts %+v, want the missing comparison after the window", got)
	}
}

func TestWindow_ASecondTextOfBothEndsIt_FR_AUD_10(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.clean(t)
	if _, err := s.aud.PrepareWindowEnd(ctx, audittest.AU.ID); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("closing no window: %v", err)
	}
	s.openWindow(t)
	content, err := s.aud.PrepareWindowEnd(ctx, audittest.AU.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.signed(t, content, audittest.AU)
	if res := s.compare(t); len(res.Differences) != 0 || !s.windows(t)[0].Ended.IsZero() {
		t.Fatal("one signature ended the window")
	}
	s.signed(t, content, audittest.LM)
	if w := s.windows(t)[0]; w.EndedBy != "signature" || !w.Ended.Equal(s.clk.Now().Truncate(time.Microsecond)) {
		t.Fatalf("window %+v, want ended by the signature", w)
	}
	s.tamper(t, changeSeal, caseA)
	if res := s.compare(t); len(res.Differences) == 0 {
		t.Fatal("not compared after the window was closed")
	}
}

func TestWindow_Refusals_FR_AUD_10(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.clean(t)
	refused := func(what string, change func(p *auditor.WindowPlan)) {
		t.Helper()
		p := s.plan()
		change(&p)
		if _, err := s.aud.PrepareWindow(ctx, p, audittest.AU.ID); !errors.Is(err, auditor.ErrRefused) {
			t.Errorf("%s: %v, want a refusal", what, err)
		}
	}
	refused("opened after the fact", func(p *auditor.WindowPlan) { p.From = s.clk.Now().Add(-time.Minute) })
	refused("longer than 4 hours", func(p *auditor.WindowPlan) { p.Until = p.From.Add(4*time.Hour + time.Second) })
	refused("ends before it starts", func(p *auditor.WindowPlan) { p.Until = p.From })
	refused("no purpose", func(p *auditor.WindowPlan) { p.What = "  " })
	refused("nobody named", func(p *auditor.WindowPlan) { p.Workers = "" })
	refused("too long a text", func(p *auditor.WindowPlan) { p.What = strings.Repeat("x", 2001) })
	if _, err := s.aud.PrepareWindow(ctx, s.plan(), audittest.LM.ID); !errors.Is(err, auditor.ErrRefused) {
		t.Errorf("prepared by the Lab Manager: %v", err)
	}

	// The second signature after the planned start is after the fact too.
	late := s.prepareWindow(t, s.plan())
	s.signed(t, late, audittest.AU)
	s.clk.advance(11 * time.Minute)
	if err := s.sign(late, audittest.LM); !errors.Is(err, auditor.ErrRefused) {
		t.Errorf("second signature after the start: %v", err)
	}

	// Of two proposals only the newest can be signed, and an agreed window leaves no room for another.
	old := s.prepareWindow(t, s.plan())
	s.signed(t, old, audittest.AU)
	s.clk.advance(time.Second)
	newer := s.prepareWindow(t, s.plan())
	if err := s.sign(old, audittest.LM); !errors.Is(err, auditor.ErrRefused) {
		t.Errorf("an older proposal: %v", err)
	}
	s.signed(t, newer, audittest.AU, audittest.LM)
	refused("a second window", func(*auditor.WindowPlan) {})
}

// A hold placed between the two signatures stops the window.
func TestWindow_NoneOpensWhileAHoldStands_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	content := s.prepareWindow(t, s.plan())
	s.signed(t, content, audittest.AU)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	if err := s.sign(content, audittest.LM); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("second signature with a hold: %v", err)
	}
}

func TestWindow_ARestartKeepsIt_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.openWindow(t)
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool)
	s.tamper(t, changeSeal, caseA)
	if res := s.compare(t); len(res.Differences) != 0 {
		t.Fatalf("compared after the restart: %+v", res.Differences)
	}
}

// The window is judged by the Auditor's clock. Putting that clock back neither opens an ended window again nor
// makes an open one last longer.
func TestWindow_AClockThatIsPutBack_FR_AUD_10(t *testing.T) {
	t.Parallel()
	t.Run("after the end", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.clean(t)
		s.openWindow(t)
		s.clk.advance(2 * time.Hour)
		s.end(t)
		s.clk.advance(-90 * time.Minute) // inside the planned time again
		s.tamper(t, changeSeal, caseA)
		if res := s.compare(t); len(res.Differences) == 0 {
			t.Fatal("an ended window opened again")
		}
	})
	t.Run("inside the window", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.clean(t)
		s.openWindow(t)
		s.clk.advance(30 * time.Minute)
		if err := s.send(t, s.comment(caseA, "a record inside")); err != nil {
			t.Fatal(err)
		}
		s.clk.advance(-20 * time.Minute)
		s.end(t)
		if w := s.windows(t)[0]; w.EndedBy != "clock" {
			t.Fatalf("window %+v, want ended for the clock", w)
		}
		if got := ofKind(s.alerts(t), auditor.AlertClock); len(got) != 1 {
			t.Fatalf("alerts %+v, want one of the clock", got)
		}
	})
}

// Both texts become ledger blocks, made by the Auditor. The main server can neither make one nor change one.
func TestWindow_IsRecordedInTheLedger_FR_AUD_10(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.clean(t)
	s.openWindow(t)
	if got := s.find(t, "maintenance.opened"); got == nil || len(got.Signatures) != 2 {
		t.Fatalf("system block %+v, want maintenance.opened with two signatures", got)
	}
	s.deliverSystem(t)
	if s.find(t, "maintenance.opened") != nil {
		t.Error("offered again after it was received")
	}
	content, err := s.aud.PrepareWindowEnd(ctx, audittest.AU.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.signed(t, content, audittest.AU, audittest.LM)
	s.deliverSystem(t)
	s.check(t)
	s.wantNoAlert(t)

	// A block of the main server's own making is refused.
	s.c.At = s.clk.Now()
	forged := s.c.Make(s.c.DSC(audittest.AU, "", "maintenance.opened", map[string]any{"window": int64(99)}, audittest.LM))
	if err := s.send(t, forged); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("a window made by the main server: %v", err)
	}
	if n := len(s.windows(t)); n != 1 {
		t.Errorf("%d windows", n)
	}
}

// The update of the emergency account and the announced restart are kept as entries, not as alerts.
func TestWindow_TheEmergencyAccountAndTheStoppedLogAreEntries_FR_AUD_10(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	record := func(account, state, session string) string {
		line := byHandRecord(session, 1)
		line = strings.Replace(line, "2026-12-15 09:00:00.000 UTC", s.clk.Now().UTC().Format("2006-01-02 15:04:05.000")+" UTC", 1)
		line = strings.Replace(line, `"postgres"`, `"`+account+`"`, 1)
		return strings.Replace(line, `"00000"`, `"`+state+`"`, 1)
	}
	s.openWindow(t)
	s.call(t, "/dblog", record("cms_emergency", "00000", "e.1"), true)
	s.wantNoAlert(t)
	notices, err := s.aud.Notices(ctx)
	if err != nil || len(notices) != 1 || notices[0].Account != "cms_emergency" {
		t.Fatalf("notices %+v %v", notices, err)
	}
	// Ten minutes of silence: the restart.
	s.clk.advance(10 * time.Minute)
	for range 2 {
		if err := s.aud.CheckLog(ctx); err != nil {
			t.Fatal(err)
		}
	}
	s.wantNoAlert(t)
	if w := s.windows(t)[0]; len(w.Entries) != 1 || !strings.Contains(w.Entries[0].What, "log stopped") {
		t.Fatalf("entries %+v, want one for the stopped log", w.Entries)
	}
	// A refused command and another account are alerts as always.
	s.call(t, "/dblog", record("cms_emergency", "28P01", "e.2"), true)
	s.call(t, "/dblog", record("postgres", "00000", "p.1"), true)
	if got := ofKind(s.alerts(t), auditor.AlertCommand); len(got) != 2 {
		t.Fatalf("alerts %+v, want two command alerts", s.alerts(t))
	}
	// After the window the emergency account is alerted again, and a log still silent a minute later too.
	s.clk.advance(2 * time.Hour)
	s.end(t)
	s.call(t, "/dblog", record("cms_emergency", "00000", "e.3"), true)
	if got := ofKind(s.alerts(t), auditor.AlertCommand); len(got) != 3 {
		t.Fatalf("alerts %+v, want the emergency account alerted after the window", s.alerts(t))
	}
	s.clk.advance(2 * time.Minute)
	if err := s.aud.CheckLog(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ofKind(s.alerts(t), auditor.AlertLog); len(got) != 1 {
		t.Fatalf("alerts %+v, want the stopped log", s.alerts(t))
	}
}

// The running Auditor: at the planned end the full check comes at once.
func TestWindow_TheRunningAuditorChecksAtTheEnd_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s, until := watching(t)
	s.openWindow(t)
	s.tamper(t, changeSeal, caseA)
	settle(until)
	s.wantNoAlert(t)
	full := s.countRows(t, fullChecks)
	s.clk.advance(time.Hour)
	until("the check at the end and what it found", func() bool {
		return s.countRows(t, fullChecks) > full && len(ofKind(s.alerts(t), auditor.AlertMismatch)) == 1
	})
}

// A window may last longer than the three hours after which a missing full check is an alert. Inside it no full
// check is written down, and that is not the silence the alert is about.
func TestWindow_NoAlertOfAMissingFullCheckWhileItLasts_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s, until := watching(t)
	p := s.plan()
	p.Until = p.From.Add(4 * time.Hour)
	s.signed(t, s.prepareWindow(t, p), audittest.AU, audittest.LM)
	s.clk.advance(3*time.Hour + 30*time.Minute)
	settle(until)
	if got := ofKind(s.alerts(t), "no_full_check"); len(got) != 0 {
		t.Fatalf("alerts %+v inside the window, want none", got)
	}
}

// The server holds a limited number of connections (M7): a signature of a window waits for no second one.
func TestWindow_SigningNeedsOneConnectionOnly_NFR_AVL(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.svc.SetMaxOpenConns(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.openWindow(t)
		content, err := s.aud.PrepareWindowEnd(context.Background(), audittest.AU.ID)
		if err != nil {
			t.Errorf("PrepareWindowEnd: %v", err)
			return
		}
		s.signed(t, content, audittest.AU, audittest.LM)
		s.compareClock(t, 2*time.Minute)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("a signature waited for a second connection")
	}
}
