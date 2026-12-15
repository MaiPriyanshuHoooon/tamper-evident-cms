package users_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// A small test PKI, as in server/internal/auth tests: one root CA that signs
// the officer certificates directly (chain [leaf, root]) and one revocation
// list from that root. Officer certificate number n is the same certificate
// every time it is asked for, so certOf(n) is its real SHA-256 fingerprint.

type officerKey struct {
	cert *x509.Certificate
	key  crypto.Signer
}

type testPKI struct {
	root    *x509.Certificate
	rootKey crypto.Signer
	pool    *x509.CertPool
	crl     []byte
	crlHex  string // lowercase hex SHA-256 of the list, as a signature names it
	mu      sync.Mutex
	officer map[byte]officerKey
}

var (
	pkiOnce sync.Once
	pkiVal  *testPKI
)

func pki() *testPKI {
	pkiOnce.Do(func() {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			panic(err)
		}
		tpl := &x509.Certificate{
			SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Users Test Root"},
			NotBefore: t0.Add(-10 * 365 * 24 * time.Hour), NotAfter: t0.Add(10 * 365 * 24 * time.Hour),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
		if err != nil {
			panic(err)
		}
		root, _ := x509.ParseCertificate(der)
		crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
			Number: big.NewInt(1), ThisUpdate: t0.Add(-time.Hour), NextUpdate: t0.Add(7 * 24 * time.Hour),
		}, root, key)
		if err != nil {
			panic(err)
		}
		h := sha256.Sum256(crl)
		p := x509.NewCertPool()
		p.AddCert(root)
		pkiVal = &testPKI{root: root, rootKey: key, pool: p, crl: crl, crlHex: hex.EncodeToString(h[:]), officer: map[byte]officerKey{}}
	})
	return pkiVal
}

// otherRoots is a pool that does not hold the test root.
func otherRoots(t testing.TB) *x509.CertPool {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Some Other Root"},
		NotBefore: t0.Add(-time.Hour), NotAfter: t0.Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	p := x509.NewCertPool()
	p.AddCert(c)
	return p
}

func (p *testPKI) officerCert(n byte) officerKey {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o, ok := p.officer[n]; ok {
		return o
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(int64(n) + 100), Subject: pkix.Name{CommonName: "Officer"},
		NotBefore: t0.Add(-24 * time.Hour), NotAfter: t0.Add(365 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, p.root, key.Public(), p.rootKey)
	if err != nil {
		panic(err)
	}
	c, _ := x509.ParseCertificate(der)
	o := officerKey{c, key}
	p.officer[n] = o
	return o
}

// sign makes the signature of officer certificate n over msg, filed under name by.
func sign(t testing.TB, n byte, by string, msg []byte) ledger.Signature {
	t.Helper()
	p := pki()
	o := p.officerCert(n)
	d := sha256.Sum256(msg)
	raw, err := o.key.Sign(rand.Reader, d[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signature{
		By: by,
		Certs: []string{
			base64.StdEncoding.EncodeToString(o.cert.Raw),
			base64.StdEncoding.EncodeToString(p.root.Raw),
		},
		CRLs: []string{p.crlHex},
		Sig:  base64.StdEncoding.EncodeToString(raw),
	}
}
