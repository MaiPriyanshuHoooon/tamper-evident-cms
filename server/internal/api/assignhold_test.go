package api_test

import (
	"slices"
	"testing"
)

// Every list of the Team Lead says which case is on hold: no step on it can be taken (FR-ALRT-03).
func TestDashboard_TeamLeadIsToldWhichCaseIsOnHoldInEveryList(t *testing.T) {
	w := newWorld(t)
	lists := map[string][2]string{ // the held case and the free one
		"assign": {"401/2026", "402/2026"}, "reassign": {"403/2026", "404/2026"},
		"review": {"405/2026", "406/2026"}, "reseal": {"407/2026", "408/2026"},
	}
	for list, refs := range lists {
		for _, ref := range refs {
			switch list {
			case "assign", "reassign":
				w.register(ref, uIO, caseOpts{})
				w.accept(ref, "urgent")
				if list == "reassign" {
					w.assign(ref, uAN, uAN2)
				}
			case "review":
				w.toTechReview(ref, uIO)
			case "reseal":
				w.toFinalReview(ref, uIO)
				w.release(ref)
			}
		}
		w.hold(refs[0])
	}
	var d map[string]any
	w.json(w.call(uTL, "GET", "/api/dashboard", nil), &d, "dashboard of the Team Lead")
	for list, refs := range lists {
		rows := d[list].([]any)
		held := []string{}
		for _, r := range rows {
			row := r.(map[string]any)
			onHold, said := row["on_hold"].(bool)
			if !said {
				t.Fatalf("%s: case %v says nothing of a hold", list, row["case_ref"])
			}
			if onHold {
				held = append(held, row["case_ref"].(string))
			}
		}
		if len(rows) != 2 || !slices.Equal(held, refs[:1]) {
			t.Errorf("%s: %d cases, on hold %v, want 2 and %s", list, len(rows), held, refs[0])
		}
	}
}
