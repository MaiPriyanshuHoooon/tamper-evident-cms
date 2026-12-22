package audittest

// A small signing PKI and the revocation lists, for blocks with real signatures.
// The same shape as the helpers in workflow/pki_test.go and users/pki_test.go,
// which other packages cannot import (they are _test files).

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type officer struct {
	cert *x509.Certificate
	key  crypto.Signer
}

// PKI is one root that signs the officers' certificates directly, and its
// first revocation list (issued an hour before Time, good for a week).
type PKI struct {
	t        testing.TB
	root     *x509.Certificate
	rootKey  *ecdsa.PrivateKey
	Pool     *x509.CertPool // the trusted roots
	CRL      []byte         // the first list, DER
	crlHex   string
	number   int64
	officers map[byte]officer
}

// NewPKI makes a new root and its first list.
func NewPKI(t testing.TB) *PKI {
	t.Helper()
	key := NewECDSA(t)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Auditor Test Root"},
		NotBefore: Time.AddDate(-10, 0, 0), NotAfter: Time.AddDate(10, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	p := &PKI{t: t, root: root, rootKey: key, Pool: x509.NewCertPool(), officers: map[byte]officer{}}
	p.Pool.AddCert(root)
	p.FirstListUntil(Time.Add(7 * 24 * time.Hour))
	return p
}

// FirstListUntil replaces the first list, the one every signature names, by one
// with this next-update date. Call it before anything is signed or stored.
func (p *PKI) FirstListUntil(nextUpdate time.Time) {
	p.t.Helper()
	p.CRL = p.ListUntil(Time.Add(-time.Hour), nextUpdate)
	p.crlHex = ListHash(p.CRL)
}

// ListHash is the name of a list in a signature: its SHA-256 in hex.
func ListHash(der []byte) string {
	h := sha256.Sum256(der)
	return hex.EncodeToString(h[:])
}

// List makes a revocation list issued at thisUpdate that withdraws the given entries.
func (p *PKI) List(thisUpdate time.Time, revoked ...x509.RevocationListEntry) []byte {
	p.t.Helper()
	return p.ListUntil(thisUpdate, Time.Add(7*24*time.Hour), revoked...)
}

// ListUntil is List with its own next-update date.
func (p *PKI) ListUntil(thisUpdate, nextUpdate time.Time, revoked ...x509.RevocationListEntry) []byte {
	p.t.Helper()
	p.number++
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
		Number: big.NewInt(p.number), ThisUpdate: thisUpdate, NextUpdate: nextUpdate,
		RevokedCertificateEntries: revoked,
	}, p.root, p.rootKey)
	if err != nil {
		p.t.Fatal(err)
	}
	return der
}

// Revoked is the list entry that withdraws officer certificate n at the time given.
func (p *PKI) Revoked(n byte, at time.Time) x509.RevocationListEntry {
	return x509.RevocationListEntry{SerialNumber: p.officer(n).cert.SerialNumber, RevocationTime: at}
}

// Issue makes officer certificate n valid until notAfter. Call it before the
// certificate is first used (registered or signed with).
func (p *PKI) Issue(n byte, notAfter time.Time) {
	p.t.Helper()
	if _, ok := p.officers[n]; ok {
		p.t.Fatalf("certificate %d is already issued", n)
	}
	key := NewECDSA(p.t)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(int64(n) + 100), Subject: pkix.Name{CommonName: "Officer"},
		NotBefore: Time.Add(-24 * time.Hour), NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, p.root, key.Public(), p.rootKey)
	if err != nil {
		p.t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		p.t.Fatal(err)
	}
	p.officers[n] = officer{cert, key}
}

func (p *PKI) officer(n byte) officer {
	p.t.Helper()
	if _, ok := p.officers[n]; !ok {
		p.Issue(n, Time.AddDate(1, 0, 0))
	}
	return p.officers[n]
}

// Sign is the signature of officer certificate n over msg, filed under name by.
func (p *PKI) Sign(n byte, by string, msg []byte) ledger.Signature {
	p.t.Helper()
	o := p.officer(n)
	d := sha256.Sum256(msg)
	raw, err := o.key.Sign(rand.Reader, d[:], crypto.SHA256)
	if err != nil {
		p.t.Fatal(err)
	}
	return ledger.Signature{
		By:    by,
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(p.root.Raw)},
		CRLs:  []string{p.crlHex},
		Sig:   base64.StdEncoding.EncodeToString(raw),
	}
}

func (p *PKI) certHex(n byte) string {
	p.t.Helper()
	h := sha256.Sum256(p.officer(n).cert.Raw)
	return hex.EncodeToString(h[:])
}

// StoreList puts a revocation list into the database given, as at installation.
func StoreList(t testing.TB, conn *sql.DB, der []byte) {
	t.Helper()
	if _, err := (&auth.RevocationLists{DB: conn}).Store(context.Background(), der); err != nil {
		t.Fatalf("store revocation list: %v", err)
	}
}
