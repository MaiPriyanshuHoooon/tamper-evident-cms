package api_test

// A new user's certificate comes from a file that the Super Admin picks. The server is given the root only, so
// a file without the certificate of the issuing authority leads nowhere. The refusal must say so: "the rules
// for changing users" sends nobody to the file (installation guide, section 11).

import (
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net/http"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestUserChange_ACertificateFileWithoutTheIssuingAuthorityIsNamedAsSuch_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	sub := (&setupCA{cert: w.ca, key: w.caKey}).issuing(t, "issuing authority")
	k := newKeyPair(t)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(501), Subject: pkix.Name{CommonName: "New Analyst"},
		NotBefore: w.ca.NotBefore, NotAfter: w.ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tpl, sub.cert, k.Public(), sub.key)
	if err != nil {
		t.Fatal(err)
	}
	n := w.blocks()
	rec := w.tryPrepareUser(uSA, propose("an9", "New Analyst", auth.Analyst, [][]byte{der}, true))
	w.wantError(rec, http.StatusUnprocessableEntity, "certificate_chain", "the officer's certificate alone")
	if !strings.Contains(rec.Body.String(), auth.NoIssuerWords[strings.Index(auth.NoIssuerWords, "certificate of"):]) {
		t.Errorf("the words do not name the missing certificate of the issuing authority: %q", rec.Body.String())
	}
	if w.blocks() != n {
		t.Error("a refused proposal saved a block")
	}
}
