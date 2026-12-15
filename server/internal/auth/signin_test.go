package auth_test

import (
	"crypto/x509"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const (
	siPassword = "Sup3r-Secret-Pw!"
	siSecretS  = "TOTP-secret-20-bytes!"
)

var siChallenge = []byte("server-challenge-0001")

type signInFixture struct {
	ca      testCA
	off     officer
	roots   *x509.CertPool
	account auth.Account
	attempt auth.Attempt
	now     time.Time
}

func newSignInFixture(t *testing.T) signInFixture {
	t.Helper()
	ca := newCA(t, "Test CA")
	off := ca.good(t, "ec")
	h, err := auth.HashPassword(siPassword)
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte(siSecretS)
	now := testNow
	return signInFixture{
		ca: ca, off: off, roots: ca.pool(), now: now,
		account: auth.Account{
			UserID: "u-1", Active: true, PasswordHash: h, TOTPSecret: secret,
			LastTOTPStep: 0, CertSHA256: fp(off.cert),
		},
		attempt: auth.Attempt{
			Password: siPassword, Code: auth.TOTPCode(secret, now),
			Chain: []*x509.Certificate{off.cert}, Challenge: siChallenge,
			ChallengeSig: off.sign(t, siChallenge),
		},
	}
}

func TestSignIn_AllFactorsGood_FR_AUTH_01(t *testing.T) {
	f := newSignInFixture(t)
	step, err := auth.SignIn(f.account, f.attempt, siChallenge, f.roots, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if step != f.now.Unix()/30 {
		t.Fatalf("step %d", step)
	}
}

func TestSignIn_EachFactorFailsAlone_FR_AUTH_01(t *testing.T) {
	other := newCA(t, "Rogue CA")
	rogueOff := other.good(t, "ec")
	cases := []struct {
		name   string
		reason string
		mod    func(f *signInFixture)
	}{
		{"wrong password", "password", func(f *signInFixture) { f.attempt.Password = "nope" }},
		{"missing password", "password", func(f *signInFixture) { f.attempt.Password = "" }},
		{"wrong code", "code", func(f *signInFixture) { f.attempt.Code = "000000" }},
		{"missing code", "code", func(f *signInFixture) { f.attempt.Code = "" }},
		{"replayed code", "code", func(f *signInFixture) {
			f.account.LastTOTPStep = f.now.Unix() / 30
		}},
		{"missing chain", "certificate", func(f *signInFixture) { f.attempt.Chain = nil }},
		{"untrusted chain", "certificate", func(f *signInFixture) {
			f.attempt.Chain = []*x509.Certificate{rogueOff.cert}
			f.account.CertSHA256 = fp(rogueOff.cert)
			f.attempt.ChallengeSig = rogueOff.sign(t, siChallenge)
		}},
		{"unregistered certificate", "certificate", func(f *signInFixture) {
			f.account.CertSHA256 = [32]byte{1}
		}},
		{"expired certificate", "certificate", func(f *signInFixture) {
			f.now = f.now.Add(10 * 24 * time.Hour)
			f.attempt.Code = auth.TOTPCode(f.account.TOTPSecret, f.now)
		}},
		{"missing signature", "signature", func(f *signInFixture) { f.attempt.ChallengeSig = nil }},
		{"wrong signature", "signature", func(f *signInFixture) {
			f.attempt.ChallengeSig = f.off.sign(t, []byte("a different challenge"))
		}},
		{"inactive account", "inactive", func(f *signInFixture) { f.account.Active = false }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSignInFixture(t)
			c.mod(&f)
			step, err := auth.SignIn(f.account, f.attempt, siChallenge, f.roots, f.now)
			if err == nil {
				t.Fatal("sign-in succeeded")
			}
			if step != 0 {
				t.Errorf("step %d returned on failure", step)
			}
			if !errors.Is(err, auth.ErrSignInRefused) {
				t.Errorf("not ErrSignInRefused: %v", err)
			}
			if got := auth.Reason(err); got != c.reason {
				t.Errorf("reason %q want %q", got, c.reason)
			}
		})
	}
}

func TestSignIn_RefusalDoesNotNameFactor_FR_AUTH_01(t *testing.T) {
	f1 := newSignInFixture(t)
	f1.attempt.Password = "bad"
	f2 := newSignInFixture(t)
	f2.attempt.Code = "000000"
	_, e1 := auth.SignIn(f1.account, f1.attempt, siChallenge, f1.roots, f1.now)
	_, e2 := auth.SignIn(f2.account, f2.attempt, siChallenge, f2.roots, f2.now)
	if e1 == nil || e2 == nil {
		t.Fatal("expected refusals")
	}
	if e1.Error() != e2.Error() {
		t.Fatalf("messages differ and reveal the factor: %q vs %q", e1.Error(), e2.Error())
	}
}

func TestSignIn_ReasonOfOtherErrorIsEmpty_FR_AUTH_01(t *testing.T) {
	if r := auth.Reason(errors.New("x")); r != "" {
		t.Errorf("got %q", r)
	}
	if r := auth.Reason(nil); r != "" {
		t.Errorf("got %q", r)
	}
}

func TestSignIn_ErrorsNeverLeakSecrets_NFR_SEC_01(t *testing.T) {
	mods := []func(f *signInFixture){
		func(f *signInFixture) { f.attempt.Password = siPassword + "x" },
		func(f *signInFixture) { f.attempt.Code = "123456" },
		func(f *signInFixture) { f.attempt.Chain = nil },
		func(f *signInFixture) { f.attempt.ChallengeSig = nil },
		func(f *signInFixture) { f.account.Active = false },
		func(f *signInFixture) { f.account.PasswordHash = "garbage" },
	}
	for i, m := range mods {
		f := newSignInFixture(t)
		m(&f)
		_, err := auth.SignIn(f.account, f.attempt, siChallenge, f.roots, f.now)
		if err == nil {
			t.Fatalf("case %d: succeeded", i)
		}
		msgs := []string{err.Error(), auth.Reason(err)}
		for _, s := range msgs {
			for _, secret := range []string{f.attempt.Password, f.attempt.Code, string(f.account.TOTPSecret), f.account.PasswordHash} {
				if secret != "" && strings.Contains(s, secret) {
					t.Errorf("case %d: %q leaks a secret", i, s)
				}
			}
		}
	}
}
