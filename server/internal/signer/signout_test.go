package signer_test

// M2 review C2: signing out ends the sitting also for a page that no longer holds its bearer, after a reload or in
// a second tab.

import (
	"testing"
)

func (r *rig) signOutWithout(bearer, origin string) int {
	r.t.Helper()
	hdr := map[string]string{"Origin": origin}
	if bearer != "" {
		hdr["Authorization"] = "Bearer " + bearer
	}
	return r.raw("POST", "http://"+addr+"/v1/signout", addr, hdr, nil).Code
}

func TestSigner_SigningOutNeedsNoBearer_FR_AUTH_05(t *testing.T) {
	for name, bearer := range map[string]string{"after a reload": "", "with the bearer of an earlier pairing": "old"} {
		t.Run(name, func(t *testing.T) {
			r := signedIn(t)
			if code := r.signOutWithout(bearer, cmsOrigin); code != 204 {
				t.Fatalf("sign out: %d", code)
			}
			if r.tok.isUnlocked() {
				t.Fatal("the token stayed unlocked")
			}
			if w := r.postSign(comment(t)); w.Code != 401 {
				t.Fatalf("the sitting goes on: %d", w.Code)
			}
			if r.tokenRemoved() {
				t.Fatal("signing out is told as a removal")
			}
		})
	}
}

func TestSigner_SigningOutIsForTheCMSPageOnly_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	if code := r.signOutWithout("", "https://evil.example"); code != 403 {
		t.Fatalf("from another page: %d", code)
	}
	if !r.tok.isUnlocked() {
		t.Fatal("another page locked the token")
	}
}

// A sign-in that another tab has just begun is not undone by it.
func TestSigner_SigningOutWithNoSittingLeavesAPairingAlone_FR_AUTH_05(t *testing.T) {
	r := newRig(t)
	id := r.askPair(challenge())
	r.signOutWithout("", cmsOrigin)
	r.confirmPIN(id, pin)
	if a := r.poll("pair", id); a.State != "done" {
		t.Fatalf("pairing: %q", a.State)
	}
}
