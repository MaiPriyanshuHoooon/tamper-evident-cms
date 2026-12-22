package signer_test

// F5.9 (FR-WF-09, FR-SIG-05): a further signer of an action signs content whose actor is the first officer. The
// sitting stays bound to the officer of his or her own contents.

import "testing"

func TestSigner_AFurtherSignerSignsAContentThatNamesTheFirstOfficer_FR_WF_09(t *testing.T) {
	r := signedIn(t)
	sign := func(c []byte) {
		t.Helper()
		id := r.askSign(c)
		r.confirm(id)
		r.signed(id, c)
	}
	of := func(action, actor string, data map[string]any) []byte {
		return content(t, action, actor, "318/2026", data)
	}
	own := func(actor string) []byte { return of("item.not_examined", actor, map[string]any{"reason": "r"}) }
	several := [][]byte{
		of("case.io_changed", "manager", map[string]any{"new_io": "prao", "reason": "r"}),
		of("item.reassigned", "lead", map[string]any{"items": []any{"A"}, "analyst": "prao"}),
		of("record.corrected", "officer", map[string]any{"lab_manager": "prao", "reason": "r"}),
	}
	// Before and after the officer's own first signature.
	sign(several[0])
	sign(own("prao"))
	for _, c := range several {
		sign(c)
	}
	// What has one signer is still only for the officer of the sitting.
	for name, c := range map[string][]byte{
		"another officer's action":          own("manager"),
		"a correction with one signer":      of("record.corrected", "officer", map[string]any{"reason": "r"}),
		"an empty name of a second officer": of("record.corrected", "officer", map[string]any{"lab_manager": "", "reason": "r"}),
	} {
		if w := r.postSign(c); !refused(w) {
			t.Errorf("%s: status %d, want a refusal", name, w.Code)
		}
	}
}
