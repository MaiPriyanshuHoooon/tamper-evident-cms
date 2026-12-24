package signer_test

// The window says in words that a reset of sign-in is signed, and of whom (F2.9, FR-ADM-04, FR-SIG-04).

import (
	"strings"
	"testing"
)

func TestSigner_WindowSaysWhatIsReset_FR_ADM_04_FR_SIG_04(t *testing.T) {
	record := map[string]any{"user_id": "u-an", "name": "Asha Verma", "role": "analyst", "cert_sha256": strings.Repeat("a", 64),
		"active": true, "reason": "Lost phone"}
	for name, c := range map[string]struct {
		action, reset string
		want          []string
	}{
		"password":      {"user.proposed", "password", []string{"Proposal of a password reset", "u-an", "Lost phone", "Password only (password)"}},
		"authenticator": {"user.proposed", "authenticator", []string{"Proposal of an authenticator reset", "Authenticator device only (authenticator)"}},
		"both":          {"user.confirmed", "both", []string{"Confirmation of a reset of password and authenticator", "Password and authenticator device (both)"}},
	} {
		data := map[string]any{"reset": c.reset}
		for k, v := range record {
			data[k] = v
		}
		if c.action == "user.confirmed" {
			data["proposal"] = strings.Repeat("b", 32)
		}
		r := signedIn(t)
		r.askSign(content(t, c.action, "u-sa", "", data))
		page := text(r.window())
		for _, want := range c.want {
			if !strings.Contains(page, want) {
				t.Errorf("%s: the window does not show %q", name, want)
			}
		}
	}
}
