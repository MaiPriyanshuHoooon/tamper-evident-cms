package api_test

import (
	"slices"
	"testing"
)

// A case waiting for its analyst that is on hold is listed as on hold: no step on it can be taken (FR-ALRT-03).
func TestDashboard_TeamLeadIsToldWhichCaseToAssignIsOnHold(t *testing.T) {
	w := newWorld(t)
	for _, ref := range []string{caseA, caseB} {
		w.register(ref, uIO, caseOpts{})
		w.accept(ref, "urgent")
	}
	w.hold(caseA)
	rec := w.call(uTL, "GET", "/api/dashboard", nil)
	var d struct {
		Assign []struct {
			CaseRef string `json:"case_ref"`
			OnHold  *bool  `json:"on_hold"`
		}
	}
	w.json(rec, &d, "dashboard of the Team Lead")
	held := []string{}
	for _, c := range d.Assign {
		if c.OnHold == nil {
			t.Fatalf("case %s says nothing of a hold", c.CaseRef)
		}
		if *c.OnHold {
			held = append(held, c.CaseRef)
		}
	}
	if len(d.Assign) != 2 || !slices.Equal(held, []string{caseA}) {
		t.Errorf("%d cases to assign, on hold %v, want 2 and %s", len(d.Assign), held, caseA)
	}
}
