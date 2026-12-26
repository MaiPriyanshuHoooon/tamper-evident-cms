package api_test

import "testing"

// FR-CASE-05: the legal due date is shown on every queue. The Team Lead's queues are built from the dashboard
// answer, so each of its rows must carry the date.
func TestDashboard_TeamLeadQueuesCarryTheLegalDueDate_FR_CASE_05(t *testing.T) {
	w := dashboardWorld(t)
	const caseTR = "601/2026"
	w.toTechReview(caseTR, uIO)
	var d map[string]any
	w.json(w.call(uTL, "GET", "/api/dashboard", nil), &d, "dashboard of the Team Lead")
	for queue, ref := range map[string]string{"assign": refAccepted, "review": caseTR, "reassign": caseA} {
		var want string
		if err := w.super.QueryRow(`SELECT to_char(due_date, 'YYYY-MM-DD') FROM cases WHERE case_ref = $1`, ref).Scan(&want); err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		var found bool
		rows, _ := d[queue].([]any)
		for _, r := range rows {
			if row := r.(map[string]any); row["case_ref"] == ref {
				found = true
				if row["due_date"] != want {
					t.Errorf("queue %q, case %s: due_date %v, want %s", queue, ref, row["due_date"], want)
				}
			}
		}
		if !found {
			t.Errorf("queue %q does not list case %s: %v", queue, ref, d[queue])
		}
	}
}
