package auth_test

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// sigFixture is a stored list plus a signature built the way the ledger keeps
// it: Certs are base64 DER (signer first), CRLs are lower-case hex SHA-256 of
// the list, Sig is standard base64.
type sigFixture struct {
	lists *auth.RevocationLists
	ca    testCA
	o     officer
	msg   []byte
	sig   ledger.Signature
}

func newSigFixture(t *testing.T, kind string, from, to time.Time, revokedOn *time.Time) sigFixture {
	t.Helper()
	lists := newLists(t)
	ca := newCA(t, "Test CA")
	o := ca.issue(t, kind, from, to)
	var entries []x509.RevocationListEntry
	if revokedOn != nil {
		entries = append(entries, revokedAt(o, *revokedOn))
	}
	// The list must have been held at the receipt time the test uses (B4: a list
	// issued after receipt is never used). For a certificate already expired,
	// receipt is inside its validity, so the list is issued when it starts.
	issued := testNow.Add(-time.Hour)
	if to.Before(issued) {
		issued = from
	}
	h, err := lists.Store(context.Background(), ca.crl(t, issued, 1, entries...))
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("block content bytes")
	return sigFixture{lists, ca, o, msg, ledger.Signature{
		By:    "officer-1",
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(ca.cert.Raw)},
		CRLs:  []string{hex.EncodeToString(h[:])},
		Sig:   base64.StdEncoding.EncodeToString(o.sign(t, msg)),
	}}
}

func (f sigFixture) check(s ledger.Signature, msg []byte, at time.Time) error {
	return auth.CheckSignature(context.Background(), f.lists, s, msg, f.ca.pool(), fp(f.o.cert), at)
}

func TestCheckSignature_ValidSignatureVerifies_FR_SIG_01(t *testing.T) {
	for _, kind := range []string{"ec", "rsa"} {
		f := newSigFixture(t, kind, testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
		if err := f.check(f.sig, f.msg, testNow); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

// The exit test of F2.7: the certificate has since expired, but the Auditor
// received the signature while it was in date, so the check still passes.
func TestCheckSignature_StillChecksAfterCertificateExpires_FR_SIG_02(t *testing.T) {
	from, to := testNow.Add(-48*time.Hour), testNow.Add(-24*time.Hour)
	f := newSigFixture(t, "ec", from, to, nil)
	received := testNow.Add(-36 * time.Hour)
	if time.Now().Before(to) {
		t.Fatal("fixture error: certificate must already be expired by the real clock")
	}
	if err := f.check(f.sig, f.msg, received); err != nil {
		t.Fatalf("signature received in the validity window refused after expiry: %v", err)
	}
}

func TestCheckSignature_ReceivedAfterExpiryRefused_FR_SIG_02(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-48*time.Hour), testNow.Add(-24*time.Hour), nil)
	if err := f.check(f.sig, f.msg, testNow); err == nil {
		t.Fatal("signature received after the certificate expired was accepted")
	}
}

func TestCheckSignature_ReceivedBeforeCertificateValidRefused_FR_SIG_02(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(time.Hour), testNow.Add(48*time.Hour), nil)
	if err := f.check(f.sig, f.msg, testNow); err == nil {
		t.Fatal("signature received before the certificate was valid was accepted")
	}
}

func TestCheckSignature_RevokedBeforeReceiptRefused_FR_SIG_02(t *testing.T) {
	rev := testNow.Add(-2 * time.Hour)
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), &rev)
	if err := f.check(f.sig, f.msg, testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("err = %v, want ErrRevoked", err)
	}
}

func TestCheckSignature_RevokedAfterReceiptStillPasses_FR_SIG_02(t *testing.T) {
	rev := testNow.Add(2 * time.Hour)
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), &rev)
	if err := f.check(f.sig, f.msg, testNow); err != nil {
		t.Fatalf("revocation after receipt broke an earlier signature: %v", err)
	}
}

func TestCheckSignature_ChangedContentRefused_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	if err := f.check(f.sig, []byte("block content byteZ"), testNow); err == nil {
		t.Fatal("changed content accepted")
	}
}

func TestCheckSignature_ChangedSignatureRefused_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	raw, _ := base64.StdEncoding.DecodeString(f.sig.Sig)
	raw[len(raw)-1] ^= 0x01
	s := f.sig
	s.Sig = base64.StdEncoding.EncodeToString(raw)
	if err := f.check(s, f.msg, testNow); err == nil {
		t.Fatal("changed signature accepted")
	}
	s.Sig = "not base64 !!"
	if err := f.check(s, f.msg, testNow); err == nil {
		t.Fatal("undecodable signature accepted")
	}
}

func TestCheckSignature_RevocationListNotStoredRefused_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	missing := sha256.Sum256([]byte("a list the Auditor never received"))
	s := f.sig
	s.CRLs = []string{hex.EncodeToString(missing[:])}
	if err := f.check(s, f.msg, testNow); err == nil {
		t.Fatal("signature naming an unknown revocation list accepted")
	}
}

func TestCheckSignature_NoRevocationListNamedRefused_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	for name, crls := range map[string][]string{"empty": {}, "nil": nil} {
		s := f.sig
		s.CRLs = crls
		if err := f.check(s, f.msg, testNow); err == nil {
			t.Errorf("%s: signature with no revocation list accepted", name)
		}
	}
}

func TestCheckSignature_ListFromAnotherIssuerDoesNotCount_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	other := newCA(t, "Other CA")
	h, err := f.lists.Store(context.Background(), other.crl(t, testNow.Add(-time.Hour), 1))
	if err != nil {
		t.Fatal(err)
	}
	s := f.sig
	s.CRLs = []string{hex.EncodeToString(h[:])}
	if err := f.check(s, f.msg, testNow); err == nil {
		t.Fatal("a list from a different issuer satisfied the revocation check")
	}
}

func TestCheckSignature_ChainToOtherRootRefused_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	otherRoot := newCA(t, "Other Root")
	err := auth.CheckSignature(context.Background(), f.lists, f.sig, f.msg, otherRoot.pool(), fp(f.o.cert), testNow)
	if err == nil {
		t.Fatal("chain to an untrusted root accepted")
	}
}

func TestCheckSignature_UnregisteredCertificateRefused_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	other := f.ca.good(t, "ec")
	err := auth.CheckSignature(context.Background(), f.lists, f.sig, f.msg, f.ca.pool(), fp(other.cert), testNow)
	if err == nil {
		t.Fatal("certificate that is not the registered one accepted")
	}
}

func TestCheckSignature_BadChainEncodingRefused_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	for name, certs := range map[string][]string{
		"empty":   {},
		"not b64": {"%%%"},
		"not DER": {base64.StdEncoding.EncodeToString([]byte("junk"))},
	} {
		s := f.sig
		s.Certs = certs
		if err := f.check(s, f.msg, testNow); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
