package api_test

// S6 of the security audit of M5: a zero byte in an ID of an address is "not found", not an internal error.

import (
	"net/http"
	"testing"
)

func TestRoutes_AZeroByteInAnIDIsNotFound_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		who, method, path string
		body              any
	}{
		{uIO, "GET", "/api/drafts/a%00b", nil},
		{uIO, "PUT", "/api/drafts/a%00b", map[string]any{"case_ref": "1/2026"}},
		{uIO, "PUT", "/api/drafts/%00/items/A/lock", map[string]any{"kind": "pin", "value": "1234"}},
		{uIO, "PUT", "/api/drafts/a/items/%00/lock", map[string]any{"kind": "pin", "value": "1234"}},
		{uIO, "POST", "/api/drafts/%00/delete", nil},
		{uLM, "POST", "/api/actions/a%00b/refuse", nil},
		{uAN, "POST", "/api/actions/a%00b/reveal", map[string]any{"chain": []string{}, "signature": ""}},
		{uLM, "POST", "/api/actions/%ff/refuse", nil},
		{uLM, "POST", "/api/incidents/%00/release", map[string]any{}},
	} {
		if rec := w.call(c.who, c.method, c.path, c.body); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: %d %q, want 404", c.method, c.path, rec.Code, rec.Body)
		}
	}
}
