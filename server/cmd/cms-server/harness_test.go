// The tests of cms-server run the built program, as the IT staff will, against
// the test database, over real TLS. Only the Auditor server is a stand-in: it is
// on the other side of the network.
//
// The interface under test:
//
//	cms-server bootstrap -db <superuser URL>   database accounts and rights
//	cms-server migrate -db <URL>               tables (superuser at installation, cms_emergency later)
//	cms-server check -config <file>            everything serve checks; does not listen or write
//	cms-server serve -config <file>
//
// Exit code 0 is done, 1 is refused (the same as cms-auditor). The configuration
// is one JSON file that only its owner can use, with exactly the keys of
// site.config below.
//
// Lines of the log that are part of the interface:
//
//	"Auditor cannot be reached"   once, when the feed starts to fail
//	"Auditor reached again"       once, when it works again
//	"past its next update"        for a revocation list that is overdue
package main_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/pin"
)

const (
	password   = "Sup3r-Secret-Pw!"
	dbPassword = "DbPw-Marker-7731" // the test server trusts local sign-ins, so any password works
	indexMark  = "INDEX-PAGE-MARK"
	scriptMark = "SCRIPT-FILE-MARK"
	secretMark = "OUTSIDE-SECRET-MARK" // in a file that must never be served
)

var binary string // the built cms-server

func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "cms-server-test-*")
		if err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(dir)
		binary = filepath.Join(dir, "cms-server")
		if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
			log.Fatalf("go build: %v\n%s", err, out)
		}
		return m.Run()
	}())
}

// ---- running the program

type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

// lines counts the log lines that hold text.
func (o *output) lines(text string) (n int) {
	for _, l := range strings.Split(o.String(), "\n") {
		if strings.Contains(l, text) {
			n++
		}
	}
	return n
}

// run runs a command that ends by itself.
func run(t *testing.T, args ...string) (code int, out string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, binary, args...).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("cms-server %v did not end within 30 seconds:\n%s", args, b)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(b)
	}
	if err != nil {
		t.Fatalf("cms-server %v: %v", args, err)
	}
	return 0, string(b)
}

type process struct {
	cmd  *exec.Cmd
	out  *output
	done chan struct{} // closed when the program has ended
}

func (p *process) exited(within time.Duration) bool {
	select {
	case <-p.done:
		return true
	case <-time.After(within):
		return false
	}
}

func (p *process) signal(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM: %v\n%s", err, p.out)
	}
}

// wantStopped expects a clean end (exit code 0).
func (p *process) wantStopped(t *testing.T, within time.Duration) {
	t.Helper()
	if !p.exited(within) {
		t.Fatalf("the program did not stop within %v of SIGTERM:\n%s", within, p.out)
	}
	if code := p.cmd.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("stop: exit code %d, want 0:\n%s", code, p.out)
	}
}

// start runs serve and waits until it takes connections.
func (s *site) start(t *testing.T) *process {
	t.Helper()
	path := s.write(t)
	p := &process{cmd: exec.Command(binary, "serve", "-config", path), out: &output{}, done: make(chan struct{})}
	p.cmd.Stdout, p.cmd.Stderr = p.out, p.out
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() { _ = p.cmd.Process.Kill(); <-p.done })
	s.waitListening(t, p)
	return p
}

func (s *site) waitListening(t *testing.T, p *process) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); {
		if c, err := net.DialTimeout("tcp", s.addr, time.Second); err == nil {
			c.Close()
			return
		}
		if p.exited(50 * time.Millisecond) {
			t.Fatalf("serve ended instead of listening:\n%s", p.out)
		}
	}
	t.Fatalf("serve does not listen on %s:\n%s", s.addr, p.out)
}

func eventually(t *testing.T, within time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(within); !ok(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not within %v: %s", within, what)
		}
	}
}

// ---- certificates

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

var serials atomic.Int64

