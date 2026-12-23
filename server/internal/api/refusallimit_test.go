package api_test

// Attempts that are refused before any password or code is checked can be sent without end, and nothing is removed
// from the audit log, so their entries are limited as those of requests without a session are (M7 security audit,
// A3; FR-LOG-01). An officer who shows the DSC is counted by user, so strangers cannot hide the attempt.

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func countEntries(events []map[string]string, action, result, user string) (n int) {
	for _, e := range events {
		if e["action"] == action && (result == "" || e["result"] == result) && (user == "" || e["user_id"] == user) {
			n++
		}
	}
	return n
}

func TestAuditLog_AttemptsRefusedByTheSignInLimitAreLimited_FR_LOG_01(t *testing.T) {
	e := newSignInEnv(t)
	e.outsiderFails(5, addrA, officer)
	for range 100 {
		e.wantCode(e.outsider(addrA, officer), http.StatusTooManyRequests, "a limited attempt")
	}
	ev := e.events()
	if got := countEntries(ev, "signin", "refused:limit", ""); got != 60 {
		t.Fatalf("%d entries of limited attempts, want 60", got)
	}
	if got := countEntries(ev, "audit.limit", "", ""); got != 1 {
		t.Fatalf("%d entries audit.limit, want 1", got)
	}

	// The officer with the token is counted by user: the strangers' flood does not hide the refusal.
	e.fail(5, addrB, officer)
	e.wantCode(e.attempt(addrA, officer, password), http.StatusTooManyRequests, "the token holder, limited")
	if got := countEntries(e.events(), "signin", "refused:limit", officer); got != 61 {
		t.Fatalf("%d limited attempts of the officer, want 61", got)
	}

	e.advance(time.Minute)
	e.wantCode(e.outsider(addrA, officer), http.StatusTooManyRequests, "a minute later")
	var told []string
	for _, v := range e.events() {
		if v["action"] == "audit.left_out" {
			told = append(told, v["ip"]+" "+v["target"])
		}
	}
	if strings.Join(told, ";") != addrA+" 39 more requests" {
		t.Fatalf("left out: %q", told)
	}
}

func TestAuditLog_ExpiredSetUpsAreLimited_FR_LOG_01(t *testing.T) {
	e := installedEnv(t)
	for range 100 {
		rec := e.post("/api/setup/account/confirm", map[string]any{"setup_id": "gone", "otp": "000000"})
		if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("an unknown set-up: %d", rec.Code)
		}
	}
	ev := e.events()
	if got := countEntries(ev, "account.setup", "", ""); got != 60 {
		t.Fatalf("%d entries of expired set-ups, want 60", got)
	}
	if got := countEntries(ev, "audit.limit", "", ""); got != 1 {
		t.Fatalf("%d entries audit.limit, want 1", got)
	}
}

func TestAuditLog_RefusedInstallationStepsAreLimited_FR_LOG_01(t *testing.T) {
	e := newSetupEnv(t)
	for range 100 {
		rec := e.post("/api/setup/installation/commit", map[string]any{"id": "gone"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("an unknown step: %d, want 400 as before", rec.Code)
		}
	}
	ev := e.events()
	if got := countEntries(ev, "installation", "", ""); got != 60 {
		t.Fatalf("%d entries of refused steps, want 60", got)
	}
	if got := countEntries(ev, "audit.limit", "", ""); got != 1 {
		t.Fatalf("%d entries audit.limit, want 1", got)
	}
}
