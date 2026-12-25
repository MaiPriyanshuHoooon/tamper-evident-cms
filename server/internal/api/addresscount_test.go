package api_test

// M2 audit S6 (FR-AUTH-01): IPv6 addresses are counted by /64, and a full store of challenges does not stop all
// sign-ins.

import (
	"fmt"
	"net/http"
	"testing"
)

const challengePath = "/api/sign-in/challenge"

func TestChallenge_IPv6IsCountedBy64_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	ask := func(addr string) int { return e.send(req{method: "POST", path: challengePath, addr: addr}).Code }
	for i := range 50 {
		e.wantStatus(ask(fmt.Sprintf("[2001:db8:1:2::%x]", i+1)), http.StatusOK, "one of the first 50 of the network")
	}
	e.wantStatus(ask("[2001:db8:1:2:ffff:ffff:ffff:ffff]"), http.StatusTooManyRequests, "the 51st of the same /64")
	e.wantStatus(ask("[2001:db8:1:3::1]"), http.StatusOK, "another /64")
}

func TestChallenge_AFullStoreDropsTheOldestOfTheBusiestAddress_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	ask := func(a int) int {
		return e.send(req{method: "POST", path: challengePath, addr: fmt.Sprintf("10.9.%d.%d", a>>8, a&255)}).Code
	}
	for a := range 200 {
		for range 50 {
			e.wantStatus(ask(a), http.StatusOK, "filling the store")
		}
	}
	e.wantCode(e.attempt(addrB, officer, password), http.StatusNoContent, "a sign-in when 200 addresses have filled the store")
}

func (e *signInEnv) wantStatus(got, want int, what string) {
	e.t.Helper()
	if got != want {
		e.t.Fatalf("%s: status %d, want %d", what, got, want)
	}
}
