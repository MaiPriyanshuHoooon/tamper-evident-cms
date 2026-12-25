package signer_test

// F2.10 (D-75): the officer signs a new password or authenticator of the own account, and the window says so.

import (
	"strings"
	"testing"
)

func TestSigner_ShowsAndSignsARenewal_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(content(t, "account.renewed", "prao", "", map[string]any{"factor": "password"}))
	page := text(r.window())
	for _, want := range []string{"A new password or authenticator of your own account", "password"} {
		if !strings.Contains(page, want) {
			t.Errorf("the window does not show %q", want)
		}
	}
	r.confirm(id)
}
