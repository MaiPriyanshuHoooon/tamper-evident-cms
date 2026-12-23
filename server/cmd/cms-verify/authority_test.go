package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// A package carries the lists of the issuing authorities only. Where an officer's authority is not itself the
// root, the check says that no list of the root was looked at, and judges one given with -crl.
func TestVerify_SaysWhenNoListOfTheRootWasLookedAt_FR_SIG_02(t *testing.T) {
	certify := func(serial int64, name string, ca bool, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
		key := audittest.NewECDSA(t)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name},
			NotBefore: audittest.Time.AddDate(-1, 0, 0), NotAfter: audittest.Time.AddDate(1, 0, 0),
			IsCA: ca, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
		signer := parentKey
		if parent == nil {
			parent, signer = tpl, key
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, parent, key.Public(), signer)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return cert, key
	}
	root, rootKey := certify(1, "Verify Root", true, nil, nil)
	ca, caKey := certify(2, "Verify Issuing CA", true, root, rootKey)
	leaf, _ := certify(3, "Officer", false, ca, caKey)
	b64 := func(c *x509.Certificate) string { return base64.StdEncoding.EncodeToString(c.Raw) }
	blocks := []signedBlock{{name: "blocks/000001.json", e: ledger.Envelope{SavedAt: audittest.Time,
		Signatures: []ledger.Signature{{By: "officer-1", Certs: []string{b64(leaf), b64(ca), b64(root)}}}}}}
	list := func(revoked ...x509.RevocationListEntry) givenList {
		der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1),
			ThisUpdate: audittest.Time, NextUpdate: audittest.Time.AddDate(0, 0, 7),
			RevokedCertificateEntries: revoked}, root, rootKey)
		if err != nil {
			t.Fatal(err)
		}
		crl, err := x509.ParseRevocationList(der)
		if err != nil {
			t.Fatal(err)
		}
		return givenList{"root.crl", der, crl}
	}
	run := func(given ...givenList) (bool, string) {
		var out bytes.Buffer
		v := &verifier{out: &out}
		v.givenLists(t.Context(), given, nil, blocks)
		return v.failed, out.String()
	}

	failed, out := run()
	if failed || !note(out, "no list", "Verify Root") || strings.Count(out, "NOTE: ") != 1 {
		t.Errorf("without a list of the root: failed %v\n%s", failed, out)
	}
	if failed, out := run(list()); failed || out != "" {
		t.Errorf("with a list of the root: failed %v\n%s", failed, out)
	}
	cancels := list(x509.RevocationListEntry{SerialNumber: ca.SerialNumber, RevocationTime: audittest.Time.AddDate(0, 0, -1)})
	if failed, out := run(cancels); !failed || !strings.Contains(out, "Verify Issuing CA") {
		t.Errorf("an authority that the root cancelled: failed %v\n%s", failed, out)
	}
}
