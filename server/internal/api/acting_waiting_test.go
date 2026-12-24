package api_test

// M10 review C5 (FR-AUTH-06, FR-ADM-04): a proposal that waits for its confirmation is listed for the page of the
// acting officers, apart from the appointments in force, so that the Super Admin can see that it was made.

import "testing"

func TestActing_AWaitingProposalIsListedAsWaiting_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	type row struct {
		Proposal, Name, From, Until string
		UserID                      string `json:"user_id"`
		ForName                     string `json:"for_name"`
		Ends                        bool
	}
	var list struct{ Appointments, Waiting []row }
	read := func() {
		t.Helper()
		list.Appointments, list.Waiting = nil, nil
		w.get(uSA, "/api/acting", "list", &list)
	}
	from, to := w.istDate(1), w.istDate(2)

	p := w.prepareUser(uSA, appointment(uAN, uTL, from, to))
	w.userSaved(uSA, p)
	read()
	if len(list.Appointments) != 0 || len(list.Waiting) != 1 {
		t.Fatalf("proposed: %+v", list)
	}
	if r := list.Waiting[0]; r.Proposal != p.ID || r.UserID != uAN || r.Name != "Analyst Rao" || r.ForName != "Lead Thomas" ||
		r.From == "" || r.Until == "" || r.Ends {
		t.Errorf("waiting: %+v", r)
	}
	w.userSaved(uLM, w.prepareUser(uLM, confirm(p.ID)))
	read()
	if len(list.Appointments) != 1 || len(list.Waiting) != 0 {
		t.Fatalf("confirmed: %+v", list)
	}

	end := w.prepareUser(uSA, endOf(p.ID))
	w.userSaved(uSA, end)
	read()
	if len(list.Appointments) != 1 || len(list.Waiting) != 1 || !list.Waiting[0].Ends {
		t.Fatalf("early end proposed: %+v", list)
	}
	// A proposal that can no longer be confirmed, because the days are over, is not listed.
	_, over := w.actingTimes(w.now)
	w.at(over)
	read()
	if len(list.Waiting) != 0 {
		t.Errorf("after the days: %+v", list.Waiting)
	}
}
