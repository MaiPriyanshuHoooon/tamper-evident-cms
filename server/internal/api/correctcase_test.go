package api_test

// D-76: the timeline and the record of a case show the old and the new value of a corrected legal detail.

import (
	"net/http"
	"slices"
	"testing"
)

func TestCorrectedLegalDetails_AreShownWithOldAndNewValue_D76(t *testing.T) {
	w := newWorld(t)
	first := w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.apply(caseA, "record.corrected", map[string]any{"block": first.N, "reason": "Typing mistake", "lab_manager": uLM,
		"changes": []any{
			map[string]any{"field": "court", "value": "Sessions Court"},
			map[string]any{"field": "sections", "value": []any{"BNS 319", "IT Act 66D"}},
		}}, uIO, uLM)

	court := change{Field: "court", Old: "CJM Court", New: "Sessions Court"}
	sections := change{Field: "sections", Old: "BNS 318", New: "BNS 319; IT Act 66D"}
	tl := w.timeline(uIO, caseA)
	if c := tl.Steps[len(tl.Steps)-1].Correction; c == nil || !slices.Equal(c.Changes, []change{court, sections}) {
		t.Errorf("timeline: %+v", c)
	}
	var out struct {
		Corrections []struct {
			Reason, By, At string
			Changes        []change
		}
	}
	rec := w.call(uLM, "GET", "/api/cases/record"+q(caseA), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("record: %d %s", rec.Code, rec.Body)
	}
	w.json(rec, &out, "record")
	if len(out.Corrections) != 1 || out.Corrections[0].Reason != "Typing mistake" || out.Corrections[0].By == "" ||
		out.Corrections[0].At == "" || !slices.Equal(out.Corrections[0].Changes, []change{court, sections}) {
		t.Errorf("record: %+v", out.Corrections)
	}
}
