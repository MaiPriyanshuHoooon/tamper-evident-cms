package api_test

// F10.2 (FR-WF-16, FR-DASH-02, FR-AUD-12): a released case is reopened for an amended report. The workflow rules
// are in workflow/reopen_test.go; here is what the pages are given.
//
// INTERFACE UNDER TEST (no new address: case.reopened goes through prepare and commit, Lab Manager only)
//
//	GET /api/cases/record      "reopened": {"reason", "items": [mark]} while the case is reopened, else absent;
//	                           each item: "reopened": true while it is being amended, and "versions":
//	                           [{"version", "sha256", "released_at", "changes"}], one for each released report of
//	                           the item, oldest first; "changes" is absent for version 1. items[].report has
//	                           "changes" when the latest signed report of the item is an amended one
//	GET /api/cases/timeline    the case.reopened step has "reason"; a report step of a reopened item has
//	                           "changes": [{"mark", "changes"}]
//	GET /api/dashboard (IO)    the case row has "reopened": true while reopened; the released report stays listed
//	GET /api/cases/report      the IO gets the last released report, the earlier one until the new one is released

import (
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	textAmended = "Amended examination report: adds the deleted messages."
	// printf '%s' 'Amended examination report: adds the deleted messages.' | sha256sum
	shaAmended = "91546d7aa5b790f9e0fed7fd4381b34491672d425dd8336049d7510d54a03440"

	reopenWhy = "The court asked for the deleted messages also."
	changedIn = "Adds the deleted messages recovered from the image."
)

type amendedRecord struct {
	Status   string
	Reopened *struct {
		Reason string
		Items  []string
	}
	Items []struct {
		Mark, Status string
		Reopened     bool
		Report       *struct{ SHA256, Changes string }
		Versions     []struct {
			Version    int
			SHA256     string
			ReleasedAt string `json:"released_at"`
			Changes    string
		}
	}
}

func (w *world) reopen(ref string) {
	w.t.Helper()
	p := w.prepare(uLM, "case.reopened", ref, map[string]any{"items": []any{"M-1"}, "reason": reopenWhy})
	if rec := w.commit(uLM, w.sig(uLM, p)); rec.Code != 200 {
		w.t.Fatalf("reopen %s: %d %s", ref, rec.Code, rec.Body)
	}
}

func amendedList() map[string]any {
	return map[string]any{"items": []any{
		map[string]any{"mark": "M-1", "report": photo(shaAmended)},
		map[string]any{"mark": "M-2", "report": photo(shaReport)},
	}}
}

// amendReport stores the second report of M-1 and has u-an sign it.
func (w *world) amendReport(ref string) {
	w.t.Helper()
	f, err := w.store.Put(w.ctx, strings.NewReader(textAmended), "application/pdf", 1<<20, w.now)
	if err != nil {
		w.t.Fatal(err)
	}
	if got := hex.EncodeToString(f.SHA256[:]); got != shaAmended {
		w.t.Fatalf("stored %s, want %s", got, shaAmended)
	}
	w.apply(ref, "report.signed", map[string]any{"items": []any{"M-1"}, "reports": []any{map[string]any{
		"mark": "M-1", "report": photo(shaAmended), "log": photo(shaABCD), "tool": "Cellebrite", "tool_version": "7.6",
		"changes": changedIn}}}, uAN)
}

func (w *world) releaseAmended(ref string) {
	w.t.Helper()
	w.apply(ref, "review.approved", amendedList(), uTL)
	w.apply(ref, "report.released", amendedList(), uLM)
}

func (w *world) amendedRecordOf(who, ref string) (out amendedRecord) {
	w.t.Helper()
	w.get(who, "/api/cases/record"+q(ref), "record of "+ref, &out)
	return out
}

