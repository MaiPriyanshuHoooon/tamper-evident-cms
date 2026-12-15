package auth_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// B5: the challenge the signature covers must be the one the server issued
// (expected), not the one the caller sends. A captured (challenge, signature)
// pair from an earlier sign-in must not be replayable.

func TestSignIn_ExpectedChallengeVerifies_FR_AUTH_01(t *testing.T) {
	f := newSignInFixture(t)
	if _, err := auth.SignIn(f.account, f.attempt, siChallenge, f.roots, f.now); err != nil {
		t.Fatal(err)
	}
}

func TestSignIn_ReplayedSignatureOverOldChallengeRefused_FR_AUTH_01(t *testing.T) {
	f := newSignInFixture(t)
	old := []byte("challenge-from-an-earlier-sign-in")
	f.attempt.Challenge = old // captured pair: valid signature over the old challenge
	f.attempt.ChallengeSig = f.off.sign(t, old)
	step, err := auth.SignIn(f.account, f.attempt, siChallenge, f.roots, f.now)
	if err == nil {
		t.Fatal("replayed signature over an old challenge accepted")
	}
	if step != 0 || !errors.Is(err, auth.ErrSignInRefused) || auth.Reason(err) != "signature" {
		t.Fatalf("step %d, err %v, reason %q; want 0, refused, signature", step, err, auth.Reason(err))
	}
}

func TestSignIn_ForeignChallengeRefused_FR_AUTH_01(t *testing.T) {
	f := newSignInFixture(t)
	// The attempt is self-consistent but the server never issued this challenge.
	_, err := auth.SignIn(f.account, f.attempt, []byte("a different server challenge"), f.roots, f.now)
	if err == nil || auth.Reason(err) != "signature" {
		t.Fatalf("err %v reason %q, want refused signature", err, auth.Reason(err))
	}
}

func TestSignIn_EmptyExpectedChallengeRefused_FR_AUTH_01(t *testing.T) {
	for name, expected := range map[string][]byte{"nil": nil, "empty": {}} {
		f := newSignInFixture(t)
		// Even an attempt with an empty challenge and a valid signature over it.
		f.attempt.Challenge = nil
		f.attempt.ChallengeSig = f.off.sign(t, nil)
		_, err := auth.SignIn(f.account, f.attempt, expected, f.roots, f.now)
		if err == nil || auth.Reason(err) != "signature" {
			t.Errorf("%s: err %v reason %q, want refused signature", name, err, auth.Reason(err))
		}
		g := newSignInFixture(t)
		if _, err := auth.SignIn(g.account, g.attempt, expected, g.roots, g.now); err == nil || auth.Reason(err) != "signature" {
			t.Errorf("%s (normal attempt): err %v reason %q, want refused signature", name, err, auth.Reason(err))
		}
	}
}

func TestAuthenticate_ExpectedChallengeSignsIn_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	if _, _, err := f.secrets.Authenticate(context.Background(), f.app, "u-1", f.attempt, siChallenge, recIP, f.roots, f.now); err != nil {
		t.Fatal(err)
	}
}

func TestAuthenticate_ReplayedChallengeRefusedAndRecorded_FR_AUTH_04(t *testing.T) {
	cases := map[string][]byte{
		"foreign expected": []byte("a different server challenge"),
		"empty expected":   nil,
	}
	for name, expected := range cases {
		t.Run(name, func(t *testing.T) {
			f := newRecFixture(t)
			token, _, err := f.secrets.Authenticate(context.Background(), f.app, "u-1", f.attempt, expected, recIP, f.roots, f.now)
			if err == nil || token != "" {
				t.Fatalf("sign-in succeeded (token %q)", token)
			}
			if !errors.Is(err, auth.ErrSignInRefused) || auth.Reason(err) != "signature" {
				t.Fatalf("err %v reason %q, want refused signature", err, auth.Reason(err))
			}
			ev := f.events(t)
			if len(ev) != 1 || !bytes.Contains(ev[0], []byte(`"result":"refused:signature"`)) {
				t.Fatalf("events %q, want one refused:signature", ev)
			}
			if n := f.count(t, "sessions"); n != 0 {
				t.Errorf("%d sessions created on a refusal", n)
			}
			var step int64
			if err := f.app.QueryRow(`SELECT totp_last_step FROM user_secrets WHERE user_id = 'u-1'`).Scan(&step); err != nil {
				t.Fatal(err)
			}
			if step != 0 {
				t.Errorf("TOTP step %d stored on a refusal", step)
			}
		})
	}
}

// N8 (RFC 4226 section 4): a TOTP secret must be at least 128 bits and
// SHOULD be 160 bits. The code refuses anything under 20 bytes.
func TestSetCredentials_ShortTOTPSecretRefused_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	for name, secret := range map[string][]byte{
		"nil":      nil,
		"zero":     {},
		"19 bytes": bytes.Repeat([]byte{7}, 19),
	} {
		if err := f.secrets.SetCredentials(context.Background(), f.app, "u-1", "New-Pw-1111!", secret); err == nil {
			t.Errorf("%s: TOTP secret accepted", name)
		}
	}
	// A refusal must leave the earlier credentials in place.
	if _, _, err := f.authenticate("u-1"); err != nil {
		t.Fatalf("earlier credentials changed by a refused SetCredentials: %v", err)
	}
}

func TestSetCredentials_TwentyByteTOTPSecretAccepted_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	if err := f.secrets.SetCredentials(context.Background(), f.app, "u-1", "New-Pw-1111!", bytes.Repeat([]byte{7}, 20)); err != nil {
		t.Fatal(err)
	}
}
