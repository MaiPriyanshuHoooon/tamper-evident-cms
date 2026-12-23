package signer

// TLS 1.3 takes an RSA-PSS signature from an RSA key (F6.15). The token signs the handshake with the officer's
// certificate, and a token that cannot make that signature says so.

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// signsOnly is a token with an RSA key that makes no RSA-PSS signature.
type signsOnly struct {
	Token // the calls a handshake does not make
	key   *rsa.PrivateKey
}

func (s signsOnly) Sign(msg []byte) ([]byte, error) {
	d := sha256.Sum256(msg)
	return rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, d[:])
}

type signsPSS struct{ signsOnly }

func (s signsPSS) SignPSS(msg []byte) ([]byte, error) {
	d := sha256.Sum256(msg)
	return rsa.SignPSS(rand.Reader, s.key, crypto.SHA256, d[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
}

func TestCall_AnRSATokenSignsTheHandshake_FR_AUD_12(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "IO"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.PeerCertificates) == 0 || !r.TLS.PeerCertificates[0].Equal(cert) {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAnyClientCert}
	server.StartTLS()
	defer server.Close()
	link := &AuditorLink{URL: server.URL, Fingerprint: sha256.Sum256(server.Certificate().Raw)}
	program := func(tk Token) *Program { return &Program{cfg: Config{Token: tk, Auditor: link}} }

	status, _, tokenErr, err := program(signsPSS{signsOnly{key: key}}).call(http.MethodGet, "/", nil, []*x509.Certificate{cert})
	if status != http.StatusOK || tokenErr != nil || err != nil {
		t.Fatalf("status %d, token %v, %v", status, tokenErr, err)
	}
	_, _, tokenErr, err = program(signsOnly{key: key}).call(http.MethodGet, "/", nil, []*x509.Certificate{cert})
	if err == nil || tokenErr == nil || !strings.Contains(tokenErr.Error(), "cannot make the signature") {
		t.Errorf("a token without RSA-PSS: token %v, %v", tokenErr, err)
	}
}