func TestReopen_TheRecordShowsEveryReleasedVersionAndWhatChanged_FR_WF_16(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	first := w.now.Format("2006-01-02T15:04:05Z")
	w.advance(time.Minute)

	w.reopen(caseA)
	w.amendReport(caseA)
	r := w.amendedRecordOf(uLM, caseA)
	if r.Status != "tech_review" || r.Reopened == nil || r.Reopened.Reason != reopenWhy || !slices.Equal(r.Reopened.Items, []string{"M-1"}) {
		t.Fatalf("while reopened: status %q, reopened %+v", r.Status, r.Reopened)
	}
	// The new report is not yet released, so it is not yet a version.
	if m1 := r.Items[0]; !m1.Reopened || len(m1.Versions) != 1 || m1.Versions[0].SHA256 != shaReport {
		t.Errorf("M-1 while reopened: %+v", m1)
	}
	// The reviewers read the statement beside the report they are asked to approve.
	if rep := r.Items[0].Report; rep == nil || rep.SHA256 != shaAmended || rep.Changes != changedIn {
		t.Errorf("the report of M-1 to be reviewed: %+v", rep)
	}
	if m2 := r.Items[1]; m2.Reopened {
		t.Errorf("M-2 was not reopened: %+v", m2)
	}

	w.advance(time.Minute)
	w.releaseAmended(caseA)
	second := w.now.Format("2006-01-02T15:04:05Z")
	r = w.amendedRecordOf(uIO, caseA)
	if r.Status != "released" || r.Reopened != nil {
		t.Errorf("after the new release: status %q, reopened %+v", r.Status, r.Reopened)
	}
	m1, m2 := r.Items[0], r.Items[1]
	if m1.Reopened || len(m1.Versions) != 2 || len(m2.Versions) != 1 {
		t.Fatalf("versions: M-1 %+v, M-2 %+v", m1.Versions, m2.Versions)
	}
	v1, v2 := m1.Versions[0], m1.Versions[1]
	if v1.Version != 1 || v1.SHA256 != shaReport || v1.ReleasedAt != first || v1.Changes != "" ||
		v2.Version != 2 || v2.SHA256 != shaAmended || v2.ReleasedAt != second || v2.Changes != changedIn {
		t.Errorf("versions of M-1: %+v then %+v", v1, v2)
	}
}

func TestReopen_TheTimelineShowsTheReasonTheChangeAndTheStepsStillToDo_FR_WF_16_FR_DASH_02(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.reopen(caseA)
	type row struct {
		Step, Action, Reason string
		Changes              []struct{ Mark, Changes string }
	}
	var tl struct {
		Steps     []row
		Remaining []struct{ Step int }
	}
	w.get(uIO, "/api/cases/timeline"+q(caseA), "timeline", &tl)
	last := tl.Steps[len(tl.Steps)-1]
	if last.Action != "Case reopened for an amended report" || last.Reason != reopenWhy {
		t.Errorf("reopen step %+v", last)
	}
	var ahead []int
	for _, s := range tl.Remaining {
		ahead = append(ahead, s.Step)
	}
	if len(ahead) < 3 || !slices.Equal(ahead[:3], []int{7, 8, 9}) {
		t.Errorf("steps ahead %v, want 7, 8, 9 again", ahead)
	}
	w.amendReport(caseA)
	w.get(uIO, "/api/cases/timeline"+q(caseA), "timeline", &tl)
	got := tl.Steps[len(tl.Steps)-1]
	if len(got.Changes) != 1 || got.Changes[0].Mark != "M-1" || got.Changes[0].Changes != changedIn {
		t.Errorf("report step %+v", got)
	}
}

func TestReopen_TheIOSeesItAndKeepsTheOldReportUntilTheNewOneIsReleased_FR_WF_16_FR_AUD_12(t *testing.T) {
	a := releasedAndReceipted(t)
	w := a.world
	w.reopen(caseA)
	w.amendReport(caseA)
	a.deliver()

	var dash struct {
		Cases []struct {
			CaseRef  string `json:"case_ref"`
			Reopened bool
		}
		Reports []struct {
			CaseRef string `json:"case_ref"`
		}
	}
	w.get(uIO, "/api/dashboard", "IO dashboard", &dash)
	if len(dash.Cases) != 1 || !dash.Cases[0].Reopened || len(dash.Reports) != 1 {
		t.Errorf("IO dashboard while reopened: %+v", dash)
	}
	w.fileAnswer(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), textReport, "the released report, not the draft")

	w.releaseAmended(caseA)
	a.deliver()
	dash.Cases[0].Reopened = false
	w.get(uIO, "/api/dashboard", "IO dashboard", &dash)
	if dash.Cases[0].Reopened {
		t.Error("the dashboard still says reopened after the new release")
	}
	w.fileAnswer(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), textAmended, "the amended report")
}
