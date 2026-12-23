package signer_test

// FR-SIG-05, FR-AUTH-05: nothing waits for a PIN or a click after the CMS page has stopped waiting for it, and
// the PIN window's words hold for sign-in and for account set-up.
//
//	POST /v1/cancel/{id}   no bearer (the sign-in has none yet, and a browser's beacon carries none): the ID of a
//	                       request is random and known to its asker only
//	GET  /v1/token         no bearer -> {removed}: true when the token of the last sitting was taken out and nobody
//	                       has paired since, or when no token is in

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func (r *rig) abandon(id string) {
	r.t.Helper()
	w := r.raw("POST", "http://"+addr+"/v1/cancel/"+id, addr, map[string]string{"Origin": cmsOrigin}, nil)
	if !ok(w) {
		r.t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
}

func TestSigner_APageThatLeftLeavesNothingToUnlock_FR_AUTH_05(t *testing.T) {
	r := newRig(t)
	id := r.askPair(challenge())
	r.abandon(id)
	after := r.confirmPIN(id, pin)
	if r.tok.isUnlocked() || r.tok.unlocks != 0 || len(r.tok.signatures()) != 0 {
		t.Fatalf("a PIN typed after the page left reached the token: unlocks %d", r.tok.unlocks)
	}
	if asksPIN(after) {
		t.Fatal("the window still asks for the PIN")
	}
	r.notDone("pair", id)
}

func TestSigner_APairingThatThePageNeverCollectedEnds_FR_AUTH_05(t *testing.T) {
	r := newRig(t)
	id := r.askPair(challenge())
	r.confirmPIN(id, pin) // the page left before it asked for the answer
	r.abandon(id)
	if r.tok.isUnlocked() {
		t.Fatal("the token stayed unlocked with no page holding the sitting")
	}
	r.notDone("pair", id)
}

func TestSigner_ASignatureThatThePageLeftIsNotMade_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	r.pass(31 * time.Minute) // locked: the window asks for the PIN
	before := len(r.tok.signatures())
	id := r.askSign(comment(t))
	r.abandon(id)
	r.confirmPIN(id, pin)
	if r.tok.isUnlocked() || len(r.tok.signatures()) != before {
		t.Fatal("signed or unlocked after the page stopped waiting")
	}
	// The sitting goes on: only that request is gone.
	id = r.askSign(comment(t))
	r.confirmPIN(id, pin)
	if a := r.poll("sign", id); a.State != "done" {
		t.Fatalf("the next signature: state %q", a.State)
	}
}

func TestSigner_CancelNeedsTheCMSOrigin_FR_SIG_05(t *testing.T) {
	r := newRig(t)
	id := r.askPair(challenge())
	w := r.raw("POST", "http://"+addr+"/v1/cancel/"+id, addr, map[string]string{"Origin": "https://evil.example"}, nil)
	if w.Code != 403 {
		t.Fatalf("cancel from another page: %d", w.Code)
	}
	r.confirmPIN(id, pin)
	if a := r.poll("pair", id); a.State != "done" {
		t.Fatalf("state %q", a.State)
	}
}

func (r *rig) tokenRemoved() bool {
	r.t.Helper()
	w := r.raw("GET", "http://"+addr+"/v1/token", addr, map[string]string{"Origin": cmsOrigin}, nil)
	var a struct {
		Removed *bool `json:"removed"`
	}
	if !ok(w) || json.Unmarshal(w.Body.Bytes(), &a) != nil || a.Removed == nil {
		r.t.Fatalf("GET /v1/token: %d %s", w.Code, w.Body)
	}
	return *a.Removed
}

func TestSigner_TellsThePageThatTheTokenWasRemoved_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	if r.tokenRemoved() {
		t.Fatal("removed while the token is in")
	}
	r.tok.set(func() { r.tok.present = false })
	if !r.tokenRemoved() {
		t.Fatal("not told before the program's own tick")
	}
	r.pass(time.Second)
	r.tok.set(func() { r.tok.present = true })
	if !r.tokenRemoved() {
		t.Fatal("a token put back hides that it was removed")
	}
	r.signIn()
	if r.tokenRemoved() {
		t.Fatal("removed after a new sign-in")
	}
	// Signing out is not a removal.
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		t.Fatalf("end: %d", w.Code)
	}
	if r.tokenRemoved() {
		t.Fatal("removed after sign-out")
	}
}

func TestSigner_AskingAboutTheTokenIsNotUse_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	r.pass(29 * time.Minute)
	r.tokenRemoved()
	r.pass(2 * time.Minute)
	if r.tok.isUnlocked() {
		t.Fatal("the page's question kept the token unlocked")
	}
}

func TestSigner_PINWindowWordsHoldForSignInAndSetUp_FR_AUTH_05(t *testing.T) {
	r := newRig(t)
	r.askPair(challenge())
	page := text(r.window())
	for _, want := range []string{"Once you are signed in", "30 minutes idle", "stay signed in", "removing the token"} {
		if !strings.Contains(page, want) {
			t.Errorf("the PIN window does not say %q", want)
		}
	}
}
