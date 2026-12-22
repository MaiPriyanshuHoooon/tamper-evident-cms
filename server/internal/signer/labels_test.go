package signer_test

// The window names the fields of what is signed in plain words, with its own labels, and never leaves out or
// renames a field it does not know (F5.3, FR-SIG-04).

import (
	"strings"
	"testing"
)

func TestSigner_WindowNamesFieldsInPlainWords_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	r.askSign(content(t, "case.io_changed", "manager", "318/2026",
		map[string]any{"new_io": "u-io2", "reason": "Transfer", "surprise_field": "SURPRISE"}))
	page := text(r.window())
	for _, want := range []string{
		"Change of Investigating Officer", "New Investigating Officer (new_io)", "u-io2", "Reason (reason)",
		"surprise_field", "SURPRISE", "Analyst (analyst)",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the window does not show %q", want)
		}
	}
}
