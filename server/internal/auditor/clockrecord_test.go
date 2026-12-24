package auditor_test

// F6.18: the monthly comparison of the server clock with Indian Standard Time (FR-AUD-10, ADR-008, ADR-041). A
// person measures: the network has no outside connection. The Auditor writes what was read and signs it.
//
// THE INTERFACE UNDER TEST
//
//	type ClockReading struct{ Source string; ReadAt, ServerTime time.Time }
//	(*Auditor).PrepareClockRecord(ctx, reading, by) ([]byte, error)   content "clock.compared"
//	(*Auditor).Sign                                                   by the Auditor alone; only then it counts
//	(*Auditor).ClockRecords(ctx) ([]ClockRecord, error)               the signed ones, the newest first
//	(*Auditor).MissingComparison(ctx) (string, error)                 "2026-12" from the 1st to the 7th of January
//	(*Auditor).CheckMonthly(ctx) error                                from the 8th an alert, once

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

var india = time.FixedZone("IST", 5*3600+1800)

// at moves the clock to 10:00 IST of the day, with a list of cancelled certificates that is current until then.
func (s *site) at(t *testing.T, month time.Month, day int) {
	t.Helper()
	year := 2026
	if month < time.December {
		year = 2027
	}
	s.clk.advance(time.Date(year, month, day, 10, 0, 0, 0, india).Sub(s.clk.Now()))
	audittest.StoreList(t, s.admin, s.pki.ListUntil(s.clk.Now().Add(-time.Hour), s.clk.Now().AddDate(0, 1, 0)))
}

// reading is a comparison in which the server is ahead of the source by difference.
func (s *site) reading(difference time.Duration) auditor.ClockReading {
	now := s.clk.Now().Truncate(time.Second)
	return auditor.ClockReading{Source: "NPL time signal", ReadAt: now.Add(-difference), ServerTime: now}
}

func (s *site) compareClock(t *testing.T, difference time.Duration) []byte {
	t.Helper()
	content, err := s.aud.PrepareClockRecord(context.Background(), s.reading(difference), audittest.AU.ID)
	if err != nil {
		t.Fatalf("PrepareClockRecord: %v", err)
	}
	s.signed(t, content, audittest.AU)
	return content
}

func (s *site) missing(t *testing.T) string {
	t.Helper()
	month, err := s.aud.MissingComparison(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return month
}

func (s *site) monthly(t *testing.T) []auditor.Alert {
	t.Helper()
	if err := s.aud.CheckMonthly(context.Background()); err != nil {
		t.Fatal(err)
	}
	return ofKind(s.alerts(t), auditor.AlertClock)
}

func (s *site) records(t *testing.T) []auditor.ClockRecord {
	t.Helper()
	got, err := s.aud.ClockRecords(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestClockRecord_CountsOnceTheAuditorHasSigned_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	content, err := s.aud.PrepareClockRecord(context.Background(), s.reading(2*time.Second), audittest.AU.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.records(t)); n != 0 {
		t.Fatalf("%d records before the signature", n)
	}
	if err := s.sign(content, audittest.LM); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("signed by the Lab Manager: %v", err)
	}
	s.signed(t, content, audittest.AU)
	got := s.records(t)
	if len(got) != 1 || got[0].Month != "2026-12" || got[0].Source != "NPL time signal" || got[0].Difference != 2*time.Second ||
		got[0].By != audittest.AU.ID {
		t.Fatalf("records %+v", got)
	}
	s.wantNoAlert(t)
	// It is a ledger block, made by the Auditor, and the main server cannot make one.
	if b := s.find(t, "clock.compared"); b == nil || len(b.Signatures) != 1 {
		t.Fatalf("system block %+v", b)
	}
	s.deliverSystem(t)
	s.check(t)
	s.wantNoAlert(t)
	s.c.At = s.clk.Now()
	forged := s.c.Make(s.c.DSC(audittest.AU, "", "clock.compared", map[string]any{"difference_ms": int64(0)}))
	if err := s.send(t, forged); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("a record made by the main server: %v", err)
	}
}

func TestClockRecord_MoreThan60SecondsRaisesTheAlertOfTheClock_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.compareClock(t, -60*time.Second)
	s.wantNoAlert(t)
	s.clk.advance(time.Second)
	s.compareClock(t, -61*time.Second)
	got := ofKind(s.alerts(t), auditor.AlertClock)
	if len(got) != 1 || !strings.Contains(got[0].Reason, "61") {
		t.Fatalf("alerts %+v, want one of the clock", s.alerts(t))
	}
}

