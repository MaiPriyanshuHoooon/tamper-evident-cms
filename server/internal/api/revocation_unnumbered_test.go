package api_test

// A list without a number is brought in like any other; nothing shown or signed makes one up (ADR-033).

import (
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// unnumbered is a list of the world's authority without a number, which x509.CreateRevocationList cannot make.
func (w *world) unnumbered(issued time.Time) []byte {
	w.t.Helper()
	ecdsaSHA256 := pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}}
	aki, err := asn1.Marshal(struct {
		ID []byte `asn1:"tag:0"`
	}{w.ca.SubjectKeyId})
	if err != nil {
		w.t.Fatal(err)
	}
	tbs, err := asn1.Marshal(struct {
		Version                int
		Signature              pkix.AlgorithmIdentifier
		Issuer                 asn1.RawValue
		ThisUpdate, NextUpdate time.Time
		Extensions             []pkix.Extension `asn1:"tag:0,explicit"`
	}{1, ecdsaSHA256, asn1.RawValue{FullBytes: w.ca.RawSubject}, issued.UTC().Truncate(time.Second),
		issued.Add(7 * 24 * time.Hour).UTC().Truncate(time.Second),
		[]pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 35}, Value: aki}}})
	if err != nil {
		w.t.Fatal(err)
	}
	sum := sha256.Sum256(tbs)
	sig, err := w.caKey.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		w.t.Fatal(err)
	}
	der, err := asn1.Marshal(struct {
		TBS       asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}{asn1.RawValue{FullBytes: tbs}, ecdsaSHA256, asn1.BitString{Bytes: sig, BitLength: 8 * len(sig)}})
	if err != nil {
		w.t.Fatal(err)
	}
	if crl, err := x509.ParseRevocationList(der); err != nil || crl.Number != nil {
		w.t.Fatalf("the list made for the test: %v", err)
	}
	return der
}

func TestRevocationImport_AListWithoutANumberIsBroughtInAndShownWithoutOne_FR_SIG_03(t *testing.T) {
	w := newWorld(t)
	list := w.unnumbered(w.now.Add(-time.Minute))
	p := w.prepareList(list)
	if s := string(p.Content); strings.Contains(s, `"number"`) || strings.Contains(s, "<nil>") {
		t.Errorf("what is signed speaks of a number: %s", s)
	}
	w.importList(list)
	rec := w.call(uSA, "GET", listsPath, nil)
	var got struct {
		Lists []struct{ Number string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Lists) != 1 || got.Lists[0].Number != "" {
		t.Errorf("the lists shown: %v %s", err, rec.Body)
	}
}
