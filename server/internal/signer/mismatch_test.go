package signer_test

// M2 audit S4: an unknown action is not signed.

import "testing"

func TestSigner_RefusesAnActionItDoesNotKnow_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	if w := r.postSign(content(t, "item.vanished", "prao", "318/2026", map[string]any{"items": []any{"A"}})); !refused(w) {
		t.Errorf("status %d, want a refusal", w.Code)
	}
}
