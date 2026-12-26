package auth_test

// The CCA's Interoperability Guidelines make the number of a list optional (ADR-033). A list without one is taken,
// and judged by its time of issue alone.

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// unnumbered makes a list with the authority key and no number, which x509.CreateRevocationList cannot make.
func (ca testCA) unnumbered(t *testing.T, thisUpdate time.Time, revoked ...x509.RevocationListEntry) []byte {
	t.Helper()
	ecdsaSHA256 := pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}}
	aki, err := asn1.Marshal(struct {
		ID []byte `asn1:"tag:0"`
	}{ca.cert.SubjectKeyId})
	if err != nil {
		t.Fatal(err)
	}
	var entries []pkix.RevokedCertificate
	for _, r := range revoked {
		entries = append(entries, pkix.RevokedCertificate{SerialNumber: r.SerialNumber, RevocationTime: r.RevocationTime.UTC()})
	}
	tbs, err := asn1.Marshal(struct {
		Version                int
		Signature              pkix.AlgorithmIdentifier
		Issuer                 asn1.RawValue
		ThisUpdate, NextUpdate time.Time
		Revoked                []pkix.RevokedCertificate `asn1:"optional,omitempty"`
		Extensions             []pkix.Extension          `asn1:"tag:0,optional,explicit"`
	}{1, ecdsaSHA256, asn1.RawValue{FullBytes: ca.cert.RawSubject}, thisUpdate.UTC(), thisUpdate.Add(7 * 24 * time.Hour).UTC(),
		entries, []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 35}, Value: aki}}})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(tbs)
	sig, err := ca.key.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	der, err := asn1.Marshal(struct {
		TBS       asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}{asn1.RawValue{FullBytes: tbs}, ecdsaSHA256, asn1.BitString{Bytes: sig, BitLength: 8 * len(sig)}})
	if err != nil {
		t.Fatal(err)
	}
	if crl, err := x509.ParseRevocationList(der); err != nil || crl.Number != nil {
		t.Fatalf("the list made for the test: number %v, %v", crl.Number, err)
	}
	return der
}

func TestJudgeList_AListWithoutANumberIsJudgedByItsTimeAlone_FR_SIG_03(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ca := newCA(t, "Issuing CA")
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	at := func(hoursAgo int) time.Time { return testNow.Add(-time.Duration(hoursAgo) * time.Hour) }
	gone := x509.RevocationListEntry{SerialNumber: big.NewInt(99), RevocationTime: at(30)}

	for name, c := range map[string]struct {
		held, next []byte
		old        bool
	}{
		"none held":                             {nil, ca.unnumbered(t, at(1), gone), false},
		"later than one without a number":       {ca.unnumbered(t, at(2)), ca.unnumbered(t, at(1)), false},
		"the same time as one without a number": {ca.unnumbered(t, at(2)), ca.unnumbered(t, at(2), gone), true},
		"earlier than one without a number":     {ca.unnumbered(t, at(2)), ca.unnumbered(t, at(3)), true},
		"later than one with a number":          {ca.crl(t, at(2), 7), ca.unnumbered(t, at(1)), false},
		"with a number after one without":       {ca.unnumbered(t, at(2)), ca.crl(t, at(1), 1), false},
		"earlier than one with a number":        {ca.crl(t, at(2), 7), ca.unnumbered(t, at(3)), true},
	} {
		lists := newLists(t)
		if c.held != nil {
			if _, err := lists.Store(ctx, c.held); err != nil {
				t.Fatalf("%s: store: %v", name, err)
			}
		}
		_, err := auth.JudgeList(ctx, lists, c.next, ca.cert.Raw, roots, testNow)
		switch {
		case !c.old && err != nil:
			t.Errorf("%s: refused: %v", name, err)
		case c.old && !errors.Is(err, auth.ErrListOld):
			t.Errorf("%s: error %v, want ErrListOld", name, err)
		case err != nil && strings.Contains(err.Error(), "<nil>"):
			t.Errorf("%s: the words of the refusal: %v", name, err)
		}
	}
}
