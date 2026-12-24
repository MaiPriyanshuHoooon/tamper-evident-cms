package auditor_test

// Findings of the review of F6.17 and F6.18 (docs/08-reviews/M6-auditor.md, W1 to W12).

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// W1: a probe missed inside a window is one entry of it, and says nothing about the probes after the window.
func TestW1_AProbeMissedInAWindowDoesNotSilenceTheLaterOnes_FR_ALR_02(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	s.openWindow(t)
	missed := func() {
		t.Helper()
		if err := s.aud.Probe(ctx, s.ro); err != nil {
			t.Fatal(err)
		}
		s.clk.advance(46 * time.Second)
		if err := s.aud.CheckLog(ctx); err != nil {
			t.Fatal(err)
		}
	}
	probeAlerts := func() (n int) {
		for _, a := range ofKind(s.alerts(t), auditor.AlertLog) {
			if strings.Contains(a.Reason, "probe") {
				n++
			}
		}
		return n
	}
	missed()
	missed()
	entries := 0
	for _, e := range s.windows(t)[0].Entries {
		if strings.Contains(e.What, "probe") {
			entries++
		}
	}
	if entries != 1 || probeAlerts() != 0 {
		t.Fatalf("%d entries and %d alerts for two probes in the window, want one entry", entries, probeAlerts())
	}
	s.clk.advance(2 * time.Hour)
	s.end(t)
	for range 3 {
		missed()
	}
	if n := probeAlerts(); n != 1 {
		t.Fatalf("%d alerts for the probes missed after the window, want one", n)
	}
}

