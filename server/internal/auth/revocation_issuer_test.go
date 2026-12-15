package auth_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// store keeps a DER list and returns its hash as the hex string a ledger
// signature names.
func (f sigFixture) store(t *testing.T, der []byte) string {
	t.Helper()
	h, err := f.lists.Store(context.Background(), der)
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h[:])
}

func (f sigFixture) naming(crls ...string) ledger.Signature {
	s := f.sig
	s.CRLs = crls
	return s
}

// B3: the issuer used for the revocation check must be the certificate in the
// verified path that signed the leaf, not whatever sits at chain[1].
func TestCheckSignature_DecoyIntermediateCannotHideRevocation_FR_SIG_01(t *testing.T) {
	for name, decoyName := range map[string]string{"different name": "Decoy CA", "same name": "Test CA"} {
		t.Run(name, func(t *testing.T) {
			rev := testNow.Add(-2 * time.Hour)
			f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), &rev)
			decoy := newCA(t, decoyName) // attacker controlled; not the leaf's issuer
			clean := f.store(t, decoy.crl(t, testNow.Add(-time.Hour), 1))
			s := f.naming(clean)
			s.Certs = []string{
				base64.StdEncoding.EncodeToString(f.o.cert.Raw),
				base64.StdEncoding.EncodeToString(decoy.cert.Raw),
				base64.StdEncoding.EncodeToString(f.ca.cert.Raw),
			}
			// Only the decoy's clean list is named: no list from the real issuer.
			if err := f.check(s, f.msg, testNow); err == nil {
				t.Fatal("a list signed by a decoy intermediate satisfied the revocation check")
			}
			// The real issuer's revoking list is stored; naming it alongside the decoy's must refuse.
			s.CRLs = append(s.CRLs, f.sig.CRLs[0])
			if err := f.check(s, f.msg, testNow); !errors.Is(err, auth.ErrRevoked) {
				t.Fatalf("err = %v, want ErrRevoked", err)
			}
		})
	}
}

// sha returns the hash bytes of the fixture's first named list.
func sha(t *testing.T, f sigFixture) []byte {
	t.Helper()
	raw, err := hex.DecodeString(f.sig.CRLs[0])
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCheckSignature_DecoyBeforeIssuerInChainStillChecksRealIssuer_FR_SIG_01(t *testing.T) {
	rev := testNow.Add(-2 * time.Hour)
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), &rev)
	decoy := newCA(t, "Decoy CA")
	s := f.sig // names the real issuer's list, which revokes the leaf
	s.Certs = []string{
		base64.StdEncoding.EncodeToString(f.o.cert.Raw),
		base64.StdEncoding.EncodeToString(decoy.cert.Raw),
		base64.StdEncoding.EncodeToString(f.ca.cert.Raw),
	}
	if err := f.check(s, f.msg, testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("err = %v, want ErrRevoked", err)
	}
}

func TestCheckSignature_CleanChainWithExtraCertificateStillPasses_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-time.Hour), testNow.Add(24*time.Hour), nil)
	decoy := newCA(t, "Decoy CA")
	s := f.sig
	s.Certs = []string{
		base64.StdEncoding.EncodeToString(f.o.cert.Raw),
		base64.StdEncoding.EncodeToString(decoy.cert.Raw),
		base64.StdEncoding.EncodeToString(f.ca.cert.Raw),
	}
	if err := f.check(s, f.msg, testNow); err != nil {
		t.Fatalf("clean signature with an unused extra certificate refused: %v", err)
	}
}

// A forged list that carries the real issuer's name but is signed by another
// key is never used, even when it is newer.
func TestCheckSignature_ForgedNewerListIgnored_FR_SIG_01(t *testing.T) {
	rev := testNow.Add(-2 * time.Hour)
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), &rev)
	forger := newCA(t, "Test CA") // same name, different key
	f.store(t, forger.crl(t, testNow.Add(-time.Minute), 9))
	if err := f.check(f.sig, f.msg, testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("err = %v, want ErrRevoked", err)
	}
}

