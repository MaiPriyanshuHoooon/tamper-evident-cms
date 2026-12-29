package signer_test

// Files are picked in the browser (ADR-063). The window shows the fingerprints that are signed and says that this
// program has not read the files (FR-SIG-04).

import (
	"net/http"
	"strings"
	"testing"
)

// SHA-256 of "abc", from FIPS 180-2 appendix B.1.
const sumABC = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// otherSum is a fingerprint of no file of the tests.
var otherSum = strings.Repeat("1f", 32)

const notRead = "This program has not read the files"

// fileActions are the actions that name files, each with two fingerprints.
var fileActions = map[string]func(a, b string) map[string]any{
	"case.registered": func(a, b string) map[string]any {
		return map[string]any{
			"documents": []any{map[string]any{"kind": "request_letter", "name": "l.pdf", "alg": "SHA-256", "sha256": a}},
			"items": []any{map[string]any{"mark": "A", "condition_seized": map[string]any{
				"photographs": []any{hashObj(b)}}}},
		}
	},
	"case.resubmitted": func(a, b string) map[string]any {
		return map[string]any{"documents": []any{hashObj(a), hashObj(b)}}
	},
	"case.accepted": func(a, b string) map[string]any {
		return map[string]any{"items": []any{map[string]any{"mark": "A", "condition_arrived": map[string]any{
			"photographs": []any{hashObj(a), hashObj(b)}}}}}
	},
	"items.received": func(a, b string) map[string]any {
		return map[string]any{"upload": true, "items": []any{"A"}, "receipts": []any{map[string]any{
			"mark": "A", "fingerprint": map[string]any{"computed": hashObj(a), "registered": hashObj(b)}}}}
	},
	"item.imaged": func(a, b string) map[string]any {
		return map[string]any{"items": []any{"A"}, "imaged": hashObj(a), "verified": hashObj(b)}
	},
	"report.signed": func(a, b string) map[string]any {
		return map[string]any{"items": []any{"A"}, "reports": []any{map[string]any{
			"mark": "A", "report": hashObj(a), "log": hashObj(b), "tool": "x", "tool_version": "1"}}}
	},
	"items.resealed": func(a, b string) map[string]any {
		return map[string]any{"items": []any{"A"}, "reseals": []any{map[string]any{
			"mark": "A", "seal_impression": hashObj(a), "condition_resealed": map[string]any{
				"photographs": []any{hashObj(b)}}}}}
	},
	"item.mismatch": func(a, b string) map[string]any {
		return map[string]any{"items": []any{"A"}, "mismatches": []any{map[string]any{
			"mark": "A", "kind": "fingerprint", "registered": hashObj(a), "computed": hashObj(b)}}}
	},
	"report.released": func(a, b string) map[string]any {
		return map[string]any{"reports": []any{map[string]any{"mark": "A", "report": hashObj(a)}, map[string]any{"mark": "B", "report": hashObj(b)}}}
	},
	"review.approved": func(a, b string) map[string]any {
		return map[string]any{"items": []any{map[string]any{"mark": "A", "report": hashObj(a)}, map[string]any{"mark": "B", "report": hashObj(b)}}}
	},
}

func TestSigner_FingerprintsAreShownAsNotReadHere_FR_SIG_04(t *testing.T) {
	for action, data := range fileActions {
		t.Run(action, func(t *testing.T) {
			r := signedIn(t)
			c := content(t, action, "prao", "318/2026", data(sumABC, otherSum))
			id := r.askSign(c)
			page := text(r.window())
			for _, want := range []string{sumABC, otherSum, notRead} {
				if strings.Count(page, want) != 1 {
					t.Errorf("the window shows %q %d times, want once", want, strings.Count(page, want))
				}
			}
			r.confirm(id)
			r.signed(id, c)
		})
	}
}

func TestSigner_ContentWithoutAFileHasNoWordsAboutFiles_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	c := content(t, "items.received", "prao", "318/2026", map[string]any{
		"items": []any{"A"}, "receipts": []any{map[string]any{"mark": "A"}}, "cert_sha256": otherSum})
	id := r.askSign(c)
	if strings.Contains(text(r.window()), notRead) {
		t.Error("the window speaks of files where there is none")
	}
	r.confirm(id)
	r.signed(id, c)
}

// The window has no list of folders and the page gets no file from the program.
func TestSigner_HasNoPicker_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	opens := r.opens()
	if w := r.page("POST", "/v1/files", nil); w.Code != http.StatusNotFound {
		t.Errorf("a request for a file: %d, want 404", w.Code)
	}
	if r.opens() != opens {
		t.Error("the window was opened")
	}
}
