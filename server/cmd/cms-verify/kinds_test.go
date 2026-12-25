package main

// M8 F8.9: a list given with -crl that is limited to one kind of certificate judges that kind only.

import (
	"bytes"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestVerify_AListOfOneKindJudgesThatKindOnly_F8_9(t *testing.T) {
	key := audittest.NewECDSA(t)
	certificate := func(tpl, parent *x509.Certificate) *x509.Certificate {
		tpl.NotBefore, tpl.NotAfter = audittest.Time.AddDate(-1, 0, 0), audittest.Time.AddDate(1, 0, 0)
		tpl.BasicConstraintsValid = true
		if parent == nil {
			parent = tpl
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, parent, key.Public(), key)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return cert
	}
	ca := certificate(&x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Verify CA"},
		IsCA: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}, nil)
	leaf := certificate(&x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "Officer"}}, ca)
	b64 := func(c *x509.Certificate) string { return base64.StdEncoding.EncodeToString(c.Raw) }
	blocks := []signedBlock{{name: "blocks/000001.json", e: ledger.Envelope{SavedAt: audittest.Time,
		Signatures: []ledger.Signature{{By: "officer-1", Certs: []string{b64(leaf), b64(ca)}}}}}}
	// An Issuing Distribution Point with one field true: [1] users only, [2] authorities only.
	run := func(tag byte) (bool, string) {
		der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1),
			ThisUpdate: audittest.Time, NextUpdate: audittest.Time.AddDate(0, 0, 7),
			RevokedCertificateEntries: []x509.RevocationListEntry{{SerialNumber: leaf.SerialNumber,
				RevocationTime: audittest.Time.AddDate(0, 0, -1)}},
			ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 28}, Critical: true,
				Value: []byte{0x30, 3, 0x80 | tag, 1, 0xff}}}}, ca, key)
		if err != nil {
			t.Fatal(err)
		}
		crl, err := x509.ParseRevocationList(der)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		v := &verifier{out: &out}
		v.givenLists(t.Context(), []givenList{{"part.crl", der, crl}}, nil, blocks)
		return v.failed, out.String()
	}
	if failed, out := run(1); !failed || !strings.Contains(out, "revoked") {
		t.Errorf("a list of officers' certificates: failed %v\n%s", failed, out)
	}
	if failed, out := run(2); failed || !note(out, "part.crl", "not for the certificates") {
		t.Errorf("a list of authorities' certificates: failed %v\n%s", failed, out)
	}
}