func TestClockRecord_Refusals_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	refused := func(what, by string, change func(r *auditor.ClockReading)) {
		t.Helper()
		r := s.reading(0)
		change(&r)
		if _, err := s.aud.PrepareClockRecord(context.Background(), r, by); !errors.Is(err, auditor.ErrRefused) {
			t.Errorf("%s: %v, want a refusal", what, err)
		}
	}
	refused("no source", audittest.AU.ID, func(r *auditor.ClockReading) { r.Source = " " })
	refused("no time read", audittest.AU.ID, func(r *auditor.ClockReading) { r.ReadAt = time.Time{} })
	refused("a server time of the future", audittest.AU.ID, func(r *auditor.ClockReading) { r.ServerTime = r.ServerTime.Add(time.Minute) })
	refused("an old server time", audittest.AU.ID, func(r *auditor.ClockReading) { r.ServerTime = r.ServerTime.Add(-2 * time.Hour) })
	refused("by the Lab Manager", audittest.LM.ID, func(*auditor.ClockReading) {})
}

func TestClockRecord_ReminderThenOneAlertWhenAMonthIsMissing_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t) // blocks of December: the system was in use
	if m := s.missing(t); m != "" {
		t.Fatalf("missing %q in the month of the first records", m)
	}
	s.at(t, time.January, 7)
	if m := s.missing(t); m != "2026-12" {
		t.Fatalf("on the 7th: %q, want the reminder for December", m)
	}
	if got := s.monthly(t); len(got) != 0 {
		t.Fatalf("an alert already on the 7th: %+v", got)
	}
	s.at(t, time.January, 8)
	s.monthly(t)
	s.clk.advance(24 * time.Hour)
	got := s.monthly(t)
	if len(got) != 1 || !strings.Contains(got[0].Reason, "December 2026") {
		t.Fatalf("alerts %+v, want one for December", got)
	}
	// Written late, it counts for the month of its writing, and the next month is asked for as usual.
	s.compareClock(t, 0)
	if r := s.records(t); r[0].Month != "2027-01" {
		t.Fatalf("records %+v", r)
	}
	s.at(t, time.February, 3)
	if m := s.missing(t); m != "" {
		t.Fatalf("January was compared, yet missing %q", m)
	}
}

func TestClockRecord_InTheFirstWeekItCountsForTheMissingMonth_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.at(t, time.January, 2)
	s.compareClock(t, 0)
	if r := s.records(t); r[0].Month != "2026-12" {
		t.Fatalf("records %+v", r)
	}
	if m := s.missing(t); m != "" {
		t.Fatalf("missing %q", m)
	}
	s.at(t, time.January, 8)
	if got := s.monthly(t); len(got) != 0 {
		t.Fatalf("alerts %+v", got)
	}
}

// Nothing is asked for of a month before this server held any record.
func TestClockRecord_NoMonthBeforeTheSystemWasInUse_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t) // the first records are of December 2026: nothing is asked for November
	if got := s.monthly(t); len(got) != 0 || s.missing(t) != "" {
		t.Fatalf("alerts %+v", got)
	}
}

// The Auditor's pages (SDS 11):
//
//	GET  /api/clock-records         {missing: "2026-12" | "", records: [{month, source, read_at, server_time,
//	                                difference_ms, by, time}]}
//	POST /api/clock-records/prepare {source, read_at, server_time} -> {content}
//	POST /api/clock-records/sign    {content, chain, signature} 204
func TestScreens_TheTimeComparisonIsRecordedAndSigned_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.at(t, time.January, 2)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	var state struct {
		ClockMissing string `json:"clock_missing"`
	}
	p.get(v, "/api/state", &state)
	if state.ClockMissing != "2026-12" {
		t.Fatalf("state %+v, want the reminder", state)
	}
	r := s.reading(time.Second)
	var prepared struct{ Content []byte }
	p.want(p.request(v, "POST", "/api/clock-records/prepare", map[string]any{"source": r.Source,
		"read_at": r.ReadAt.Format(time.RFC3339), "server_time": r.ServerTime.Format(time.RFC3339)}),
		http.StatusOK, "prepare", &prepared)
	chain, sig := p.token(audittest.AU, prepared.Content)
	p.want(p.request(v, "POST", "/api/clock-records/sign",
		map[string]any{"content": prepared.Content, "chain": chain, "signature": sig}), http.StatusNoContent, "sign", nil)
	var got struct {
		Missing string
		Records []struct {
			Month        string
			DifferenceMS int64 `json:"difference_ms"`
		}
	}
	p.get(v, "/api/clock-records", &got)
	if got.Missing != "" || len(got.Records) != 1 || got.Records[0].Month != "2026-12" || got.Records[0].DifferenceMS != 1000 {
		t.Fatalf("%+v", got)
	}
}
