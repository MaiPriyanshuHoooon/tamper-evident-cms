package auth_test

// Sign-in checks the newest revocation list of the certificate's issuer
// (finding S4 of docs/08-reviews/M2-identity.md) and the certificate's KeyUsage
// (the rest of S13). The rule is the one a signature already has (CheckSignature):
// no usable list, or a list past its next update, refuses.

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func (f recFixture) store(t *testing.T, der []byte) {
	t.Helper()
	if _, err := (&auth.RevocationLists{DB: f.app}).Store(context.Background(), der); err != nil {
		t.Fatal(err)
	}
}

// refusedForCertificate signs in and expects a refusal that made no session.
func (f recFixture) refusedForCertificate(t *testing.T) {
	t.Helper()
	token, _, err := f.authenticate("u-1")
	if !errors.Is(err, auth.ErrSignInRefused) || auth.Reason(err) != "certificate" {
		t.Fatalf("sign-in: err %v (reason %q), want a certificate refusal", err, auth.Reason(err))
	}
	if token != "" || f.count(t, "sessions") != 0 || f.count(t, "sign_ins") != 0 {
		t.Fatal("a refused sign-in left a session or a sign-in record")
	}
}

// signedInCA rebuilds the fixture's officer under a CA whose key the test holds,
// so that the test can write that CA's revocation lists. It stores no list.
func signedInCA(t *testing.T) (recFixture, testCA) {
	t.Helper()
	f := newRecFixture(t)
	ca := newCA(t, "Second CA") // another name: the fixture's own list does not cover it
	off := ca.good(t, "ec")
	sum := fp(off.cert)
	if _, err := f.app.Exec(`UPDATE users SET cert_sha256 = $1 WHERE user_id = 'u-1'`, sum[:]); err != nil {
		t.Fatal(err)
	}
	f.off, f.roots = off, ca.pool()
	f.attempt.Chain = []*x509.Certificate{off.cert}
	f.attempt.ChallengeSig = off.sign(t, siChallenge)
	return f, ca
}

func TestAuthenticate_AcceptsWithACurrentList_FR_AUTH_01(t *testing.T) {
	f, ca := signedInCA(t)
	f.store(t, ca.crl(t, testNow.Add(-time.Hour), 1))
	if _, _, err := f.authenticate("u-1"); err != nil {
		t.Fatal(err)
	}
}

func TestAuthenticate_RefusesRevokedCertificate_FR_AUTH_01(t *testing.T) {
	f, ca := signedInCA(t)
	f.store(t, ca.crl(t, testNow.Add(-time.Hour), 2, revokedAt(f.off, testNow.Add(-2*time.Hour))))
	f.refusedForCertificate(t)
}

func TestAuthenticate_OlderListDoesNotUndoARevocation_FR_AUTH_01(t *testing.T) {
	f, ca := signedInCA(t)
	f.store(t, ca.crl(t, testNow.Add(-time.Hour), 2, revokedAt(f.off, testNow.Add(-2*time.Hour))))
	f.store(t, ca.crl(t, testNow.Add(-48*time.Hour), 1)) // stored later, issued earlier
	f.refusedForCertificate(t)
}

func TestAuthenticate_ForgedNewerListDoesNotUndoARevocation_FR_AUTH_01(t *testing.T) {
	f, ca := signedInCA(t)
	f.store(t, ca.crl(t, testNow.Add(-time.Hour), 2, revokedAt(f.off, testNow.Add(-2*time.Hour))))
	forger := newCA(t, "Second CA") // the same name, another key
	f.store(t, forger.crl(t, testNow.Add(-time.Minute), 3))
	f.refusedForCertificate(t)
}

func TestAuthenticate_RefusesWithNoListFromTheIssuer_FR_AUTH_01(t *testing.T) {
	f, _ := signedInCA(t)
	f.refusedForCertificate(t)
}

func TestAuthenticate_RefusesWhenTheNewestListIsPastItsNextUpdate_FR_AUTH_01(t *testing.T) {
	f, ca := signedInCA(t)
	f.store(t, ca.crl(t, testNow.Add(-30*24*time.Hour), 1)) // next update was 23 days ago
	f.refusedForCertificate(t)
}

// A withdrawn token must not use the token holder's own count of attempts.
func TestIdentify_RevokedCertificateIsNotTheToken_FR_AUTH_01(t *testing.T) {
	f, ca := signedInCA(t)
	f.store(t, ca.crl(t, testNow.Add(-time.Hour), 2, revokedAt(f.off, testNow.Add(-2*time.Hour))))
	c, err := f.secrets.Identify(context.Background(), f.app, "u-1", f.attempt, siChallenge, f.roots, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Known || c.HasToken {
		t.Fatalf("caller = %+v, want a known user without a usable token", c)
	}
}

func TestCertificate_LeafKeyUsageMustAllowSigning_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	for _, tc := range []struct {
		name  string
		usage x509.KeyUsage
		isCA  bool
		ok    bool
	}{
		{"digital signature", x509.KeyUsageDigitalSignature, false, true},
		{"non-repudiation", x509.KeyUsageContentCommitment, false, true},
		{"both", x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment, false, true},
		{"encryption only", x509.KeyUsageKeyEncipherment, false, false},
		{"no key usage", 0, false, false},
		{"an authority's certificate", x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := newKey(t, "ec")
			der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
				SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "Officer"},
				NotBefore: testNow.Add(-time.Hour), NotAfter: testNow.Add(time.Hour),
				KeyUsage: tc.usage, IsCA: tc.isCA, BasicConstraintsValid: tc.isCA,
			}, ca.cert, key.Public(), ca.key)
			if err != nil {
				t.Fatal(err)
			}
			cert, err := x509.ParseCertificate(der)
			if err != nil {
				t.Fatal(err)
			}
			err = auth.CheckCertificate([]*x509.Certificate{cert}, ca.pool(), fp(cert), testNow)
			if (err == nil) != tc.ok {
				t.Fatalf("CheckCertificate = %v, want accepted=%v", err, tc.ok)
			}
		})
	}
}