// W2: a full check that read the main server before a window cannot be the one that closes it.
func TestW2_AFullCheckThatReadBeforeTheWindowDoesNotCloseIt_FR_AUD_10(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.clean(t)
	s.check(t)
	s.agreeWindow(t)
	// The check reads the audit log only after it has read the main server: it waits there.
	stop, err := s.admin.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop.Rollback()
	if _, err := stop.Exec(`LOCK TABLE public.audit_log IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	full := s.countRows(t, fullChecks)
	done := make(chan error, 1)
	go func() {
		_, err := s.aud.Check(ctx, s.ro)
		done <- err
	}()
	for start := time.Now(); count(t, s.admin, `pg_locks WHERE NOT granted AND relation = 'public.audit_log'::regclass`) == 0; {
		if time.Since(start) > 20*time.Second {
			t.Fatal("the full check did not reach the audit log")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.clk.advance(11 * time.Minute)
	s.tamper(t, changeSeal, caseA)
	content, err := s.aud.PrepareWindowEnd(ctx, audittest.AU.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.signed(t, content, audittest.AU, audittest.LM)
	if err := stop.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if w := s.windows(t)[0]; !w.Matched.IsZero() {
		t.Fatalf("window %+v, closed by a check that read before it", w)
	}
	if n := s.countRows(t, fullChecks); n != full {
		t.Errorf("the old check is written down as made")
	}
	s.check(t) // one that reads after the window finds the change
	if w := s.windows(t)[0]; !w.Matched.IsZero() {
		t.Fatalf("window %+v, closed although the record differs", w)
	}
	s.wantHeld(t, caseA)
}

var au2 = audittest.Actor{ID: "u-au2", Role: auth.Auditor, Cert: 36}

// twoAuditors is newSite with one more Auditor.
func twoAuditors(t *testing.T) *site {
	t.Helper()
	s := newUnloadedSite(t)
	ordinary(s.c)
	s.c.Confirm(audittest.LM, s.c.Propose(audittest.SA, au2, "Second Auditor", true))
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	return s
}

// W3: the main server saves a signed text only when the first signature is that of its actor, so no other is taken.
func TestW3_TheFirstSignatureIsThatOfTheOfficerWhoPrepared_FR_AUD_10(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("a window", func(t *testing.T) {
		t.Parallel()
		s := twoAuditors(t)
		s.clean(t)
		content := s.prepareWindow(t, s.plan())
		if err := s.sign(content, au2); !errors.Is(err, auditor.ErrRefused) {
			t.Fatalf("signed by another Auditor: %v, want a refusal", err)
		}
		s.signed(t, content, audittest.AU, audittest.LM)
	})
	t.Run("a release", func(t *testing.T) {
		t.Parallel()
		s := twoAuditors(t)
		restore := s.backup(t)
		s.tamper(t, changeSeal, caseA)
		s.compare(t)
		alert := s.holds(t)[0].Alert
		restore()
		s.clean(t)
		s.check(t)
		s.writeRecord(t, alert)
		content, err := s.aud.Prepare(ctx, alert, "hold.released", au2.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.sign(content, audittest.AU); !errors.Is(err, auditor.ErrRefused) {
			t.Fatalf("signed by another Auditor: %v, want a refusal", err)
		}
		s.signed(t, content, au2, audittest.LM)
		s.deliverSystem(t)
		s.wantHeld(t)
	})
}

// W3: a text that both signed and that never becomes a block is alerted, once.
func TestW3_ASignedTextThatNeverBecomesABlockIsAlerted_FR_AUD_10(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.clean(t)
	s.agreeWindow(t)
	unsaved := func() []auditor.Alert {
		t.Helper()
		if err := s.aud.CheckUnsaved(ctx); err != nil {
			t.Fatal(err)
		}
		return ofKind(s.alerts(t), "refused")
	}
	s.clk.advance(30 * time.Minute)
	if got := unsaved(); len(got) != 0 {
		t.Fatalf("alerted already after half an hour: %+v", got)
	}
	s.clk.advance(31 * time.Minute)
	unsaved()
	got := unsaved()
	if len(got) != 1 || len(got[0].Differences) != 1 || !strings.Contains(got[0].Differences[0].Field, "maintenance.opened") {
		t.Fatalf("alerts %+v, want one for the opening", got)
	}

	saved := newSite(t)
	saved.clean(t)
	saved.agreeWindow(t)
	saved.deliverSystem(t)
	saved.clk.advance(2 * time.Hour)
	if err := saved.aud.CheckUnsaved(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ofKind(saved.alerts(t), "refused"); len(got) != 0 {
		t.Fatalf("alerts %+v for a saved text", got)
	}
}

// W4: a clock put back inside a window ends it, also when nothing arrived meanwhile.
func TestW4_AClockPutBackWhileNothingArrives_FR_AUD_10(t *testing.T) {
	t.Parallel()
	endedByClock := func(t *testing.T, s *site) {
		t.Helper()
		s.clk.advance(-20 * time.Minute)
		s.end(t)
		if w := s.windows(t)[0]; w.EndedBy != "clock" {
			t.Fatalf("window %+v, want ended for the clock", w)
		}
	}
	t.Run("seen by the running program", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.clean(t)
		s.openWindow(t)
		s.clk.advance(30 * time.Minute)
		s.end(t)
		endedByClock(t, s)
	})
	t.Run("only a checkpoint is stored, then a restart", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.clean(t)
		s.openWindow(t)
		s.clk.advance(30 * time.Minute)
		s.check(t)
		s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool)
		endedByClock(t, s)
	})
}

// W5: an alert of before a window says nothing about a silence after it.
func TestW5_ANewSilenceAfterAWindowIsAlerted_FR_AUD_10(t *testing.T) {
	t.Parallel()
	t.Run("no comparison", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.clean(t)
		s.clk.advance(2 * time.Minute)
		s.overdue(t)
		s.openWindow(t)
		s.clk.advance(2 * time.Hour)
		s.end(t)
		s.clk.advance(2 * time.Minute)
		s.overdue(t)
		s.overdue(t)
		if got := ofKind(s.alerts(t), auditor.AlertNoComparison); len(got) != 2 {
			t.Fatalf("alerts %+v, want one before the window and one after it", got)
		}
	})
	t.Run("no full check", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.clean(t)
		gone := dbtest.As(t, s.murl, "cms_auditor_ro")
		if err := gone.Close(); err != nil { // no check can read the main server
			t.Fatal(err)
		}
		until := watch(t, s, gone)
		alerted := func(n int) func() bool {
			return func() bool { return len(ofKind(s.alerts(t), auditor.AlertNoFullCheck)) == n }
		}
		settle(until)
		s.clk.advance(3*time.Hour + time.Minute)
		until("the alert before the window", alerted(1))
		s.openWindow(t)
		s.clk.advance(2 * time.Hour)
		until("the end of the window", func() bool { return !s.windows(t)[0].Ended.IsZero() })
		s.clk.advance(3*time.Hour + time.Minute)
		until("the alert after the window", alerted(2))
	})
}

// W6: an agreed window does not start while a hold stands; a hold placed after the start does not end it.
func TestW6_AHoldThatStandsAtTheStartEndsTheWindow_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	p := s.agreeWindow(t)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	s.wantHeld(t, caseA)
	s.clk.advance(11 * time.Minute)
	s.tamper(t, `UPDATE items SET seal_no = 'S-7777' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
	if res := s.compare(t); len(res.Differences) == 0 {
		t.Fatal("the comparison paused while a hold stood at the start")
	}
	w := s.windows(t)[0]
	if w.EndedBy != "hold" || !w.Ended.Equal(p.From) {
		t.Fatalf("window %+v, want ended at its start for the hold", w)
	}
}

func TestW6_AHoldPlacedAfterTheStartLeavesTheWindowOpen_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.openWindow(t)
	s.changeOwnCopy(t)
	s.check(t)
	if len(s.holds(t)) == 0 {
		t.Fatal("fixture: no hold")
	}
	s.end(t)
	if w := s.windows(t)[0]; !w.Ended.IsZero() {
		t.Fatalf("window %+v, ended by a hold placed inside it", w)
	}
}