func makeCert(t *testing.T, tpl *x509.Certificate, parent *authority, pub crypto.PublicKey, key *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	tpl.SerialNumber = big.NewInt(serials.Add(1))
	if tpl.NotBefore.IsZero() {
		tpl.NotBefore, tpl.NotAfter = time.Now().Add(-24*time.Hour), time.Now().Add(48*time.Hour)
	}
	up, upKey := tpl, key
	if parent != nil {
		up, upKey = parent.cert, parent.key
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, up, pub, upKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newAuthority(t *testing.T, name string) authority {
	t.Helper()
	k := newKey(t)
	c := makeCert(t, &x509.Certificate{Subject: pkix.Name{CommonName: name}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}, nil, k.Public(), k)
	return authority{c, k}
}

// tlsCert is a certificate for 127.0.0.1, signed by parent or by itself.
func tlsCert(t *testing.T, parent *authority) (tls.Certificate, *x509.Certificate) {
	t.Helper()
	k := newKey(t)
	c := makeCert(t, &x509.Certificate{Subject: pkix.Name{CommonName: "server"}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}, parent, k.Public(), k)
	return tls.Certificate{Certificate: [][]byte{c.Raw}, PrivateKey: k, Leaf: c}, c
}

func pemBytes(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

func privatePEM(t *testing.T, k any) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return pemBytes("PRIVATE KEY", der)
}

func publicPEM(t *testing.T, k *ecdsa.PublicKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return pemBytes("PUBLIC KEY", der)
}

// revocationList is a DER list of a, revoking the given certificates.
func (a authority) revocationList(t *testing.T, number int64, issued time.Time, revoked ...*x509.Certificate) []byte {
	t.Helper()
	tpl := &x509.RevocationList{Number: big.NewInt(number), ThisUpdate: issued, NextUpdate: issued.Add(7 * 24 * time.Hour)}
	for _, c := range revoked {
		tpl.RevokedCertificateEntries = append(tpl.RevokedCertificateEntries,
			x509.RevocationListEntry{SerialNumber: c.SerialNumber, RevocationTime: time.Now().Add(-2 * time.Hour)})
	}
	der, err := x509.CreateRevocationList(rand.Reader, tpl, a.cert, a.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// ---- the Auditor server's stand-in

const (
	auditorOK   int32 = iota
	auditorDown       // answers 503
	auditorHang       // never answers
)

type fakeAuditor struct {
	url   string
	fp    [32]byte
	key   *ecdsa.PrivateKey
	mode  atomic.Int32
	calls atomic.Int64
}

// newAuditor serves POST /blocks over TLS 1.3 to the holder of mainFP only and
// answers with a signed receipt, as the Auditor does.
func newAuditor(t *testing.T, mainFP [32]byte) *fakeAuditor {
	t.Helper()
	cert, leaf := tlsCert(t, nil)
	a := &fakeAuditor{fp: sha256.Sum256(leaf.Raw), key: newKey(t)}
	release := make(chan struct{})
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/blocks" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return
		}
		a.calls.Add(1)
		switch a.mode.Load() {
		case auditorDown:
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		case auditorHang:
			<-release
			return
		}
		e, err := ledger.ParseEnvelope(body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		b, err := ledger.NewBlock(e)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		rc := ledger.Receipt{N: b.N, Code: b.Code, Alg: b.Alg, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq,
			Time: time.Now().UTC().Truncate(time.Second)}
		signed, err := rc.Bytes()
		if err != nil {
			t.Error(err)
			return
		}
		sum := sha256.Sum256(signed)
		if rc.Sig, err = ecdsa.SignASN1(rand.Reader, a.key, sum[:]); err != nil {
			t.Error(err)
			return
		}
		_ = json.NewEncoder(w).Encode(rc)
	}))
	ts.TLS = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert},
		ClientAuth: tls.RequireAnyClientCert, VerifyConnection: pin.Verify(mainFP)}
	ts.Config.ErrorLog = log.New(io.Discard, "", 0)
	ts.StartTLS()
	t.Cleanup(func() { close(release); ts.Close() })
	a.url = ts.URL
	return a
}

// ---- an installation

