package signer_test

// M2 audit S4: what a fingerprint mismatch says was computed is compared with the picked files, the registered
// value is named as not checked, and an unknown action is not signed.

import (
	"strings"
	"testing"
)

func TestSigner_RefusesAnActionItDoesNotKnow_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	if w := r.postSign(content(t, "item.vanished", "prao", "318/2026", map[string]any{"items": []any{"A"}})); !refused(w) {
		t.Errorf("status %d, want a refusal", w.Code)
	}
}

// otherSum is a fingerprint of no file of the tests.
var otherSum = strings.Repeat("1f", 32)

func mismatch(t *testing.T, entry map[string]any) []byte {
	t.Helper()
	entry["mark"] = "A"
	return content(t, "item.mismatch", "prao", "318/2026", map[string]any{"items": []any{"A"}, "mismatches": []any{entry}})
}

func TestSigner_MismatchNeedsTheFilesTheOfficerHolds_FR_SIG_04(t *testing.T) {
	for name, entry := range map[string]func(string) map[string]any{
		"computed": func(sum string) map[string]any {
			return map[string]any{"kind": "fingerprint", "registered": hashObj(otherSum), "computed": hashObj(sum)}
		},
		"imaged": func(sum string) map[string]any {
			return map[string]any{"kind": "image", "imaged": hashObj(sum), "verified": hashObj(sumABC)}
		},
		"verified": func(sum string) map[string]any {
			return map[string]any{"kind": "image", "imaged": hashObj(sumABC), "verified": hashObj(sum)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := signedIn(t)
			r.pick(writeFile(t, "image.e01", "abc"))
			if w := r.postSign(mismatch(t, entry(strings.Repeat("2e", 32)))); !refused(w) {
				t.Errorf("a value of no picked file: status %d, want a refusal", w.Code)
			}
			// A real mismatch, of the picked file, is signed.
			c := mismatch(t, entry(sumABC))
			id := r.askSign(c)
			r.confirm(id)
			r.signed(id, c)
		})
	}
}

func TestSigner_MismatchNamesTheRegisteredValueAsNotChecked_FR_SIG_04(t *testing.T) {
	const notChecked = "not checked by this program"
	r := signedIn(t)
	r.pick(writeFile(t, "image.e01", "abc"))
	r.askSign(mismatch(t, map[string]any{"kind": "fingerprint", "registered": hashObj(otherSum), "computed": hashObj(sumABC)}))
	page := text(r.window())
	if !strings.Contains(page, otherSum) || strings.Count(page, notChecked) != 1 {
		t.Errorf("the registered value is shown %d times as %q, want once: %s", strings.Count(page, notChecked), notChecked, page)
	}
}
