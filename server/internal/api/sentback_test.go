package api_test

// D-77: the pages are told which correction sent the case back to the Team Lead.

import (
	"slices"
	"testing"
)

func TestSentBack_ACorrectionAfterTheTechnicalReviewSaysSo_D77(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	var first int64
	if err := w.super.QueryRow(`SELECT min(n) FROM ledger_blocks WHERE case_ref = $1`, caseA).Scan(&first); err != nil {
		t.Fatal(err)
	}
	correct := func(field, value string) {
		w.apply(caseA, "record.corrected", map[string]any{"block": first, "reason": "Typing mistake",
			"changes": []any{map[string]any{"field": field, "value": value}}}, uIO)
	}
	correct("offence", "Forgery")
	correct("exam_required", "Extract photographs")
	correct("exam_required", "Extract videos") // the case is back already

	var want = []bool{false, true, false}
	var got []bool
	var tl struct {
		Steps []struct {
			Correction *struct {
				SentBack bool `json:"sent_back"`
			}
		}
	}
	w.get(uIO, "/api/cases/timeline"+q(caseA), "timeline", &tl)
	for _, s := range tl.Steps {
		if s.Correction != nil {
			got = append(got, s.Correction.SentBack)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("timeline: %v, want %v", got, want)
	}
	var out struct {
		Status      string `json:"status"`
		Corrections []struct {
			SentBack bool `json:"sent_back"`
		}
	}
	w.json(w.call(uTL, "GET", "/api/cases/record"+q(caseA), nil), &out, "record")
	got = nil
	for _, c := range out.Corrections {
		got = append(got, c.SentBack)
	}
	if out.Status != "tech_review" || !slices.Equal(got, want) {
		t.Errorf("record: %s %v", out.Status, got)
	}
}
