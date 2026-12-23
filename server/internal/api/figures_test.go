package api_test

// F10.3 (FR-DASH-04): the Lab Manager's figures.
//
// INTERFACE UNDER TEST
//
//	GET /api/figures?month=YYYY-MM     Lab Manager only. The month is a month of India Standard Time; without one it
//	                                   is the present month by the server's clock. Any other text: 422 invalid.
//	200 {"month": "2026-11",
//	     "turnaround": {"cases": n, "average_seconds": s},
//	     "steps": [{"state", "count", "average_seconds"}],   always the eight states below, in this order
//	     "rejections": [{"unit", "count", "cases": [{"case_ref", "reason", "at"}]}]}   sorted by unit
//
// DEFINITIONS, all from the time of saving and the action of the ledger blocks:
//
//   - turnaround of a case: from the registration or resubmission that was accepted (the last one before
//     case.accepted) to its first report.released. It counts in the month of that release. A case with no release is
//     not counted. A reopening does not count the case again.
//   - time at a step: one stay of a case in a state, from the block that moved it in to the block that moved it out.
//     It counts in the month in which it ended; a stay that has not ended is not counted. States: submitted,
//     accepted, assigned, in_examination, tech_review, final_review, released, resealed. A case sent back to its
//     unit is in no step until it is submitted again.
//   - rejection: one case.rejected block, in the month of the block, under the unit of the version rejected.
//   - no officer is named (the SRS asks for none). Averages are whole seconds, rounded down.

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const caseE = "503/2026"

const unitCyber, unitNarcotics = "Cyber Crime Unit", "Anti Narcotics Unit"

type turnaround struct {
	Cases   int `json:"cases"`
	Average int `json:"average_seconds"`
}

type stepFigure struct {
	State   string `json:"state"`
	Count   int    `json:"count"`
	Average int    `json:"average_seconds"`
}

type rejection struct {
	CaseRef string `json:"case_ref"`
	Reason  string `json:"reason"`
	At      string `json:"at"`
}

type unitRejections struct {
	Unit  string      `json:"unit"`
	Count int         `json:"count"`
	Cases []rejection `json:"cases"`
}

type figures struct {
	Month      string           `json:"month"`
	Turnaround turnaround       `json:"turnaround"`
	Steps      []stepFigure     `json:"steps"`
	Rejections []unitRejections `json:"rejections"`
}

var stepStates = []string{"submitted", "accepted", "assigned", "in_examination", "tech_review", "final_review", "released", "resealed"}

// stepFigures lists the eight states; given holds count and average seconds of those that had a stay.
func stepFigures(given map[string][2]int) (out []stepFigure) {
	for _, s := range stepStates {
		out = append(out, stepFigure{s, given[s][0], given[s][1]})
	}
	return out
}

// signInToday signs the officer in at the real time of the machine: the server ages a session by that clock
// (accounts.go), and the world of these tests stands on fixed days.
func (w *world) signInToday(who string) {
	w.t.Helper()
	tok, sess, err := auth.Sessions{DB: w.app}.Create(w.ctx, who, addrA, time.Now())
	if err != nil {
		w.t.Fatal(err)
	}
	w.logins[who] = &login{tok, sess}
}

func (w *world) figures(month string) (f figures, body string) {
	w.t.Helper()
	w.signInToday(uLM)
	rec := w.call(uLM, "GET", "/api/figures?month="+month, nil)
	w.json(rec, &f, "figures of "+month)
	return f, rec.Body.String()
}

// clockAt moves the clock to a time of 30 November 2026 UTC. India is 5 h 30 min ahead, so its December begins at
// 18:30 UTC on that day.
func (w *world) clockAt(hour, min, sec int) {
	w.now = time.Date(2026, 11, 30, hour, min, sec, 0, time.UTC)
}

func (w *world) registerFor(ref, io, unit string) {
	w.t.Helper()
	d := w.registration(caseOpts{})
	d["case"].(map[string]any)["unit"] = unit
	if _, err := cases.Register(w.ctx, w.app, w.signed(ref, "case.registered", d, io), w.now, w.roots, w.lists); err != nil {
		w.t.Fatalf("register %s: %v", ref, err)
	}
}

func (w *world) reject(ref, why string) {
	w.t.Helper()
	w.apply(ref, "case.rejected", map[string]any{"reason": why}, uLM)
}

