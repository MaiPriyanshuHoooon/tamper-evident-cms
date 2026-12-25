package api_test

import (
	"testing"
)

// F10.6 (FR-WF-04, FR-WF-16, D-77): the Team Lead finds a reopened case among those whose analyst can be changed.
func TestReopen_TheTeamLeadCanChangeTheAnalystOfAReopenedCase_FR_WF_16_FR_WF_04(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	var dash struct {
		Reassign []struct {
			CaseRef string `json:"case_ref"`
		}
	}
	w.get(uTL, "/api/dashboard", "Team Lead dashboard", &dash)
	if len(dash.Reassign) != 0 {
		t.Fatalf("a released case: %+v", dash.Reassign)
	}
	w.reopen(caseA)
	w.get(uTL, "/api/dashboard", "Team Lead dashboard", &dash)
	if len(dash.Reassign) != 1 || dash.Reassign[0].CaseRef != caseA {
		t.Errorf("a reopened case: %+v", dash.Reassign)
	}
}