// emergency sends one command of the emergency account from the main server itself, written at its clock's time at.
func (s *site) emergency(t *testing.T, session string, at time.Time) {
	t.Helper()
	line := byHandRecord(session, 1)
	line = strings.Replace(line, "2026-12-15 09:00:00.000 UTC", at.UTC().Format("2006-01-02 15:04:05.000")+" UTC", 1)
	line = strings.Replace(line, `"postgres"`, `"cms_emergency"`, 1)
	if code := s.call(t, "/dblog", line, true); code != http.StatusNoContent {
		t.Fatalf("POST /dblog: %d", code)
	}
}

// W7: the commands of the emergency account received during a window are part of its record.
func TestW7_TheWindowsRecordShowsTheEmergencyAccountsCommands_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	s.openWindow(t)
	s.emergency(t, "e.1", s.clk.Now())
	s.emergency(t, "e.2", s.clk.Now())
	s.clk.advance(2 * time.Hour)
	s.end(t)
	s.emergency(t, "e.3", s.clk.Now()) // after the window: an alert, not part of it
	w := s.windows(t)[0]
	if len(w.Commands) != 2 || w.Commands[0].Account != "cms_emergency" || !strings.Contains(w.Commands[0].Command, "UPDATE items") {
		t.Fatalf("commands %+v, want the two of the window", w.Commands)
	}
}

// W8: the emergency account is excused from the start of the window, not before it.
func TestW8_TheEmergencyAccountIsAlertedUpToTheStart_FR_ALR_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	p := s.openWindow(t)
	s.emergency(t, "e.1", p.From.Add(-time.Second))
	if got := ofKind(s.alerts(t), auditor.AlertCommand); len(got) != 1 {
		t.Fatalf("alerts %+v, want the command written before the start", got)
	}
	s.emergency(t, "e.2", p.From)
	if got := ofKind(s.alerts(t), auditor.AlertCommand); len(got) != 1 {
		t.Fatalf("alerts %+v, want none for the command at the start", got)
	}
}

// W9: a text of a comparison is signed within an hour, and a month before is made up for only once.
func TestW9_AnOldTextOrASecondOneForAMonthBeforeIsRefused_FR_AUD_08(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.clean(t)
	prepare := func() []byte {
		t.Helper()
		content, err := s.aud.PrepareClockRecord(ctx, s.reading(0), audittest.AU.ID)
		if err != nil {
			t.Fatal(err)
		}
		return content
	}
	old := prepare()
	s.clk.advance(61 * time.Minute)
	if err := s.sign(old, audittest.AU); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("a text of more than an hour ago: %v, want a refusal", err)
	}
	s.at(t, time.January, 2)
	first, second := prepare(), prepare() // both make up for December
	s.signed(t, first, audittest.AU)
	if err := s.sign(second, audittest.AU); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("a second record for December: %v, want a refusal", err)
	}
	s.signed(t, prepare(), audittest.AU)
	if got := s.records(t); len(got) != 2 || got[0].Month != "2027-01" || got[1].Month != "2026-12" {
		t.Fatalf("records %+v, want one for December and one for January", got)
	}
}

// W10: every month without a comparison since the first block is alerted, in one alert that names them.
func TestW10_EveryMissingMonthIsNamedInOneAlert_FR_AUD_08(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)              // blocks of December 2026
	s.at(t, time.April, 10) // the program was off until now
	s.monthly(t)
	got := s.monthly(t)
	if len(got) != 1 {
		t.Fatalf("alerts %+v, want one", got)
	}
	for _, month := range []string{"December 2026", "January 2027", "February 2027", "March 2027"} {
		if !strings.Contains(got[0].Reason, month) {
			t.Errorf("%q does not name %s", got[0].Reason, month)
		}
	}
	s.at(t, time.May, 8)
	got = s.monthly(t)
	if len(got) != 2 || !strings.Contains(got[1].Reason, "April 2027") || strings.Contains(got[1].Reason, "March 2027") {
		t.Fatalf("alerts %+v, want a second one for April alone", got)
	}
}