// twoMonths is a laboratory's day across the end of November (IST): a case released one second before midnight and
// another at midnight, a case sent back and submitted again, two sent back for good, and one still open.
func twoMonths(t *testing.T) *world {
	t.Helper()
	w := newWorldAt(t, time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))
	w.registerFor(caseA, uIO, unitCyber)
	w.registerFor(caseB, uIO2, unitNarcotics)
	w.registerFor(caseC, uIO, unitCyber)
	w.registerFor(caseE, uIO, unitNarcotics)
	w.clockAt(11, 0, 0)
	w.accept(caseA, "urgent")
	w.reject(caseC, "Seal photograph missing")
	w.reject(caseE, "No request letter")
	w.clockAt(13, 0, 0)
	w.assign(caseA, uAN, uAN)
	w.clockAt(14, 0, 0)
	w.receive(caseA, "M-1", uAN)
	w.clockAt(15, 0, 0)
	w.apply(caseC, "case.resubmitted", w.registration(caseOpts{}), uIO)
	w.clockAt(16, 0, 0)
	w.accept(caseB, "routine")
	w.apply(caseA, "item.imaged", map[string]any{"items": []any{"M-1"}, "imaged": photo(shaABC), "verified": photo(shaABC)}, uAN)
	w.apply(caseA, "report.signed", map[string]any{"items": []any{"M-1"}, "reports": []any{map[string]any{
		"mark": "M-1", "report": photo(shaReport), "log": photo(shaABCD), "tool": "Cellebrite", "tool_version": "7.6"}}}, uAN)
	w.examine(caseA, "M-2", uAN)
	w.clockAt(17, 0, 0)
	w.apply(caseA, "review.approved", releaseList(), uTL)
	w.clockAt(18, 0, 0)
	w.accept(caseC, "urgent")
	w.assign(caseC, uAN2, uAN2)
	w.examine(caseC, "M-1", uAN2)
	w.examine(caseC, "M-2", uAN2)
	w.apply(caseC, "review.approved", releaseList(), uTL)
	w.clockAt(18, 29, 59) // 30 November, 23:59:59 in India
	w.release(caseA)
	w.clockAt(18, 30, 0) // 1 December in India
	w.release(caseC)
	w.registerFor(caseD, uIO2, unitNarcotics)
	w.clockAt(19, 0, 0)
	w.reject(caseD, "Seizure list missing")
	w.clockAt(20, 0, 0)
	w.reseal(caseA, "M-1", "R-3001", uAN)
	w.reseal(caseA, "M-2", "R-3002", uAN)
	w.clockAt(21, 0, 0)
	w.apply(caseA, "items.returned", map[string]any{"items": []any{"M-1", "M-2"},
		"returns":        []any{map[string]any{"mark": "M-1", "seal_no": "R-3001"}, map[string]any{"mark": "M-2", "seal_no": "R-3002"}},
		"handed_over_by": map[string]any{"name": custodian}}, uIO)
	return w
}

var (
	november = figures{Month: "2026-11", Turnaround: turnaround{1, 30599},
		Steps: stepFigures(map[string][2]int{"submitted": {5, 8640}, "accepted": {2, 3600}, "assigned": {2, 1800},
			"in_examination": {2, 3600}, "tech_review": {2, 1800}, "final_review": {1, 5399}}),
		Rejections: []unitRejections{
			{unitNarcotics, 1, []rejection{{caseE, "No request letter", "2026-11-30T11:00:00Z"}}},
			{unitCyber, 1, []rejection{{caseC, "Seal photograph missing", "2026-11-30T11:00:00Z"}}},
		}}
	december = figures{Month: "2026-12", Turnaround: turnaround{1, 12600},
		Steps: stepFigures(map[string][2]int{"submitted": {1, 1800}, "final_review": {1, 1800}, "released": {1, 5401},
			"resealed": {1, 3600}}),
		Rejections: []unitRejections{{unitNarcotics, 1, []rejection{{caseD, "Seizure list missing", "2026-11-30T19:00:00Z"}}}}}
)

func TestFigures_AreCountedByMonthsOfIndiaAndNameNoOfficer_FR_DASH_04(t *testing.T) {
	w := twoMonths(t)
	for _, want := range []figures{november, december} {
		got, body := w.figures(want.Month)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("figures of %s:\n got  %+v\n want %+v", want.Month, got, want)
		}
		for _, o := range w.officers {
			if strings.Contains(body, o.id) || strings.Contains(body, o.name) {
				t.Errorf("the figures of %s name %s", want.Month, o.id)
			}
		}
	}
	// Without a month it is the present one in India: 1 December, although it is still 30 November in UTC.
	var now figures
	w.get(uLM, "/api/figures", "figures of now", &now)
	if now.Month != "2026-12" {
		t.Errorf("month without one = %q", now.Month)
	}
	for _, bad := range []string{"2026-13", "2026-1", "December", "2026-12-01"} {
		w.wantError(w.call(uLM, "GET", "/api/figures?month="+bad, nil), http.StatusUnprocessableEntity, "invalid", "month "+bad)
	}
	// A month in which nothing happened has all its parts, at nought.
	empty, _ := w.figures("2026-10")
	if empty.Turnaround != (turnaround{}) || !reflect.DeepEqual(empty.Steps, stepFigures(nil)) || len(empty.Rejections) != 0 {
		t.Errorf("an empty month: %+v", empty)
	}
}

