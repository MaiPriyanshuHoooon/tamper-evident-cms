package workflow_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// Test helpers: a small PKI and the installation of users, copied from
// cases/register_test.go (only what these tests need). Code review N10 already
// flags the duplicated test PKI; when a shared helper package exists, replace this file.

var now = time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)

type officerKey struct {
	cert *x509.Certificate
	key  crypto.Signer
}

type testPKI struct {
	root    *x509.Certificate
	rootKey crypto.Signer
	pool    *x509.CertPool
	crl     []byte
	crlHex  string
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
			SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Workflow Test Root"},
			NotBefore: now.Add(-10 * 365 * 24 * time.Hour), NotAfter: now.Add(10 * 365 * 24 * time.Hour),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
		if err != nil {
			panic(err)
		}
		root, _ := x509.ParseCertificate(der)
		crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
			Number: big.NewInt(1), ThisUpdate: now.Add(-time.Hour), NextUpdate: now.Add(7 * 24 * time.Hour),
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
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(365 * 24 * time.Hour),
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
		By:    by,
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(p.root.Raw)},
		CRLs:  []string{p.crlHex},
		Sig:   base64.StdEncoding.EncodeToString(raw),
	}
}

func certHex(n byte) string {
	c := sha256.Sum256(pki().officerCert(n).cert.Raw)
	return hex.EncodeToString(c[:])
}

type actor struct {
	ID   string
	Role auth.Role
	Cert byte
}

// One user of each role; the signature and the actor's registered certificate are real.
// Since F4.2 each action is refused unless the actor's role may take it (SDS 10.3).
var (
	sa = actor{"u-sa", auth.SuperAdmin, 1}
	lm = actor{"u-lm", auth.LabManager, 2}
	au = actor{"u-au", auth.Auditor, 3}
	io = actor{"u-io", auth.IO, 30}
	tl = actor{"u-tl", auth.TeamLead, 31}
	an = actor{"u-an", auth.Analyst, 32}
	// an2 is a second analyst, for the tests where items of one case go to different analysts (F4.4).
	an2 = actor{"u-an2", auth.Analyst, 33}
)

type env struct {
	t     *testing.T
	app   *sql.DB
	super *sql.DB // the database owner, only to drop the working rows in rebuild tests
	lists *auth.RevocationLists
	ctx   context.Context
	store *storage.Store
}

func userSigned(t testing.TB, action string, a actor, data map[string]any) (ledger.Signed, string) {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	content, err := ledger.Content{Action: action, Actor: a.ID, Data: data, ID: id, Role: string(a.Role), Time: now}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{sign(t, a.Cert, a.ID, content)}}, id
}

func (e env) userBlock(action string, a actor, data map[string]any) string {
	e.t.Helper()
	s, id := userSigned(e.t, action, a, data)
	if _, err := users.Save(e.ctx, e.app, s, now, pki().pool, e.lists); err != nil {
		e.t.Fatalf("%s by %s: %v", action, a.ID, err)
	}
	return id
}

func userRec(a actor, name string) map[string]any {
	return map[string]any{"user_id": a.ID, "name": name, "role": string(a.Role), "cert_sha256": certHex(a.Cert), "active": true}
}

// parallel holds the tests already marked to run side by side.
var parallel sync.Map

// newEnv makes an empty test database with the installation sequence and one io user.
// Each test has its own database and store, so the tests of this package run side by side.
func newEnv(t *testing.T) env {
	t.Helper()
	if _, again := parallel.LoadOrStore(t, true); !again {
		t.Parallel() // allowed once per test; some tests make two databases
	}
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	if _, err := (&auth.RevocationLists{DB: super}).Store(context.Background(), pki().crl); err != nil {
		t.Fatal(err)
	}
	e := env{t: t, super: super, app: app, lists: &auth.RevocationLists{DB: app}, ctx: context.Background(),
		store: &storage.Store{Dir: t.TempDir(), DB: app}}
	e.storePhotos()
	p1 := e.userBlock("user.proposed", sa, userRec(sa, "Super Admin"))
	p2 := e.userBlock("user.proposed", lm, userRec(lm, "Lab Manager"))
	p3 := e.userBlock("user.proposed", sa, userRec(au, "Auditor"))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p3})
	e.userBlock("user.confirmed", au, map[string]any{"proposal": p1})
	e.userBlock("user.confirmed", au, map[string]any{"proposal": p2})
	p4 := e.userBlock("user.proposed", sa, userRec(io, "Investigating Officer"))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p4})
	p5 := e.userBlock("user.proposed", sa, userRec(tl, "Team Lead"))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p5})
	p6 := e.userBlock("user.proposed", sa, userRec(an, "Analyst"))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p6})
	p7 := e.userBlock("user.proposed", sa, userRec(an2, "Analyst Two"))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p7})
	return e
}

// storePhotos puts the files that acceptData's photographs name into the write-once store, as the cases
// tests store their files (inputs: the texts below; digests in accept_test.go).
func (e env) storePhotos() {
	e.t.Helper()
	for text, want := range map[string]string{"abc": photoABC, "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq": photoABCDBC} {
		f, err := e.store.Put(e.ctx, strings.NewReader(text), "application/pdf", 1<<20, now)
		if err != nil {
			e.t.Fatal(err)
		}
		if got := hex.EncodeToString(f.SHA256[:]); got != want {
			e.t.Fatalf("stored %s, want %s", got, want)
		}
	}
}
