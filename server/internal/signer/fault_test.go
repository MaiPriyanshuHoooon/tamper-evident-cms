package signer_test

// M2 review C3: only a missing token ends the sign-in. While the driver answers with another error the token is
// locked and nothing is signed; only when the error lasts does the sitting end, and it is not told as a removal.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// faulty is the token whose driver can answer with an error.
type faulty struct {
	*fakeToken
	err error
}

func (f *faulty) Present() (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.fakeToken.Present()
}

func faultyRig(t *testing.T) (*rig, *faulty) {
	t.Helper()
	r := &rig{t: t, tok: newFakeToken(t), now: time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC)}
	f := &faulty{fakeToken: r.tok}
	r.p = newProgram(t, f, r)
	r.signIn()
	return r, f
}

// ticks runs the program's own tick n times, one second apart.
func (r *rig) ticks(n int) {
	r.t.Helper()
	for range n {
		r.mu.Lock()
		r.now = r.now.Add(time.Second)
		now := r.now
		r.mu.Unlock()
		_ = r.p.Tick(now) // the driver's error is returned to main, which logs it
	}
}

func (r *rig) tokenState() (removed, unreadable bool) {
	r.t.Helper()
	w := r.raw("GET", "http://"+addr+"/v1/token", addr, map[string]string{"Origin": cmsOrigin}, nil)
	var a struct{ Removed, Unreadable bool }
	if !ok(w) || json.Unmarshal(w.Body.Bytes(), &a) != nil {
		r.t.Fatalf("GET /v1/token: %d %s", w.Code, w.Body)
	}
	return a.Removed, a.Unreadable
}

var errDriver = errors.New("token: 2 tokens are inserted: leave only one")

func TestSigner_ADriverErrorLocksTheTokenAndKeepsTheSignIn_FR_AUTH_05(t *testing.T) {
	r, f := faultyRig(t)
	f.err = errDriver
	if removed, unreadable := r.tokenState(); removed || unreadable {
		t.Fatalf("one error: removed %v, unreadable %v", removed, unreadable)
	}
	r.ticks(3)
	if r.tok.isUnlocked() {
		t.Fatal("the token stayed unlocked while it could not be read")
	}
	c := comment(t)
	id := r.askSign(c)
	page := text(r.confirmPIN(id, pin))
	r.notDone("sign", id)
	if len(r.tok.signatures()) != 1 || !strings.Contains(page, "nothing is signed") {
		t.Fatalf("signed while the token could not be read:\n%s", page)
	}
	f.err = nil
	r.ticks(1)
	r.confirmPIN(id, pin)
	r.signed(id, c)
	if removed, unreadable := r.tokenState(); removed || unreadable {
		t.Fatal("the error ended the sign-in")
	}
}

func TestSigner_ADriverErrorThatLastsEndsTheSittingInItsOwnWords_FR_AUTH_05(t *testing.T) {
	r, f := faultyRig(t)
	f.err = errDriver
	r.ticks(29)
	if _, unreadable := r.tokenState(); unreadable {
		t.Fatal("ended too early")
	}
	r.ticks(1)
	removed, unreadable := r.tokenState()
	if removed || !unreadable {
		t.Fatalf("removed %v, unreadable %v", removed, unreadable)
	}
	if w := r.postSign(comment(t)); w.Code != 401 {
		t.Fatalf("the sitting goes on: %d", w.Code)
	}
	if page := text(r.window()); !strings.Contains(page, "could not be read") || strings.Contains(page, "removed") {
		t.Fatalf("window:\n%s", page)
	}
	f.err = nil
	r.signIn()
	if removed, unreadable := r.tokenState(); removed || unreadable {
		t.Fatal("still told after a new sign-in")
	}
}

// Errors that come and go do not add up.
func TestSigner_ADriverErrorThatEndsStartsTheCountAgain_FR_AUTH_05(t *testing.T) {
	r, f := faultyRig(t)
	for range 3 {
		f.err = errDriver
		r.ticks(20)
		f.err = nil
		r.ticks(1)
	}
	if _, unreadable := r.tokenState(); unreadable {
		t.Fatal("ended by errors that did not last")
	}
}