// fromBlocks works the figures of a month out of the blocks alone, with rules of this test's own for the actions
// that twoMonths takes.
func (w *world) fromBlocks(month string) figures {
	w.t.Helper()
	ist := time.FixedZone("IST", 5*3600+1800)
	rows, err := w.super.Query(`SELECT case_ref, envelope FROM ledger_blocks WHERE case_ref IS NOT NULL ORDER BY n`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	type stay struct {
		state                      string
		since, submitted           time.Time
		unit                       string
		reported, resealed, closed int
		released                   bool
	}
	now := map[string]*stay{}
	sum, count := map[string]int{}, map[string]int{}
	rejected := map[string][]rejection{}
	out := figures{Month: month}
	total := 0
	for rows.Next() {
		var ref string
		var raw []byte
		if err := rows.Scan(&ref, &raw); err != nil {
			w.t.Fatal(err)
		}
		e, err := ledger.ParseEnvelope(raw)
		if err != nil {
			w.t.Fatal(err)
		}
		var c struct {
			Action string
			Data   struct {
				Case    struct{ Unit string }
				Items   []json.RawMessage
				Reason  string
				Returns []json.RawMessage
			}
		}
		// The data of the actions differs in form; what does not fit is not read.
		_ = json.Unmarshal(e.Content, &c)
		s := now[ref]
		if s == nil {
			s = &stay{}
			now[ref] = s
		}
		here := e.SavedAt.In(ist).Format("2006-01") == month
		next := s.state
		switch c.Action {
		case "case.registered", "case.resubmitted":
			next, s.submitted, s.unit = "submitted", e.SavedAt, c.Data.Case.Unit
		case "case.rejected":
			next = "rejected"
			if here {
				rejected[s.unit] = append(rejected[s.unit], rejection{ref, c.Data.Reason, e.SavedAt.UTC().Format("2006-01-02T15:04:05Z")})
			}
		case "case.accepted":
			next = "accepted"
		case "items.assigned":
			next = "assigned"
		case "items.received":
			next = "in_examination"
		case "report.signed":
			if s.reported++; s.reported == 2 {
				next = "tech_review"
			}
		case "review.approved":
			next = "final_review"
		case "report.released":
			next = "released"
			if !s.released && here {
				out.Turnaround.Cases++
				total += int(e.SavedAt.Sub(s.submitted).Seconds())
			}
			s.released = true
		case "items.resealed":
			if s.resealed++; s.resealed == 2 {
				next = "resealed"
			}
		case "items.returned":
			next = "closed"
		}
		if next != s.state {
			if s.state != "" && s.state != "rejected" && here {
				sum[s.state] += int(e.SavedAt.Sub(s.since).Seconds())
				count[s.state]++
			}
			s.state, s.since = next, e.SavedAt
		}
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	if out.Turnaround.Cases > 0 {
		out.Turnaround.Average = total / out.Turnaround.Cases
	}
	given := map[string][2]int{}
	for state, n := range count {
		given[state] = [2]int{n, sum[state] / n}
	}
	out.Steps = stepFigures(given)
	var units []string
	for u := range rejected {
		units = append(units, u)
	}
	slices.Sort(units)
	for _, u := range units {
		out.Rejections = append(out.Rejections, unitRejections{u, len(rejected[u]), rejected[u]})
	}
	return out
}

func TestFigures_MatchTheBlocksAndNotTheWorkingRows_FR_DASH_04(t *testing.T) {
	w := twoMonths(t)
	// Rows changed by hand change no figure.
	w.asSuper("cases", `UPDATE cases SET unit = $1, status = 'closed' WHERE case_ref = $2`, "Another unit", caseC)
	for _, month := range []string{"2026-11", "2026-12"} {
		got, _ := w.figures(month)
		if want := w.fromBlocks(month); !reflect.DeepEqual(got, want) {
			t.Errorf("figures of %s:\n got  %+v\n from the blocks %+v", month, got, want)
		}
	}
}

func TestFigures_AReopenedCaseKeepsItsFirstTurnaroundAndCountsTheWorkDoneAgain_FR_DASH_04_FR_WF_16(t *testing.T) {
	w := newWorldAt(t, time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC))
	w.toFinalReview(caseA, uIO)
	w.advance(time.Hour)
	w.release(caseA)
	w.advance(24 * time.Hour)
	w.signInToday(uLM)
	w.reopen(caseA)
	w.advance(2 * time.Hour)
	w.amendReport(caseA)
	w.releaseAmended(caseA)
	got, _ := w.figures("2026-12")
	if got.Turnaround != (turnaround{1, 3600}) {
		t.Errorf("turnaround %+v, want the first release only", got.Turnaround)
	}
	if len(got.Steps) != 8 {
		t.Fatalf("steps %+v", got.Steps)
	}
	// Two examinations (the first took no time, the second 2 h) and two final reviews (1 h and none).
	if s := got.Steps[3]; s != (stepFigure{"in_examination", 2, 3600}) {
		t.Errorf("%+v", s)
	}
	if s := got.Steps[5]; s != (stepFigure{"final_review", 2, 1800}) {
		t.Errorf("%+v", s)
	}
}
