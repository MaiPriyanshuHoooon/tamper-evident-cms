package signer_test

// M2 review C8: the idle time is counted by the computer's clock, so a clock that was set back must not keep the
// token unlocked.

import (
	"testing"
	"time"
)

func TestSigner_AClockSetBackLocksTheToken_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	r.pass(-10 * time.Second) // a small correction by the time server
	if !r.tok.isUnlocked() {
		t.Fatal("a small correction locked the token")
	}
	r.pass(-time.Hour)
	if r.tok.isUnlocked() {
		t.Fatal("the token stayed unlocked after the clock was set back")
	}
}
