package auth_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

var testNow = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

type testCA struct {
	cert *x509.Certificate
	key  crypto.Signer
}

type officer struct {
	cert *x509.Certificate
	key  crypto.Signer
}

func newKey(t *testing.T, kind string) crypto.Signer {
	t.Helper()
	switch kind {
	case "rsa":
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		return k
	default:
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
}

func newCA(t *testing.T, name string) testCA {
	t.Helper()
	key := newKey(t, "ec")
	tpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             testNow.Add(-24 * 365 * time.Hour),
		NotAfter:              testNow.Add(24 * 365 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return testCA{c, key}
}

func (ca testCA) issue(t *testing.T, kind string, from, to time.Time) officer {
	t.Helper()
	key := newKey(t, kind)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "Officer Test"},
		NotBefore:    from,
		NotAfter:     to,
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, key.Public(), ca.key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return officer{c, key}
}

func (ca testCA) good(t *testing.T, kind string) officer {
	return ca.issue(t, kind, testNow.Add(-time.Hour), testNow.Add(24*time.Hour))
}

func (ca testCA) pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(ca.cert)
	return p
}

func fp(c *x509.Certificate) [32]byte { return sha256.Sum256(c.Raw) }

func (o officer) sign(t *testing.T, msg []byte) []byte {
	t.Helper()
	d := sha256.Sum256(msg)
	var opts crypto.SignerOpts = crypto.SHA256
	sig, err := o.key.Sign(rand.Reader, d[:], opts)
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func TestCertificate_GoodChainVerifies_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	for _, kind := range []string{"ec", "rsa"} {
		o := ca.good(t, kind)
		if err := auth.CheckCertificate([]*x509.Certificate{o.cert}, ca.pool(), fp(o.cert), testNow); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestCertificate_ChainThroughIntermediate_FR_AUTH_01(t *testing.T) {
	root := newCA(t, "Root")
	interKey := newKey(t, "ec")
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Inter"},
		NotBefore: testNow.Add(-time.Hour * 100), NotAfter: testNow.Add(time.Hour * 100),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, root.cert, interKey.Public(), root.key)
	if err != nil {
		t.Fatal(err)
	}
	ic, _ := x509.ParseCertificate(der)
	inter := testCA{ic, interKey}
	o := inter.good(t, "ec")
	chain := []*x509.Certificate{o.cert, ic}
	if err := auth.CheckCertificate(chain, root.pool(), fp(o.cert), testNow); err != nil {
		t.Fatalf("chain via intermediate refused: %v", err)
	}
	if err := auth.CheckCertificate([]*x509.Certificate{o.cert}, root.pool(), fp(o.cert), testNow); err == nil {
		t.Fatal("accepted without the intermediate")
	}
}

func TestCertificate_WrongRegisteredFingerprintRefused_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	other := ca.good(t, "ec")
	if err := auth.CheckCertificate([]*x509.Certificate{o.cert}, ca.pool(), fp(other.cert), testNow); err == nil {
		t.Fatal("certificate not matching the registered one was accepted")
	}
	if err := auth.CheckCertificate([]*x509.Certificate{o.cert}, ca.pool(), [32]byte{}, testNow); err == nil {
		t.Fatal("zero fingerprint accepted")
	}
}

func TestCertificate_ExpiredRefused_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	o := ca.issue(t, "ec", testNow.Add(-48*time.Hour), testNow.Add(-24*time.Hour))
	if err := auth.CheckCertificate([]*x509.Certificate{o.cert}, ca.pool(), fp(o.cert), testNow); err == nil {
		t.Fatal("expired certificate accepted")
	}
}

func TestCertificate_NotYetValidRefused_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	o := ca.issue(t, "ec", testNow.Add(24*time.Hour), testNow.Add(48*time.Hour))
	if err := auth.CheckCertificate([]*x509.Certificate{o.cert}, ca.pool(), fp(o.cert), testNow); err == nil {
		t.Fatal("not-yet-valid certificate accepted")
	}
}

func TestCertificate_OtherCARefused_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Trusted CA")
	rogue := newCA(t, "Rogue CA")
	o := rogue.good(t, "ec")
	if err := auth.CheckCertificate([]*x509.Certificate{o.cert}, ca.pool(), fp(o.cert), testNow); err == nil {
		t.Fatal("certificate from an untrusted CA accepted")
	}
}

func TestCertificate_EmptyChainRefused_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	if err := auth.CheckCertificate(nil, ca.pool(), [32]byte{}, testNow); err == nil {
		t.Fatal("empty chain accepted")
	}
	if err := auth.CheckCertificate([]*x509.Certificate{}, ca.pool(), [32]byte{}, testNow); err == nil {
		t.Fatal("empty chain accepted")
	}
}

func TestSignature_GoodVerifies_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	msg := []byte("challenge-bytes")
	for _, kind := range []string{"ec", "rsa"} {
		o := ca.good(t, kind)
		if err := auth.VerifySignature(o.cert, msg, o.sign(t, msg)); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestSignature_ChangedMessageOrSignatureRefused_FR_AUTH_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	msg := []byte("challenge-bytes")
	for _, kind := range []string{"ec", "rsa"} {
		o := ca.good(t, kind)
		sig := o.sign(t, msg)
		if err := auth.VerifySignature(o.cert, []byte("challenge-byteZ"), sig); err == nil {
			t.Errorf("%s: changed message accepted", kind)
		}
		bad := append([]byte(nil), sig...)
		bad[len(bad)-1] ^= 0x01
		if err := auth.VerifySignature(o.cert, msg, bad); err == nil {
			t.Errorf("%s: changed signature accepted", kind)
		}
		if err := auth.VerifySignature(o.cert, msg, nil); err == nil {
			t.Errorf("%s: empty signature accepted", kind)
		}
		other := ca.good(t, kind)
		if err := auth.VerifySignature(other.cert, msg, sig); err == nil {
			t.Errorf("%s: signature checked against another key accepted", kind)
		}
	}
}
