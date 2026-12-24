package api_test

// An item that a resubmitted case leaves out keeps its row, marked "removed" (FR-WF-02). It is not part of the case
// any more: nothing is offered for it and no step waits for it (M5 C6).

import (
	"slices"
	"testing"
)

func TestLists_ARemovedItemIsInNoList_FR_WF_02_FR_DASH_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.apply(caseA, "case.rejected", map[string]any{"reason": "Item M-2 belongs to another case"}, uLM)
	data := w.registration(caseOpts{})
	data["items"] = data["items"].([]any)[:1]
	w.apply(caseA, "case.resubmitted", data, uIO)
	accepted := acceptance("urgent", shaABC)
	accepted["items"] = accepted["items"].([]any)[:1]
	w.apply(caseA, "case.accepted", accepted, uLM)

	marks := func(who, path string) (out []string) {
		var v struct {
			Items  []struct{ Mark string }
			Assign []struct{ Items []struct{ Mark string } }
		}
		w.get(who, path, path+" of "+who, &v)
		for _, i := range v.Items {
			out = append(out, i.Mark)
		}
		for _, c := range v.Assign {
			for _, i := range c.Items {
				out = append(out, i.Mark)
			}
		}
		return out
	}
	if got := marks(uTL, "/api/dashboard"); !slices.Equal(got, []string{"M-1"}) {
		t.Errorf("offered for assignment: %v, want M-1 only", got)
	}
	if got := marks(uLM, "/api/cases/record"+q(caseA)); !slices.Equal(got, []string{"M-1"}) {
		t.Errorf("items of the case: %v, want M-1 only", got)
	}

	w.apply(caseA, "items.assigned", assignment(uAN, ""), uTL)
	w.receive(caseA, "M-1", uAN)
	w.apply(caseA, "item.imaged", map[string]any{"items": []any{"M-1"}, "imaged": photo(shaABC), "verified": photo(shaABC)}, uAN)
	var story struct{ Remaining []struct{ Step int } }
	w.get(uLM, "/api/cases/timeline"+q(caseA), "timeline", &story)
	if len(story.Remaining) == 0 || story.Remaining[0].Step != 7 {
		t.Errorf("remaining %+v: the report is next, nothing waits for the removed item", story.Remaining)
	}
}
