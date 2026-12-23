package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// under is an issuing authority that root has certified.
func under(t *testing.T, root testCA, name string) testCA {
	t.Helper()
	key := newKey(t, "ec")
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(4711), Subject: pkix.Name{CommonName: name},
		NotBefore: testNow.Add(-365 * 24 * time.Hour), NotAfter: testNow.Add(365 * 24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}, root.cert, key.Public(), root.key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return testCA{cert, key}
}

// An authority that the root has cancelled can no longer make anybody good: its own list says nothing about it.
func TestAnAuthorityCancelledByTheRootRefusesItsOfficers_FR_SIG_02(t *testing.T) {
	ctx := context.Background()
	lists := newLists(t)
	root := newCA(t, "Test Root")
	ca := under(t, root, "Test Issuing CA")
	o := ca.issue(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour))
	roots := root.pool()
	h, err := lists.Store(ctx, ca.crl(t, testNow.Add(-2*time.Hour), 1))
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("block content bytes")
	s := ledger.Signature{By: "officer-1",
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(ca.cert.Raw),
			base64.StdEncoding.EncodeToString(root.cert.Raw)},
		CRLs: []string{hex.EncodeToString(h[:])},
		Sig:  base64.StdEncoding.EncodeToString(o.sign(t, msg))}
	sign := func() error { return auth.CheckSignature(ctx, lists, s, msg, roots, fp(o.cert), testNow) }
	signIn := func() error {
		_, err := auth.CurrentList(ctx, lists.DB, []*x509.Certificate{o.cert, ca.cert}, roots, fp(o.cert), testNow)
		return err
	}
	imports := func() error {
		_, err := auth.JudgeList(ctx, lists, ca.crl(t, testNow.Add(-time.Minute), 9), ca.cert.Raw, roots, testNow)
		return err
	}

	// Without a list of the root nobody is locked out.
	for what, f := range map[string]func() error{"signature": sign, "sign-in": signIn, "import": imports} {
		if err := f(); err != nil {
			t.Fatalf("%s with no list of the root: %v", what, err)
		}
	}
	if ended, err := auth.CheckEnded(ctx, lists, s, roots, testNow, testNow); err != nil || ended {
		t.Fatalf("CheckEnded with no list of the root: %v, %v", ended, err)
	}

	cancelled := root.crl(t, testNow.Add(-time.Hour), 1,
		x509.RevocationListEntry{SerialNumber: ca.cert.SerialNumber, RevocationTime: testNow.Add(-90 * time.Minute)})
	if _, err := lists.Store(ctx, cancelled); err != nil {
		t.Fatal(err)
	}
	if err := sign(); !errors.Is(err, auth.ErrRevoked) || !errors.Is(err, auth.ErrSigner) {
		t.Errorf("signature: %v, want ErrRevoked", err)
	}
	if err := signIn(); err == nil {
		t.Error("sign-in was taken")
	}
	if err := imports(); !errors.Is(err, auth.ErrListIssuer) {
		t.Errorf("import: %v, want ErrListIssuer", err)
	}
	if _, err := auth.CheckEnded(ctx, lists, s, roots, testNow, testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Errorf("CheckEnded: %v, want ErrRevoked", err)
	}
	// Cancelled after the time of saving: the signature stands, and the certificate has ended.
	before := testNow.Add(-100 * time.Minute)
	if ended, err := auth.CheckEnded(ctx, lists, s, roots, before, testNow); err != nil || !ended {
		t.Errorf("cancelled after saving: %v, %v; want ended", ended, err)
	}
}
