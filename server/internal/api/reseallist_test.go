package api_test

// F5.3: the Team Lead's page for naming an analyst for re-sealing needs to know which released cases have a
// device that is still to be re-sealed (FR-WF-18, FR-WF-13). GET /api/dashboard of the Team Lead gains
//
//	"reseal": [{"case_ref", "title"}]   released cases with a device that is reported or not examined

import (
	"slices"
	"testing"
)

func TestDashboard_TheTeamLeadSeesReleasedCasesStillToBeResealed_FR_WF_18(t *testing.T) {
	w := newWorld(t)
	list := func(what string) (refs []string) {
		t.Helper()
		var got struct {
			Reseal []struct {
				Case  string `json:"case_ref"`
				Title string `json:"title"`
			} `json:"reseal"`
		}
		w.get(uTL, "/api/dashboard", what, &got)
		if got.Reseal == nil {
			t.Fatalf("%s: no \"reseal\" list", what)
		}
		for _, c := range got.Reseal {
			if c.Title == "" {
				t.Errorf("%s: %s has no title", what, c.Case)
			}
			refs = append(refs, c.Case)
		}
		return refs
	}
	w.toFinalReview(caseA, uIO)
	if got := list("before release"); len(got) != 0 {
		t.Errorf("before release: %v", got)
	}
	w.release(caseA)
	if got := list("released"); !slices.Equal(got, []string{caseA}) {
		t.Errorf("released: %v", got)
	}
	w.reseal(caseA, "M-1", "R-2001", uAN)
	if got := list("one of two re-sealed"); !slices.Equal(got, []string{caseA}) {
		t.Errorf("one item left: %v", got)
	}
	w.reseal(caseA, "M-2", "R-2002", uAN)
	if got := list("all re-sealed"); len(got) != 0 {
		t.Errorf("nothing left: %v", got)
	}
}
