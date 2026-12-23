package signer_test

// What the program shows and allows for the two contents of an incident (FR-ALR-04, FR-SIG-04, SDS 7.4, 11).
// hold.released is signed by the Auditor first (on the Auditor server) and then by the Lab Manager (in the main
// app), whose token is not the actor's. incident.restored is signed by the Auditor alone.

import (
	"strings"
	"testing"
)

func releaseData() map[string]any {
	return map[string]any{
		"alert_no": int64(1), "since": "2026-12-09T03:00:00Z", "account": "cms_owner", "session": "4711",
		"cause":       "A seal number was changed in the database.",
		"restoration": "The row was put back.",
		"differences": []any{map[string]any{"table": "items", "key": "M-1", "field": "seal_no",
			"right": "S-1001", "found": "S-9999"}},
	}
}

func TestSigner_AReleaseReadsAsOneAndShowsEverything_FR_ALR_04_FR_SIG_04(t *testing.T) {
	for _, tc := range []struct{ action, name string }{
		{"hold.released", "Hold released (hold.released)"},
		{"incident.restored", "Original restored (incident.restored)"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			r := signedIn(t)
			c := content(t, tc.action, "u-au", "318/2026", releaseData())
			id := r.askSign(c)
			page := text(r.window())
			for _, want := range []string{tc.name, "318/2026", "cms_owner", "4711", "A seal number was changed in the database.",
				"The row was put back.", "seal_no", "S-1001", "S-9999"} {
				if !strings.Contains(page, want) {
					t.Errorf("the window does not show %q", want)
				}
			}
			r.confirm(id)
			r.signed(id, c)
		})
	}
}

// The content of an incident of the whole ledger names no case: the window says what it covers.
func TestSigner_AReleaseOfTheWholeLedgerSaysSo_FR_ALR_04_FR_AUD_13(t *testing.T) {
	r := signedIn(t)
	r.askSign(content(t, "hold.released", "u-au", "", releaseData()))
	if page := strings.ToLower(text(r.window())); !strings.Contains(page, "whole ledger") {
		t.Error("the window does not say that the release is of the whole ledger")
	}
}

func TestSigner_TheLabManagerSignsAReleaseAfterTheAuditor_FR_ALR_04_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	sign := func(c []byte) {
		t.Helper()
		id := r.askSign(c)
		r.confirm(id)
		r.signed(id, c)
	}
	own := func() []byte {
		return content(t, "item.not_examined", "prao", "318/2026", map[string]any{"reason": "r"})
	}
	// A release signed first does not make the Auditor the officer of this sitting.
	release := content(t, "hold.released", "u-au", "318/2026", releaseData())
	sign(release)
	sign(own())
	sign(content(t, "hold.released", "u-au", "318/2026", releaseData()))
	sign(own())
	// Only the release has a second signer.
	if w := r.postSign(content(t, "incident.restored", "u-au", "318/2026", releaseData())); !refused(w) {
		t.Errorf("incident.restored of another officer: status %d, want a refusal", w.Code)
	}
}