type officer struct {
	id   string
	role auth.Role
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// site is one installation: its folders, keys, certificates, database and
// configuration. A test changes config, or a file, before it starts the program.
type site struct {
	dir, web, crlDir, storage string
	addr, url                 string
	config                    map[string]any
	dbURL                     string
	super, app                *sql.DB
	internalCA, dscCA         authority
	totpKey, lockKey, tlsKey  []byte
	auditor                   *fakeAuditor
}

func (s *site) file(t *testing.T, name string, data []byte, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(p)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

// write writes the configuration and returns its path.
func (s *site) write(t *testing.T) string {
	t.Helper()
	b, err := json.MarshalIndent(s.config, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return s.file(t, "cms-server.json", b, 0o600)
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func random(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

// newFiles makes everything but the database.
func newFiles(t *testing.T) *site {
	t.Helper()
	s := &site{dir: t.TempDir(), addr: freeAddress(t), internalCA: newAuthority(t, "CMS internal CA"), dscCA: newAuthority(t, "Test DSC Root")}
	s.url = "https://" + s.addr
	s.web, s.crlDir, s.storage = filepath.Join(s.dir, "web"), filepath.Join(s.dir, "crl"), filepath.Join(s.dir, "storage")
	for _, d := range []string{s.web, s.crlDir, s.storage} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	s.file(t, "web/index.html", []byte("<!doctype html><title>cms</title><p>"+indexMark+"</p><script type=\"module\" src=\"/assets/index-D4sh8x2Q.js\"></script>"), 0o644)
	s.file(t, "web/assets/index-D4sh8x2Q.js", []byte("console.log('"+scriptMark+"')"), 0o644)
	s.file(t, "web/assets/index-Bq7k1LmZ.css", []byte("body{margin:0}"), 0o644)
	s.file(t, "web/robots.txt", []byte("User-agent: *\nDisallow: /\n"), 0o644)
	s.file(t, "outside.txt", []byte(secretMark), 0o644)

	cert, leaf := tlsCert(t, &s.internalCA)
	s.tlsKey = privatePEM(t, cert.PrivateKey)
	s.totpKey, s.lockKey = random(t, 32), random(t, 32)
	s.auditor = newAuditor(t, sha256.Sum256(leaf.Raw))
	s.file(t, "crl/dsc.crl", s.dscCA.revocationList(t, 1, time.Now().Add(-time.Hour)), 0o644)

	s.config = map[string]any{
		"listen":              s.addr,
		"origin":              s.url,
		"database":            "", // set by newSite
		"tls_cert":            s.file(t, "server.crt", pemBytes("CERTIFICATE", leaf.Raw), 0o644),
		"tls_key":             s.file(t, "server.key", s.tlsKey, 0o600),
		"root_certs":          s.file(t, "roots.pem", pemBytes("CERTIFICATE", s.dscCA.cert.Raw), 0o644),
		"crl_dir":             s.crlDir,
		"totp_key":            s.file(t, "totp.key", s.totpKey, 0o400),
		"lock_key":            s.file(t, "lockpin.key", s.lockKey, 0o600),
		"storage":             s.storage,
		"web":                 s.web,
		"auditor_url":         s.auditor.url,
		"auditor_fingerprint": hex.EncodeToString(s.auditor.fp[:]),
		"auditor_key":         s.file(t, "auditor-signing.pub", publicPEM(t, &s.auditor.key.PublicKey), 0o644),
	}
	return s
}

// appURL is the database URL as cms_app, with a password that must never be printed.
func appURL(t *testing.T, raw, user string) string {
	t.Helper()
	at := strings.Index(raw, "://") + 3
	rest := raw[at:]
	if i := strings.Index(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	return raw[:at] + user + ":" + dbPassword + "@" + rest
}

// newSite is newFiles with a bootstrapped and migrated database.
func newSite(t *testing.T) *site {
	t.Helper()
	s := newFiles(t)
	s.dbURL, s.super = dbtest.New(t)
	if err := db.Migrate(context.Background(), s.super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	s.app = dbtest.As(t, s.dbURL, "cms_app")
	s.config["database"] = appURL(t, s.dbURL, "cms_app")
	return s
}

// appendBlock saves one block as the application would.
func (s *site) appendBlock(t *testing.T) ledger.Block {
	t.Helper()
	content, err := ledger.Canonical([]byte(fmt.Sprintf(`{"action":"audit.note","actor":"u-test","role":"analyst","id":"%x","time":"%s","data":{}}`,
		random(t, 16), time.Now().UTC().Format("2006-01-02T15:04:05Z"))))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ledger.Append(context.Background(), s.app, ledger.Signed{Content: content, Session: 1}, time.Now().UTC().Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (s *site) count(t *testing.T, query string, args ...any) (n int) {
	t.Helper()
	if err := s.super.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// addOfficer registers an officer with a DSC of the test root, the password and
// a TOTP secret sealed with the site's TOTP key file. Call appendBlock first.
func (s *site) addOfficer(t *testing.T, id string, usage x509.KeyUsage) officer {
	t.Helper()
	k := newKey(t)
	c := makeCert(t, &x509.Certificate{Subject: pkix.Name{CommonName: id}, KeyUsage: usage}, &s.dscCA, k.Public(), k)
	sum := sha256.Sum256(c.Raw)
	if _, err := s.app.Exec(`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
		VALUES ($1, $1, 'analyst', $2, 'SHA-256', true, 1)`, id, sum[:]); err != nil {
		t.Fatal(err)
	}
	secrets := auth.Secrets{Key: [32]byte(s.totpKey)}
	if err := secrets.SetCredentials(context.Background(), s.app, id, password, []byte("TOTP-secret-20-bytes!")); err != nil {
		t.Fatal(err)
	}
	return officer{id: id, role: auth.Analyst, cert: c, key: k}
}

// ---- talking to the server

// client trusts the internal CA only.
func (s *site) client(edit ...func(*tls.Config)) *http.Client {
	pool := x509.NewCertPool()
	pool.AddCert(s.internalCA.cert)
	cfg := &tls.Config{RootCAs: pool}
	for _, e := range edit {
		e(cfg)
	}
	return &http.Client{Timeout: 20 * time.Second,
		Transport:     &http.Transport{TLSClientConfig: cfg, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (s *site) do(t *testing.T, method, path string, body []byte, header map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, s.url+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := s.client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return res, string(b)
}

// signIn asks for a challenge and signs in, as the pages and the signing program do.
func (s *site) signIn(t *testing.T, o officer, origin string) *http.Response {
	t.Helper()
	res, body := s.do(t, "POST", "/api/sign-in/challenge", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("challenge: %d %s", res.StatusCode, body)
	}
	var c struct{ ID, Challenge string }
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(c.Challenge)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	sig, err := ecdsa.SignASN1(rand.Reader, o.key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	form, err := json.Marshal(map[string]any{"id": c.ID, "user_id": o.id, "password": password,
		"otp": auth.TOTPCode([]byte("TOTP-secret-20-bytes!"), time.Now()), "chain": [][]byte{o.cert.Raw}, "signature": sig})
	if err != nil {
		t.Fatal(err)
	}
	res, _ = s.do(t, "POST", "/api/sign-in", form, map[string]string{"Content-Type": "application/json", "Origin": origin})
	return res
}

// lastResult is the result of the newest sign-in event of the officer.
func (s *site) lastResult(t *testing.T, o officer) string {
	t.Helper()
	var raw []byte
	if err := s.app.QueryRow(`SELECT event FROM audit_queue ORDER BY id DESC LIMIT 1`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var e map[string]string
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	if e["user_id"] != o.id {
		t.Fatalf("newest event is for %q, want %q", e["user_id"], o.id)
	}
	return e["result"]
}

// noSecrets fails if text holds a password or key material of the site.
func (s *site) noSecrets(t *testing.T, text string) {
	t.Helper()
	secrets := map[string]string{"database password": dbPassword, "officer password": password}
	for name, key := range map[string][]byte{"TOTP key": s.totpKey, "lock key": s.lockKey} {
		secrets[name] = string(key)
		secrets[name+" (hex)"] = hex.EncodeToString(key)
		secrets[name+" (base64)"] = base64.StdEncoding.EncodeToString(key)
		secrets[name+" (byte list)"] = strings.Trim(fmt.Sprint(key), "[]")
	}
	if lines := strings.Split(string(s.tlsKey), "\n"); len(lines) > 2 {
		secrets["TLS key"] = lines[1]
	}
	for name, v := range secrets {
		if strings.Contains(text, v) {
			t.Errorf("the output holds the %s (NFR-SEC-01):\n%s", name, text)
		}
	}
}
