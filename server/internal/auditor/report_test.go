package auditor_test

// F6.20: a report of a chosen period, counted from what the Auditor server stores (FR-AUD-09, FR-DASH-03,
// FR-LOG-01).
//
// THE INTERFACE UNDER TEST
//
//	GET /api/report?from=YYYY-MM-DD&to=YYYY-MM-DD   days of India, both in full, at most 366
//
// The answer is the JSON read below. The request is written to the audit log with the period.

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

type reportAnswer struct {
	From, To string
	Made     time.Time
	By       struct {
		UserID string `json:"user_id"`
		Name   string
	}
	Version string
	Checks  []struct {
		Kind                     string
		Run, Matched, Mismatched int
		First, Last              *time.Time
		GapCount                 int `json:"gap_count"`
		Gaps                     []struct{ From, To time.Time }
	}
	CaseChecks int `json:"case_checks"`
	Alerts     []struct {
		Kind  string
		Count int
	}
	Holds []struct {
		Alert    int64
		CaseRef  string `json:"case_ref"`
		Since    time.Time
		Released *time.Time
		Signers  []string
	}
	Incidents []struct {
		Alert              int64
		Cause, Restoration string
	}
	Clock []struct {
		Month   string
		Ended   bool
		Records []struct {
			Source       string
			DifferenceMS int64 `json:"difference_ms"`
			By           string
		}
	}
	Windows []struct{ What string }
	Files   struct {
		RunsFinished int `json:"runs_finished"`
		RunsCut      int `json:"runs_cut"`
		Results      []struct {
			Second bool
			Result string
			Count  int
		}
		Named, Read, Erased int
	}
	Checkpoints struct {
		Count int
		Last  *struct {
			No, Size int64
			Root     string
			Time     time.Time
		}
	}
}

// day is the day of India on the Auditor's clock.
func (s *site) day() string { return s.clk.Now().In(india).Format(time.DateOnly) }

func (p *portal) report(v *visitor, from, to string) (out reportAnswer) {
	p.t.Helper()
	p.get(v, "/api/report?from="+from+"&to="+to, &out)
	return out
}

