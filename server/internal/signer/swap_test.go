package signer_test

import (
	"net/http"
	"testing"
)

// The token of a sitting is taken out and the next officer presses Sign in before the program has looked again. The
// old sitting ends (FR-AUTH-05); the sign-in that was asked after the change stays, or the page is told that there
// is no such request.
func TestASignInAskedJustAfterTheTokenChangedIsKept(t *testing.T) {
	r := signedIn(t)
	old := r.bearer
	r.tok.set(func() { r.tok.present = false }) // as Present answers for another token until it is unlocked

	r.bearer = ""
	id := r.askPair(challenge())
	r.ticks(1)
	r.tok.set(func() { r.tok.present = true })

	if w := r.page("GET", "/v1/pair/"+id, nil); w.Code != http.StatusOK {
		t.Fatalf("the sign-in: %d %s", w.Code, w.Body)
	}
	r.bearer = old
	if w := r.postSign([]byte("x")); w.Code != http.StatusUnauthorized {
		t.Fatalf("the sitting of the old token: %d", w.Code)
	}
	r.bearer = ""
	r.confirmPIN(id, pin)
	if a := r.poll("pair", id); a.State != "done" || a.Session == "" {
		t.Fatalf("pairing: state %q", a.State)
	}
}
