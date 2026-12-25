package api_test

// M2 audit S2 (FR-ADM-04): the officer is told that the certificate was replaced, with its new fingerprint.

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// newCertificate gives the officer a new key and certificate, not yet registered, and returns its fingerprint.
func (w *world) newCertificate(id string) string {
	w.t.Helper()
	o := w.officers[id]
	o.key = newKeyPair(w.t)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(999), Subject: pkix.Name{CommonName: o.name},
		NotBefore: w.ca.NotBefore, NotAfter: w.ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, leaf, w.ca, o.key.Public(), w.caKey)
	if err != nil {
		w.t.Fatal(err)
	}
	o.der = der
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

func TestMe_NamesAReplacedCertificate_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	told := func() string {
		var me struct {
			NewCert string `json:"account_changed_new_cert"`
		}
		w.advance(time.Minute)
		delete(w.logins, uIO2)
		w.get(uIO2, "/api/me", "me", &me)
		return me.NewCert
	}
	told()
	w.advance(time.Hour)
	w.changeUser(uIO2, auth.Analyst, true)
	if got := told(); got != "" {
		t.Fatalf("a change of role names a new certificate %q", got)
	}
	w.advance(time.Hour)
	want := w.newCertificate(uIO2)
	w.changeUser(uIO2, auth.Analyst, true)
	if got := told(); got != want {
		t.Fatalf("told of the certificate %q, want %q", got, want)
	}
}