func TestReport_TheFiguresAgreeWithTheStoredEntries_F6_20(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	dir := s.storeOf(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	from := s.day()
	s.check(t)
	s.clean(t)
	gapFrom := s.clk.Now()
	s.clk.advance(10 * time.Minute) // no comparison for ten minutes
	s.clean(t)
	gapTo := s.clk.Now()
	s.compareClock(t, 2*time.Second)
	if _, err := s.aud.CheckFiles(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	s.tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
	s.compare(t)
	alerts := s.alerts(t)
	s.writeRecord(t, alerts[0].No)
	s.clk.advance(time.Second)

	got := p.report(v, from, s.day())
	number := func(q string, args ...any) (n int) {
		t.Helper()
		if err := s.admin.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got.From != from || got.To != s.day() || got.By.UserID != audittest.AU.ID || got.By.Name == "" || got.Version == "" ||
		!got.Made.Equal(s.clk.Now().Truncate(time.Second)) {
		t.Errorf("head %+v %+v %q %v", got.From, got.By, got.Version, got.Made)
	}
	if len(got.Checks) != 2 || got.Checks[0].Kind != "full" || got.Checks[1].Kind != "quick" {
		t.Fatalf("checks %+v", got.Checks)
	}
	for _, c := range got.Checks {
		run := number(`SELECT count(*) FROM checks WHERE kind = $1`, c.Kind)
		matched := number(`SELECT count(*) FROM checks WHERE kind = $1 AND result = 'match'`, c.Kind)
		if c.Run != run || c.Matched != matched || c.Mismatched != run-matched || c.First == nil || c.Last == nil {
			t.Errorf("%s: %+v, stored %d of which %d matched", c.Kind, c, run, matched)
		}
	}
	quick := got.Checks[1]
	if !slices.ContainsFunc(quick.Gaps, func(g struct{ From, To time.Time }) bool {
		return g.From.Equal(gapFrom) && g.To.Equal(gapTo)
	}) || quick.GapCount != len(quick.Gaps) {
		t.Errorf("gaps %+v, want one from %v to %v", quick.Gaps, gapFrom, gapTo)
	}
	total := 0
	for _, a := range got.Alerts {
		total += a.Count
	}
	if total != number(`SELECT count(*) FROM alerts`) || total == 0 {
		t.Errorf("alerts %+v", got.Alerts)
	}
	if len(got.Holds) != 1 || got.Holds[0].CaseRef != caseA || got.Holds[0].Released != nil || len(got.Holds[0].Signers) != 0 {
		t.Errorf("holds %+v", got.Holds)
	}
	if len(got.Incidents) != 1 || got.Incidents[0].Cause != record.Cause {
		t.Errorf("incidents %+v", got.Incidents)
	}
	if len(got.Clock) != 1 || got.Clock[0].Ended || len(got.Clock[0].Records) != 1 || got.Clock[0].Records[0].DifferenceMS != 2000 {
		t.Errorf("clock %+v", got.Clock)
	}
	if got.Files.RunsFinished != 1 || got.Files.Named != len(released) || got.Files.Read != len(released) || got.Files.Erased != 0 ||
		len(got.Files.Results) != 1 || got.Files.Results[0].Count != number(`SELECT count(*) FROM file_checks WHERE sha256 IS NOT NULL`) {
		t.Errorf("files %+v", got.Files)
	}
	last := got.Checkpoints.Last
	if got.Checkpoints.Count != number(`SELECT count(*) FROM checkpoints`) || last == nil || last.Size != int64(len(s.c.Blocks)) ||
		len(last.Root) != 64 {
		t.Errorf("checkpoints %+v", got.Checkpoints)
	}
	if !slices.ContainsFunc(p.own(v), func(e pageEntry) bool {
		return e.Action == "GET /api/report from "+from+" to "+s.day() && e.UserID == audittest.AU.ID && e.Result == "ok"
	}) {
		t.Errorf("the report is not in the audit log: %+v", p.own(v))
	}
}

func TestReport_AHoldThatWasReleasedNamesWhoSigned_F6_20(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	s.check(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	s.release(t, alert)
	s.clk.advance(time.Second)
	got := p.report(v, audittest.Time.In(india).Format(time.DateOnly), s.day())
	if len(got.Holds) == 0 || got.Holds[0].Released == nil ||
		!slices.Equal(got.Holds[0].Signers, []string{audittest.AU.ID, audittest.LM.ID}) {
		t.Errorf("holds %+v", got.Holds)
	}
}

func TestReport_APartWithoutDataSaysSoAndAMonthWithoutAComparisonIsListed_F6_20(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	s.at(t, time.February, 3)
	v = p.signIn(audittest.AU)
	got := p.report(v, "2027-01-01", "2027-01-31")
	if len(got.Clock) != 1 || got.Clock[0].Month != "2027-01" || !got.Clock[0].Ended || len(got.Clock[0].Records) != 0 {
		t.Errorf("clock %+v", got.Clock)
	}
	for _, c := range got.Checks {
		if c.Run != 0 || c.First != nil || c.GapCount != 1 {
			t.Errorf("%s: %+v, want no check and the whole period as a gap", c.Kind, c)
		}
	}
	if len(got.Alerts) != 0 || len(got.Holds) != 0 || len(got.Incidents) != 0 || len(got.Windows) != 0 ||
		got.Checkpoints.Count != 0 || got.Checkpoints.Last != nil || got.Files.RunsFinished != 0 || got.Files.Read != 0 {
		t.Errorf("%+v", got)
	}
}

func TestReport_IsForTheAuditorAndForAPeriodOfAtMostAYear_F6_20(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	p.want(p.request(nil, "GET", "/api/report?from=2026-12-01&to=2026-12-02", nil), http.StatusUnauthorized, "no session", nil)
	v := p.signIn(audittest.AU)
	for name, query := range map[string]string{
		"no period":            "",
		"no end":               "from=2026-12-01",
		"not a day":            "from=1st&to=2026-12-02",
		"the end before":       "from=2026-12-02&to=2026-12-01",
		"more than a year":     "from=2025-01-01&to=2026-12-01",
		"not begun":            "from=2030-01-01&to=2030-01-02",
		"text for the address": "from=2026-12-01&to=" + strings.Repeat("9", 200),
	} {
		p.want(p.request(v, "GET", "/api/report?"+query, nil), http.StatusBadRequest, name, nil)
	}
}
