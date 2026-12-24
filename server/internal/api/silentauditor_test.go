package api_test

// S5 of the security audit of M5: while the Auditor server cannot be asked, every officer's dashboard says that it is
// not known whether a case is on hold. The alerts themselves stay the Lab Manager's.

import "testing"

type dashboardAlert struct {
	Alert *struct {
		Unknown bool   `json:"unknown"`
		Detail  string `json:"detail"`
	} `json:"alert"`
}

func TestDashboard_EveryOfficerIsToldThatHoldsAreNotKnown_FR_ALR_01(t *testing.T) {
	w := newWorld(t)
	cfg := w.config()
	cfg.Auditor = nil
	w.serve(cfg)
	for _, who := range []string{uIO, uLM, uTL, uAN} {
		var d dashboardAlert
		w.get(who, "/api/dashboard", "dashboard", &d)
		if d.Alert == nil || !d.Alert.Unknown || d.Alert.Detail == "" {
			t.Errorf("dashboard of %s: alert %+v, want one that says that holds are not known", who, d.Alert)
		}
	}
}

func TestDashboard_OnlyTheLabManagerGetsTheAlertOfAHold_FR_ADM_02(t *testing.T) {
	w := heldWorld(t)
	for _, who := range []string{uIO, uTL, uAN} {
		var d dashboardAlert
		w.get(who, "/api/dashboard", "dashboard", &d)
		if d.Alert != nil {
			t.Errorf("dashboard of %s holds an alert: %+v", who, d.Alert)
		}
	}
}
