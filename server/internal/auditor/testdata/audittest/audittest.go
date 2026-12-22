// Package audittest holds the helpers the auditor and feed tests share: the
// Auditor's own test database, its key, test certificates and a chain of blocks.
// Only tests import it (it lies under testdata, so ./... does not build it).
package audittest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/hex"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Time is the fixed time of the fake Auditor clock.
var Time = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// Clock is the Auditor's fake clock. It reads a fraction of a second past T, as
// a real clock does; receipts carry whole seconds.
type Clock struct{ T time.Time }

// Now is the clock function given to auditor.New.
func (c *Clock) Now() time.Time { return c.T.Add(500 * time.Millisecond) }

// NewDB creates an empty database, prepared as on the Auditor server
// (auditor.Bootstrap and the Auditor's own migrations, never db.Bootstrap),
// and returns its URL and an admin connection.
func NewDB(t testing.TB) (string, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	adm, err := sql.Open("pgx", dbtest.AdminURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { adm.Close() })
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := "cms_aud_test_" + hex.EncodeToString(b)
	if _, err := adm.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatalf("create Auditor test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := adm.Exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Errorf("drop test database %s: %v", name, err)
		}
	})
	u := dbtest.WithDatabase(t, dbtest.AdminURL(t), name)
	conn, err := sql.Open("pgx", u)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	// Accounts belong to the whole test server: the same lock dbtest takes.
	lock, err := adm.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err := lock.ExecContext(ctx, `SELECT pg_advisory_lock(hashtext('cms test server'))`); err != nil {
		t.Fatal(err)
	}
	err = auditor.Bootstrap(ctx, conn)
	if _, uerr := lock.ExecContext(ctx, `SELECT pg_advisory_unlock(hashtext('cms test server'))`); uerr != nil {
		t.Fatal(uerr)
	}
	if err != nil {
		t.Fatalf("auditor.Bootstrap: %v", err)
	}
	if err := db.Migrate(ctx, conn, auditor.Migrations); err != nil {
		t.Fatalf("migrate the Auditor database: %v", err)
	}
	return u, conn
}

// KeyFile writes a new ECDSA P-256 private key as PKCS#8 PEM with mode 0600 and
// returns its path and public half.
func KeyFile(t testing.TB) (string, *ecdsa.PrivateKey) {
	t.Helper()
	k := NewECDSA(t)
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "auditor.key")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, k
}

// NewECDSA makes a P-256 key.
func NewECDSA(t testing.TB) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// Key loads a new Auditor signing key through auditor.LoadKey.
func Key(t testing.TB) *auditor.Key {
	t.Helper()
	path, _ := KeyFile(t)
	k, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatalf("auditor.LoadKey: %v", err)
	}
	return k
}

// Cert is a self-signed test certificate for 127.0.0.1 and its SHA-256
// fingerprint (over the DER bytes).
type Cert struct {
	TLS  tls.Certificate
	Leaf *x509.Certificate
	FP   [32]byte
}

// NewCert makes a certificate usable as a TLS server or client certificate.
func NewCert(t testing.TB, name string) Cert {
	t.Helper()
	k := NewECDSA(t)
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return Cert{TLS: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k, Leaf: leaf}, Leaf: leaf, FP: sha256.Sum256(der)}
}

// ServeTLS serves h on 127.0.0.1 with the given TLS configuration.
func ServeTLS(t testing.TB, h http.Handler, cfg *tls.Config) *httptest.Server {
	t.Helper()
	ts := httptest.NewUnstartedServer(h)
	ts.TLS = cfg
	ts.Config.ErrorLog = log.New(io.Discard, "", 0) // refused handshakes are expected
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return ts
}

// Chain builds a ledger in memory, block after block, as the main server would.
type Chain struct {
	t      testing.TB
	Blocks []ledger.Block
	seq    map[string]int64
}

// NewChain starts an empty chain.
func NewChain(t testing.TB) *Chain { return &Chain{t: t, seq: map[string]int64{}} }

// Content returns canonical content for a case ("" for none).
func Content(t testing.TB, caseRef, note string) []byte {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ledger.Content{
		Action: "evidence.add", Actor: "officer-1", Case: caseRef,
		Data: map[string]any{"note": note}, ID: id, Role: "io", Time: Time,
	}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Envelope returns the envelope that would follow the chain, for the case given.
// The signature is a placeholder: checking it is F6.2.
func (c *Chain) Envelope(caseRef, note string) ledger.Envelope {
	c.t.Helper()
	e := ledger.Envelope{
		N: int64(len(c.Blocks)) + 1, Content: Content(c.t, caseRef, note), SavedAt: Time,
		Signatures: []ledger.Signature{{By: "officer-1", Certs: []string{"AAAA"}, CRLs: []string{"BBBB"}, Sig: "CCCC"}},
	}
	if len(c.Blocks) > 0 {
		e.Prev = c.Blocks[len(c.Blocks)-1].Code
	}
	if caseRef != "" {
		e.CaseSeq = c.seq[caseRef] + 1
	}
	return e
}

// Block turns an envelope into a block without adding it to the chain.
func (c *Chain) Block(e ledger.Envelope) ledger.Block {
	c.t.Helper()
	b, err := ledger.NewBlock(e)
	if err != nil {
		c.t.Fatal(err)
	}
	return b
}

// Add appends the next block for the case and returns it.
func (c *Chain) Add(caseRef string) ledger.Block {
	c.t.Helper()
	b := c.Block(c.Envelope(caseRef, "n"))
	c.Blocks = append(c.Blocks, b)
	if caseRef != "" {
		c.seq[caseRef]++
	}
	return b
}
