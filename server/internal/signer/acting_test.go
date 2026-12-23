package signer_test

// The window tells the officer that he or she signs for another person, and what an appointment says (FR-AUTH-06,
// FR-SIG-04).

import (
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestSigner_WindowSaysActingFor_FR_AUTH_06_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	raw, err := ledger.Content{Action: "case.accepted", Actor: "u-tl2", Role: "lab_manager", For: "u-lm",
		Case: "318/2026", Data: map[string]any{}, ID: strings.Repeat("a", 32), Time: time.Now().UTC().Truncate(time.Second)}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	r.askSign(raw)
	page := text(r.window())
	for _, want := range []string{"Acting for", "u-lm", "Lab Manager (lab_manager)"} {
		if !strings.Contains(page, want) {
			t.Errorf("the window does not show %q", want)
		}
	}
}

func TestSigner_WindowShowsAnAppointment_FR_AUTH_06_FR_SIG_04(t *testing.T) {
	data := map[string]any{"user_id": "u-an2", "for": "u-tl", "role": "team_lead",
		"from": "2027-01-03T18:30:00Z", "until": "2027-01-08T18:30:00Z"}
	for name, c := range map[string]struct {
		action string
		data   map[string]any
		want   []string
	}{
		"proposal": {"acting.proposed", data, []string{"Proposal of an acting officer", "u-an2", "Acts for (for)",
			"04 Jan 2027, 00:00:00 IST", "09 Jan 2027, 00:00:00 IST", "2027-01-08T18:30:00Z"}},
		"confirmation": {"user.confirmed", data, []string{"Confirmation of an acting officer", "u-tl"}},
		"early end": {"acting.proposed", map[string]any{"ends": "abc"},
			[]string{"end the appointment of an acting officer early", "Appointment that ends early (ends)"}},
	} {
		r := signedIn(t)
		r.askSign(content(t, c.action, "u-sa", "", c.data))
		page := text(r.window())
		for _, want := range c.want {
			if !strings.Contains(page, want) {
				t.Errorf("%s: the window does not show %q", name, want)
			}
		}
	}
}