// B4: the check uses the newest stored list from the verified issuer that was
// issued at or before receivedAt, whichever list the block names.
func TestCheckSignature_NewerListRevokingCertificateWinsOverNamedOlderList_FR_SIG_02(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), nil)
	f.store(t, f.ca.crl(t, testNow.Add(-30*time.Minute), 2, revokedAt(f.o, testNow.Add(-20*time.Minute))))
	// f.sig names only the older, clean list.
	if err := f.check(f.sig, f.msg, testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("err = %v, want ErrRevoked", err)
	}
}

func TestCheckSignature_ListIssuedAfterReceiptNotUsed_FR_SIG_02(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), nil)
	f.store(t, f.ca.crl(t, testNow.Add(time.Hour), 2, revokedAt(f.o, testNow.Add(-2*time.Hour))))
	if err := f.check(f.sig, f.msg, testNow); err != nil {
		t.Fatalf("a list issued after receipt changed the result: %v", err)
	}
}

func TestCheckSignature_OnlyListIssuedAfterReceiptIsNoList_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), nil)
	late := f.store(t, f.ca.crl(t, testNow.Add(time.Hour), 2))
	if err := f.check(f.naming(late), f.msg, testNow); err == nil {
		t.Fatal("check passed with no list issued at or before receipt")
	}
}

func TestCheckSignature_StaleNewestListRefused_FR_SIG_02(t *testing.T) {
	// fixture list: issued 10 days before receipt, next update 3 days before receipt.
	lists := newLists(t)
	ca := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	h, err := lists.Store(context.Background(), ca.crl(t, testNow.Add(-10*24*time.Hour), 1))
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("block content bytes")
	s := ledger.Signature{
		By:    "officer-1",
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(ca.cert.Raw)},
		CRLs:  []string{hex.EncodeToString(h[:])},
		Sig:   base64.StdEncoding.EncodeToString(o.sign(t, msg)),
	}
	err = auth.CheckSignature(context.Background(), lists, s, msg, ca.pool(), fp(o.cert), testNow)
	if err == nil {
		t.Fatal("a list whose NextUpdate is before receipt was accepted")
	}
}

func TestCheckSignature_StaleNamedListButFreshNewestPasses_FR_SIG_02(t *testing.T) {
	lists := newLists(t)
	ca := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	old, err := lists.Store(context.Background(), ca.crl(t, testNow.Add(-10*24*time.Hour), 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lists.Store(context.Background(), ca.crl(t, testNow.Add(-time.Hour), 2)); err != nil {
		t.Fatal(err)
	}
	msg := []byte("block content bytes")
	s := ledger.Signature{
		By:    "officer-1",
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(ca.cert.Raw)},
		CRLs:  []string{hex.EncodeToString(old[:])},
		Sig:   base64.StdEncoding.EncodeToString(o.sign(t, msg)),
	}
	if err := auth.CheckSignature(context.Background(), lists, s, msg, ca.pool(), fp(o.cert), testNow); err != nil {
		t.Fatalf("fresh newest list should decide, got %v", err)
	}
}

// Still required (FR-SIG-01): the block must name at least one list from the
// verified issuer, even when a newer clean list is stored.
func TestCheckSignature_MustNameListFromIssuerEvenIfNewestStored_FR_SIG_01(t *testing.T) {
	f := newSigFixture(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour), nil)
	f.store(t, f.ca.crl(t, testNow.Add(-time.Minute), 2))
	other := newCA(t, "Other CA")
	foreign := f.store(t, other.crl(t, testNow.Add(-time.Hour), 1))
	for name, crls := range map[string][]string{"none": nil, "foreign only": {foreign}} {
		if err := f.check(f.naming(crls...), f.msg, testNow); err == nil {
			t.Errorf("%s: accepted without naming a list from the issuer", name)
		}
	}
}
