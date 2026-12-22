package main_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The running server offers the set-up endpoints (M5 F5.6): an installation on
// an empty system needs no other program than cms-server and cms-signer.
func TestServe_OffersTheFirstUsersOnAnEmptySystem_FR_ADM_04(t *testing.T) {
	s := newSite(t)
	s.start(t)
	res, body := s.do(t, "GET", "/api/setup/installation", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/setup/installation: %d %s", res.StatusCode, body)
	}
	var state struct{ Open *bool }
	if err := json.Unmarshal([]byte(body), &state); err != nil || state.Open == nil || !*state.Open {
		t.Fatalf("state %s, want open", body)
	}
	if res, body := s.do(t, "POST", "/api/setup/challenge", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/setup/challenge: %d %s", res.StatusCode, body)
	}
}
