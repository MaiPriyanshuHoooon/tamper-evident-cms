// Tests of the first users (D-9) and of each officer's first password and
// authenticator (M5 F5.6).
//
// The interface under test:
//
//	func api.SetupRoutes(api.Config) []api.Route
//
// All its routes are public: nobody has a session yet. The officer is proved by
// the DSC. The server registers api.Routes and api.SetupRoutes together. Every
// request body is JSON and is refused as a sign-in request is (origin, content
// type, unknown fields, size). Every []byte is base64.
//
// Installation (D-9). Open only while the ledger holds nothing but user blocks
// and installation has not ended.
//
//	GET  /api/setup/installation
//	     open:   {"open":true,
//	              "users":[{user_id,name,role,cert_sha256}],                confirmed records
//	              "proposals":[{id,proposer,user_id,name,role,cert_sha256}]} not yet confirmed
//	     closed: {"open":false}
//	POST /api/setup/installation/prepare
//	     {"action":"user.proposed","actor":U,"role":R,"record":{user_id,name,role,chain:[der...]}}
//	     {"action":"user.confirmed","actor":U,"role":R,"proposal":ID}
//	     -> 200 {"id":ID,"content":bytes}   content is what cms-signer shows and signs
//	POST /api/setup/installation/commit
//	     {"id":ID,"chain":[der...],"signature":sig} -> 200 (block saved)
//	     A refusal by either call is 4xx; once installation is closed both answer 409.
//
// Account set-up.
//
//	POST /api/setup/challenge -> {"id","challenge"}       the form cms-signer signs
//	POST /api/setup/account
//	     {"id","user_id","password","chain","signature"}
//	     -> 200 {"setup_id","secret","otpauth"}           secret is base32 without padding
//	POST /api/setup/account/confirm {"setup_id","otp"} -> 204; only now is anything stored
//	     Refusals: 401, all with the same body; 429 with Retry-After when limited.
//
// Audit events of set-up: action "account.setup"; result "ok" when stored,
// "refused:..." for a refusal ("refused:limit" when limited); user_id "unknown"
// for an ID that names nobody. A refused commit of installation queues an event
// with action "installation" and result "refused:...".
package api_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	setupPassword = "Fir5t-Officer-Secret!"
	setupOtherPw  = "An0ther-Officer-Secret!"
)

// ---- the test CA and the officers' certificates

type setupOfficer struct {
	id, name string
	role     auth.Role
	key      *ecdsa.PrivateKey
	der      []byte
	serial   *big.Int
}

func (o setupOfficer) chain() [][]byte { return [][]byte{o.der} }

func (o setupOfficer) fingerprint() string {
	s := sha256.Sum256(o.der)
	return hex.EncodeToString(s[:])
}

func (o setupOfficer) sign(t *testing.T, msg []byte) []byte {
	t.Helper()
	h := sha256.Sum256(msg)
	sig, err := ecdsa.SignASN1(rand.Reader, o.key, h[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

type setupCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	n    int64
}

func setupKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func newSetupCA(t *testing.T, name string) *setupCA {
	t.Helper()
	k := setupKey(t)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, k.Public(), k)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &setupCA{cert: c, key: k, n: 1}
}

func (ca *setupCA) officer(t *testing.T, id, name string, role auth.Role) setupOfficer {
	t.Helper()
	ca.n++
	k := setupKey(t)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(ca.n), Subject: pkix.Name{CommonName: name},
		NotBefore: ca.cert.NotBefore, NotAfter: ca.cert.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, k.Public(), ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return setupOfficer{id: id, name: name, role: role, key: k, der: der, serial: tpl.SerialNumber}
}

func (ca *setupCA) list(t *testing.T, number int64, issued time.Time, revoked ...setupOfficer) []byte {
	t.Helper()
	tpl := &x509.RevocationList{Number: big.NewInt(number), ThisUpdate: issued, NextUpdate: issued.Add(30 * 24 * time.Hour)}
	for _, o := range revoked {
		tpl.RevokedCertificateEntries = append(tpl.RevokedCertificateEntries,
			x509.RevocationListEntry{SerialNumber: o.serial, RevocationTime: issued.Add(-time.Minute)})
	}
	der, err := x509.CreateRevocationList(rand.Reader, tpl, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// ---- an empty system

type setupEnv struct {
	t          *testing.T
	super, app *sql.DB
	ca         *setupCA
	roots      *x509.CertPool
	secrets    auth.Secrets
	h          http.Handler
	now        time.Time

	sa, lm, au setupOfficer
}

// newSetupEnv is a system as installation leaves it: tables, the CCA root, its
// revocation list, and no block and no user.
func newSetupEnv(t *testing.T) *setupEnv {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	ca := newSetupCA(t, "Test DSC Root")
	e := &setupEnv{t: t, super: super, app: dbtest.As(t, u, "cms_app"), ca: ca, roots: x509.NewCertPool(),
		secrets: auth.Secrets{Key: [32]byte{7, 7, 7}}, now: time.Now().UTC().Truncate(time.Second)}
	e.roots.AddCert(ca.cert)
	e.storeList(ca.list(t, 1, e.now.Add(-time.Hour)))
	e.sa = ca.officer(t, "u-sa", "Meera Nair", auth.SuperAdmin)
	e.lm = ca.officer(t, "u-lm", "Arjun Rao", auth.LabManager)
	e.au = ca.officer(t, "u-au", "Kavita Iyer", auth.Auditor)
	e.restart()
	return e
}

func (e *setupEnv) storeList(der []byte) {
	e.t.Helper()
	if _, err := (&auth.RevocationLists{DB: e.app}).Store(context.Background(), der); err != nil {
		e.t.Fatal(err)
	}
}

// restart is a new server process on the same database: nothing held in memory survives.
func (e *setupEnv) restart() {
	e.t.Helper()
	cfg := api.Config{DB: e.app, Secrets: e.secrets, Roots: e.roots, Origin: origin, Now: func() time.Time { return e.now }}
	h, err := api.New(slices.Concat(api.Routes(cfg), api.SetupRoutes(cfg)), auth.Sessions{DB: e.app})
	if err != nil {
		e.t.Fatal(err)
	}
	e.h = h
}

func (e *setupEnv) advance(d time.Duration) { e.now = e.now.Add(d) }

func (e *setupEnv) raw(method, path string, body []byte, header map[string]string) *httptest.ResponseRecorder {
	q := httptest.NewRequest(method, path, bytes.NewReader(body))
	q.RemoteAddr = addrA + ":40000"
	for k, v := range header {
		q.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, q)
	return rec
}

func (e *setupEnv) post(path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.raw("POST", path, b, jsonType)
}

func (e *setupEnv) decode(rec *httptest.ResponseRecorder, v any) {
	e.t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		e.t.Fatalf("answer %q: %v", rec.Body.String(), err)
	}
}

func (e *setupEnv) count(table string) (n int) {
	e.t.Helper()
	if err := e.super.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *setupEnv) events() []map[string]string {
	e.t.Helper()
	return (&signInEnv{t: e.t, app: e.app}).events()
}

func (e *setupEnv) eventsOf(action string) (out []map[string]string) {
	e.t.Helper()
	for _, ev := range e.events() {
		if ev["action"] == action {
			out = append(out, ev)
		}
	}
	return out
}

// ---- installation

type setupRecord struct {
	ID       string `json:"id"`
	Proposer string `json:"proposer"`
	UserID   string `json:"user_id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Cert     string `json:"cert_sha256"`
}

type installationState struct {
	Open      *bool         `json:"open"`
	Users     []setupRecord `json:"users"`
	Proposals []setupRecord `json:"proposals"`
}

func (e *setupEnv) state() installationState {
	e.t.Helper()
	rec := e.raw("GET", "/api/setup/installation", nil, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("GET /api/setup/installation: %d %s", rec.Code, rec.Body)
	}
	var s installationState
	e.decode(rec, &s)
	if s.Open == nil {
		e.t.Fatalf("installation state has no \"open\": %s", rec.Body)
	}
	return s
}

func proposeForm(actor, subject setupOfficer) map[string]any {
	return map[string]any{"action": "user.proposed", "actor": actor.id, "role": string(actor.role),
		"record": map[string]any{"user_id": subject.id, "name": subject.name, "role": string(subject.role), "chain": subject.chain()}}
}

func confirmForm(actor setupOfficer, proposal string) map[string]any {
	return map[string]any{"action": "user.confirmed", "actor": actor.id, "role": string(actor.role), "proposal": proposal}
}

type preparedAction struct {
	ID      string `json:"id"`
	Content []byte `json:"content"`
}

func (e *setupEnv) prepare(form map[string]any) preparedAction {
	e.t.Helper()
	rec := e.post("/api/setup/installation/prepare", form)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("prepare %v by %v: %d %s", form["action"], form["actor"], rec.Code, rec.Body)
	}
	var p preparedAction
	e.decode(rec, &p)
	if p.ID == "" || len(p.Content) == 0 {
		e.t.Fatalf("prepare: answer %s, want id and content", rec.Body)
	}
	return p
}

func (e *setupEnv) commit(signer setupOfficer, p preparedAction) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.post("/api/setup/installation/commit",
		map[string]any{"id": p.ID, "chain": signer.chain(), "signature": signer.sign(e.t, p.Content)})
}

func (e *setupEnv) mustCommit(signer setupOfficer, p preparedAction) {
	e.t.Helper()
	before := e.count("ledger_blocks")
	if rec := e.commit(signer, p); rec.Code != http.StatusOK {
		e.t.Fatalf("commit by %s: %d %s", signer.id, rec.Code, rec.Body)
	}
	if got := e.count("ledger_blocks"); got != before+1 {
		e.t.Fatalf("commit by %s: %d blocks, want %d", signer.id, got, before+1)
	}
}

func (e *setupEnv) propose(actor, subject setupOfficer) string {
	e.t.Helper()
	p := e.prepare(proposeForm(actor, subject))
	e.mustCommit(actor, p)
	return p.ID
}

func (e *setupEnv) confirmProposal(actor setupOfficer, proposal string) {
	e.t.Helper()
	e.mustCommit(actor, e.prepare(confirmForm(actor, proposal)))
}

// install is the order of installation guide §11 and D-9.
func (e *setupEnv) install() {
	e.t.Helper()
	p1 := e.propose(e.sa, e.sa)
	p2 := e.propose(e.lm, e.lm)
	p3 := e.propose(e.sa, e.au)
	e.confirmProposal(e.lm, p3)
	e.confirmProposal(e.au, p1)
	e.confirmProposal(e.au, p2)
}

// refusedInstall expects the step to be refused, at prepare or at commit, with no block.
func (e *setupEnv) refusedInstall(what string, signer setupOfficer, form map[string]any) {
	e.t.Helper()
	before := e.count("ledger_blocks")
	rec := e.post("/api/setup/installation/prepare", form)
	if rec.Code == http.StatusOK {
		var p preparedAction
		e.decode(rec, &p)
		rec = e.commit(signer, p)
	}
	if rec.Code < 400 || rec.Code > 499 || rec.Code == http.StatusNotFound {
		e.t.Errorf("%s: status %d, want a refusal", what, rec.Code)
	}
	if got := e.count("ledger_blocks"); got != before {
		e.t.Errorf("%s: a block was saved", what)
	}
}

// changeUser is a two-person change after installation, through the existing users.Save.
func (e *setupEnv) changeUser(subject setupOfficer, active bool) {
	e.t.Helper()
	lists := &auth.RevocationLists{DB: e.app}
	hash, _, err := lists.NewestAt(context.Background(), e.ca.cert, e.now)
	if err != nil {
		e.t.Fatal(err)
	}
	save := func(actor setupOfficer, action string, data map[string]any) string {
		id, err := ledger.NewID()
		if err != nil {
			e.t.Fatal(err)
		}
		content, err := ledger.Content{Action: action, Actor: actor.id, Role: string(actor.role), ID: id, Time: e.now, Data: data}.Bytes()
		if err != nil {
			e.t.Fatal(err)
		}
		_, err = users.Save(context.Background(), e.app, ledger.Signed{Content: content, Signatures: []ledger.Signature{{
			By: actor.id, Certs: []string{base64.StdEncoding.EncodeToString(actor.der)},
			CRLs: []string{hex.EncodeToString(hash[:])}, Sig: base64.StdEncoding.EncodeToString(actor.sign(e.t, content)),
		}}}, e.now, e.roots, lists)
		if err != nil {
			e.t.Fatalf("%s by %s: %v", action, actor.id, err)
		}
		return id
	}
	proposal := save(e.sa, "user.proposed", map[string]any{"user_id": subject.id, "name": subject.name,
		"role": string(subject.role), "cert_sha256": subject.fingerprint(), "active": active})
	save(e.lm, "user.confirmed", map[string]any{"proposal": proposal})
}

// ---- account set-up

type setupForm struct {
	ID        string   `json:"id"`
	UserID    string   `json:"user_id"`
	Password  string   `json:"password"`
	Chain     [][]byte `json:"chain"`
	Signature []byte   `json:"signature"`
}

func (e *setupEnv) challengeFrom(path string) challenge {
	e.t.Helper()
	rec := e.raw("POST", path, nil, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	var out struct {
		ID        string `json:"id"`
		Challenge []byte `json:"challenge"`
	}
	e.decode(rec, &out)
	return challenge{out.ID, out.Challenge}
}

// form is a set-up request of o with its own token over a fresh challenge.
func (e *setupEnv) form(o setupOfficer) setupForm {
	e.t.Helper()
	c := e.challengeFrom("/api/setup/challenge")
	return setupForm{ID: c.id, UserID: o.id, Password: setupPassword, Chain: o.chain(), Signature: o.sign(e.t, c.raw)}
}

type begun struct {
	SetupID string `json:"setup_id"`
	Secret  string `json:"secret"`
	OTPAuth string `json:"otpauth"`
	key     []byte // the secret, decoded
}

func (e *setupEnv) begin(o setupOfficer) begun {
	e.t.Helper()
	rec := e.post("/api/setup/account", e.form(o))
	if rec.Code != http.StatusOK {
		e.t.Fatalf("set-up of %s: %d %s", o.id, rec.Code, rec.Body)
	}
	var b begun
	e.decode(rec, &b)
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(b.Secret)
	if err != nil || len(key) < 20 || b.SetupID == "" {
		e.t.Fatalf("set-up answer: setup_id %q, secret of %d bytes (%v); want at least 20 bytes in base32", b.SetupID, len(key), err)
	}
	b.key = key
	return b
}

func (e *setupEnv) confirmCode(b begun, code string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.post("/api/setup/account/confirm", map[string]any{"setup_id": b.SetupID, "otp": code})
}

func (e *setupEnv) code(b begun) string { return auth.TOTPCode(b.key, e.now) }

// wrongCode is six digits that match no step of the window.
func (e *setupEnv) wrongCode(b begun) string {
	good := []string{auth.TOTPCode(b.key, e.now.Add(-30*time.Second)), e.code(b), auth.TOTPCode(b.key, e.now.Add(30*time.Second))}
	for _, c := range []string{"000000", "111111", "222222", "333333"} {
		if !slices.Contains(good, c) {
			return c
		}
	}
	return "444444"
}

func (e *setupEnv) finish(o setupOfficer) begun {
	e.t.Helper()
	b := e.begin(o)
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusNoContent {
		e.t.Fatalf("confirm of %s: %d %s", o.id, rec.Code, rec.Body)
	}
	return b
}

func (e *setupEnv) signIn(o setupOfficer, password, code string) *httptest.ResponseRecorder {
	e.t.Helper()
	c := e.challengeFrom("/api/sign-in/challenge")
	return e.post("/api/sign-in", map[string]any{"id": c.id, "user_id": o.id, "password": password, "otp": code,
		"chain": o.chain(), "signature": o.sign(e.t, c.raw)})
}

// refusedSetup expects 401, nothing shown and nothing stored.
func (e *setupEnv) refusedSetup(what string, f setupForm) string {
	e.t.Helper()
	before := e.count("user_secrets")
	rec := e.post("/api/setup/account", f)
	if rec.Code != http.StatusUnauthorized {
		e.t.Errorf("%s: status %d, want 401", what, rec.Code)
	}
	if strings.Contains(rec.Body.String(), "otpauth") {
		e.t.Errorf("%s: a secret was shown", what)
	}
	if got := e.count("user_secrets"); got != before {
		e.t.Errorf("%s: user_secrets changed", what)
	}
	return rec.Body.String()
}

// ---- installation: the first users

func TestSetup_ThreeOfficersFinishD9OnAnEmptySystem_FR_ADM_04(t *testing.T) {
	e := newSetupEnv(t)
	if s := e.state(); !*s.Open || len(s.Users) != 0 || len(s.Proposals) != 0 {
		t.Fatalf("empty system: %+v, want open with nothing", s)
	}
	e.install()
	if got := e.count("ledger_blocks"); got != 6 {
		t.Fatalf("%d blocks, want 6 (D-9)", got)
	}
	officers := []setupOfficer{e.sa, e.lm, e.au}
	for _, o := range officers {
		var role, cert string
		var active bool
		if err := e.app.QueryRow(`SELECT role, encode(cert_sha256, 'hex'), active FROM users WHERE user_id = $1`, o.id).
			Scan(&role, &cert, &active); err != nil {
			t.Fatalf("%s: %v", o.id, err)
		}
		if role != string(o.role) || cert != o.fingerprint() || !active {
			t.Errorf("%s: role %s, cert %s, active %v", o.id, role, cert, active)
		}
	}
	// Every block passes the chain check, the rules and the signature check.
	rows, err := e.app.Query(`SELECT n, action_id, alg, code, envelope FROM ledger_blocks ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var blocks []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		if err := rows.Scan(&b.N, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			t.Fatal(err)
		}
		copy(b.Code[:], code)
		blocks = append(blocks, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := users.VerifiedHistory(context.Background(), blocks, e.roots, &auth.RevocationLists{DB: e.app}); err != nil {
		t.Fatalf("the installation blocks do not verify: %v", err)
	}

	secrets := map[string]begun{}
	for _, o := range officers {
		secrets[o.id] = e.finish(o)
	}
	if secrets["u-sa"].Secret == secrets["u-lm"].Secret || secrets["u-lm"].Secret == secrets["u-au"].Secret {
		t.Fatal("two officers got the same authenticator secret")
	}
	e.advance(time.Minute)
	for _, o := range officers {
		rec := e.signIn(o, setupPassword, e.code(secrets[o.id]))
		if rec.Code != http.StatusNoContent || len(rec.Result().Cookies()) != 1 {
			t.Fatalf("sign-in of %s: %d %s", o.id, rec.Code, rec.Body)
		}
		me := e.raw("GET", "/api/me", nil, map[string]string{"Cookie": api.CookieName + "=" + rec.Result().Cookies()[0].Value})
		var who map[string]string
		e.decode(me, &who)
		if who["user_id"] != o.id || who["role"] != string(o.role) || who["name"] != o.name {
			t.Errorf("GET /api/me of %s: %v", o.id, who)
		}
	}
}

// What the people compare before they sign: the content names the certificate
// read from the token by its fingerprint, computed by the server.
func TestSetupInstallation_ContentShowsTheRecordAndTheFingerprint_FR_SIG_04(t *testing.T) {
	e := newSetupEnv(t)
	p := e.prepare(proposeForm(e.sa, e.sa))
	caseRef, id, err := ledger.ReadContent(p.Content)
	if err != nil {
		t.Fatalf("the signing program cannot read the content: %v", err)
	}
	if caseRef != "" || id != p.ID {
		t.Errorf("case %q, content id %q, answer id %q", caseRef, id, p.ID)
	}
	var c struct {
		Action, Actor, Role, Time string
		Data                      map[string]any
	}
	if err := json.Unmarshal(p.Content, &c); err != nil {
		t.Fatal(err)
	}
	if c.Action != "user.proposed" || c.Actor != "u-sa" || c.Role != "super_admin" || c.Time != e.now.Format("2006-01-02T15:04:05Z") {
		t.Errorf("content %+v", c)
	}
	want := map[string]any{"user_id": "u-sa", "name": "Meera Nair", "role": "super_admin", "cert_sha256": e.sa.fingerprint(), "active": true}
	if len(c.Data) != len(want) {
		t.Errorf("data %v, want %v", c.Data, want)
	}
	for k, v := range want {
		if c.Data[k] != v {
			t.Errorf("data %s = %v, want %v", k, c.Data[k], v)
		}
	}
	if e.count("ledger_blocks") != 0 {
		t.Error("prepare saved a block")
	}
}

func TestSetupInstallation_InterruptedHalfWayGoesOnAfterARestart_FR_ADM_04(t *testing.T) {
	e := newSetupEnv(t)
	p1 := e.propose(e.sa, e.sa)
	p2 := e.propose(e.lm, e.lm)
	p3 := e.propose(e.sa, e.au)
	e.confirmProposal(e.lm, p3)
	e.restart()

	s := e.state()
	if !*s.Open {
		t.Fatal("installation closed half way")
	}
	if len(s.Users) != 1 || s.Users[0].UserID != "u-au" || s.Users[0].Cert != e.au.fingerprint() || s.Users[0].Role != "auditor" {
		t.Errorf("users %+v, want the Auditor", s.Users)
	}
	open := map[string]setupRecord{}
	for _, r := range s.Proposals {
		open[r.ID] = r
	}
	if len(open) != 2 || open[p1].UserID != "u-sa" || open[p2].UserID != "u-lm" {
		t.Fatalf("proposals %+v, want those of u-sa and u-lm", s.Proposals)
	}
	if r := open[p1]; r.Proposer != "u-sa" || r.Name != "Meera Nair" || r.Role != "super_admin" || r.Cert != e.sa.fingerprint() {
		t.Errorf("proposal %+v", r)
	}
	e.confirmProposal(e.au, p1)
	e.confirmProposal(e.au, p2)
	if e.count("users") != 3 || *e.state().Open {
		t.Error("installation did not finish after the restart")
	}
}

func TestSetupInstallation_ClosedForEverOnceItEnded_FR_ADM_04(t *testing.T) {
	e := newSetupEnv(t)
	p1 := e.propose(e.sa, e.sa)
	p2 := e.propose(e.lm, e.lm)
	p3 := e.propose(e.sa, e.au)
	e.confirmProposal(e.lm, p3)
	e.confirmProposal(e.au, p1)
	// Prepared while installation is open, signed after it ended. users.Save would
	// take it from the active Super Admin; the installation endpoint must not.
	late := e.prepare(proposeForm(e.sa, e.ca.officer(t, "u-an", "Ravi Menon", auth.Analyst)))
	e.confirmProposal(e.au, p2)

	closed := func(when string) {
		t.Helper()
		before := e.count("ledger_blocks")
		if s := e.state(); *s.Open || len(s.Users) != 0 || len(s.Proposals) != 0 {
			t.Errorf("%s: %+v, want closed and no names", when, s)
		}
		x := e.ca.officer(t, "u-x", "Somebody Else", auth.SuperAdmin)
		for what, rec := range map[string]*httptest.ResponseRecorder{
			"prepare": e.post("/api/setup/installation/prepare", proposeForm(x, x)),
			"commit":  e.commit(e.sa, late),
		} {
			if rec.Code != http.StatusConflict {
				t.Errorf("%s: %s = %d, want 409", when, what, rec.Code)
			}
		}
		if got := e.count("ledger_blocks"); got != before {
			t.Errorf("%s: a block was saved", when)
		}
	}
	closed("after installation")
	// No active Auditor any more: installation still does not open again.
	e.changeUser(e.au, false)
	e.restart()
	closed("with the Auditor switched off")
}

func TestSetupInstallation_NeverOnALedgerThatHoldsOtherBlocks_FR_ADM_04(t *testing.T) {
	e := newSetupEnv(t)
	content, err := ledger.Canonical([]byte(`{"action":"audit.note","actor":"u-x","data":{},"id":"0123456789abcdef0123456789abcdef","role":"analyst","time":"2026-12-22T09:00:00Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Append(context.Background(), e.app, ledger.Signed{Content: content, Session: 1}, e.now); err != nil {
		t.Fatal(err)
	}
	if *e.state().Open {
		t.Error("installation is open on a ledger with a block")
	}
	if rec := e.post("/api/setup/installation/prepare", proposeForm(e.sa, e.sa)); rec.Code != http.StatusConflict {
		t.Errorf("prepare = %d, want 409", rec.Code)
	}
}

func TestSetupInstallation_RefusesWhatTheRulesRefuse_FR_ADM_04(t *testing.T) {
	e := newSetupEnv(t)
	p1 := e.propose(e.sa, e.sa)

	stranger := newSetupCA(t, "Some Other Root").officer(t, "u-lm", "Arjun Rao", auth.LabManager)
	e.refusedInstall("certificate of another root", stranger, proposeForm(stranger, stranger))

	twin := e.sa
	twin.id, twin.role = "u-lm", auth.LabManager
	e.refusedInstall("one certificate for two people", twin, proposeForm(twin, twin))

	analyst := e.ca.officer(t, "u-an", "Ravi Menon", auth.Analyst)
	e.refusedInstall("an analyst during installation", e.sa, proposeForm(e.sa, analyst))

	e.refusedInstall("the proposer confirms", e.sa, confirmForm(e.sa, p1))
	e.refusedInstall("no such proposal", e.lm, confirmForm(e.lm, strings.Repeat("0", 32)))

	noCert := proposeForm(e.lm, e.lm)
	noCert["record"].(map[string]any)["chain"] = [][]byte{}
	e.refusedInstall("no certificate", e.lm, noCert)

	// A fingerprint is never taken from the caller: it is read from the certificate.
	typed := proposeForm(e.lm, e.lm)
	typed["record"].(map[string]any)["cert_sha256"] = e.sa.fingerprint()
	e.refusedInstall("a typed fingerprint", e.lm, typed)
}

func TestSetupInstallation_RefusesAWrongOrLateSignature_FR_SIG_01(t *testing.T) {
	e := newSetupEnv(t)
	refused := func(what string, rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code < 400 || rec.Code > 499 || rec.Code == http.StatusNotFound {
			t.Errorf("%s: status %d, want a refusal", what, rec.Code)
		}
		if e.count("ledger_blocks") != 0 || e.count("users") != 0 {
			t.Fatalf("%s: something was saved", what)
		}
	}
	send := func(id string, chain [][]byte, sig []byte) *httptest.ResponseRecorder {
		return e.post("/api/setup/installation/commit", map[string]any{"id": id, "chain": chain, "signature": sig})
	}
	p := e.prepare(proposeForm(e.sa, e.sa))
	refused("signature over other bytes", send(p.ID, e.sa.chain(), e.sa.sign(t, append(slices.Clone(p.Content), ' '))))
	p = e.prepare(proposeForm(e.sa, e.sa))
	refused("another officer's token", send(p.ID, e.lm.chain(), e.lm.sign(t, p.Content)))
	refused("an unknown id", send(strings.Repeat("0", 32), e.sa.chain(), e.sa.sign(t, p.Content)))

	p = e.prepare(proposeForm(e.sa, e.sa))
	e.advance(11 * time.Minute) // a prepared action lasts 10 minutes (SDS §3.3)
	refused("signed after the content expired", e.commit(e.sa, p))

	ev := e.eventsOf("installation")
	if len(ev) == 0 || !strings.HasPrefix(ev[0]["result"], "refused:") || ev[0]["ip"] != addrA {
		t.Errorf("audit events of refused installation steps: %v", ev)
	}
}

func TestSetupInstallation_SavesAPreparedActionOnce_FR_LED_06(t *testing.T) {
	e := newSetupEnv(t)
	p := e.prepare(proposeForm(e.sa, e.sa))
	e.mustCommit(e.sa, p)
	if rec := e.commit(e.sa, p); rec.Code < 400 || rec.Code > 499 {
		t.Errorf("second commit = %d, want a refusal", rec.Code)
	}
	if e.count("ledger_blocks") != 1 {
		t.Error("the action was saved twice")
	}
}

func TestSetupInstallation_RefusesARevokedCertificate_FR_SIG_01(t *testing.T) {
	e := newSetupEnv(t)
	e.storeList(e.ca.list(t, 2, e.now.Add(-time.Minute), e.sa))
	e.refusedInstall("revoked certificate", e.sa, proposeForm(e.sa, e.sa))
}

// ---- password and authenticator

func installedEnv(t *testing.T) *setupEnv {
	t.Helper()
	e := newSetupEnv(t)
	e.install()
	return e
}

func TestSetupAccount_SecretShownOnceAndStoredOnlyAfterACode_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	rec := e.post("/api/setup/account", e.form(e.sa))
	if rec.Code != http.StatusOK {
		t.Fatalf("set-up: %d %s", rec.Code, rec.Body)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", cc)
	}
	var b begun
	e.decode(rec, &b)
	u, err := url.Parse(b.OTPAuth)
	if err != nil || u.Scheme != "otpauth" || u.Host != "totp" {
		t.Fatalf("otpauth address %q (%v)", b.OTPAuth, err)
	}
	q := u.Query()
	if q.Get("secret") != b.Secret || !strings.Contains(u.Path, "u-sa") {
		t.Errorf("otpauth address %q does not carry the secret and the user ID", b.OTPAuth)
	}
	for k, def := range map[string]string{"algorithm": "SHA1", "digits": "6", "period": "30"} {
		if v := q.Get(k); v != "" && v != def {
			t.Errorf("otpauth %s = %s, the server checks %s", k, v, def)
		}
	}
	if e.count("user_secrets") != 0 {
		t.Fatal("stored before a code was entered")
	}
	b = e.finish(e.sa)

	var hash string
	var enc []byte
	if err := e.app.QueryRow(`SELECT password_hash, totp_enc FROM user_secrets WHERE user_id = 'u-sa'`).Scan(&hash, &enc); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, setupPassword) {
		t.Error("the password is not stored as an Argon2id hash")
	}
	if bytes.Contains(enc, b.key) || bytes.Contains(enc, []byte(b.Secret)) {
		t.Error("the authenticator secret is stored in clear")
	}
	ev := e.eventsOf("account.setup")
	last := ev[len(ev)-1]
	if last["result"] != "ok" || last["user_id"] != "u-sa" || last["role"] != "super_admin" || last["ip"] != addrA {
		t.Errorf("audit event %v", last)
	}
}

func TestSetupAccount_WrongCodeStoresNothing_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	b := e.begin(e.sa)
	for _, code := range []string{e.wrongCode(b), "", "abcdef"} {
		if rec := e.confirmCode(b, code); rec.Code != http.StatusUnauthorized {
			t.Errorf("code %q: %d, want 401", code, rec.Code)
		}
	}
	if e.count("user_secrets") != 0 {
		t.Fatal("stored without a right code")
	}
	ev := e.eventsOf("account.setup")
	if len(ev) == 0 || !strings.HasPrefix(ev[len(ev)-1]["result"], "refused:") || ev[len(ev)-1]["user_id"] != "u-sa" {
		t.Errorf("the refused code is not recorded: %v", ev)
	}
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusNoContent {
		t.Errorf("the right code after three wrong ones: %d, want 204", rec.Code)
	}
}

func TestSetupAccount_FiveWrongCodesEndTheSetUp_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	b := e.begin(e.sa)
	for range 5 {
		e.confirmCode(b, e.wrongCode(b))
	}
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusTooManyRequests {
		t.Errorf("the right code after five wrong ones: %d, want a refusal", rec.Code)
	}
	if e.count("user_secrets") != 0 {
		t.Error("stored after five wrong codes")
	}
}

func TestSetupAccount_WaitsTenMinutesAndIsConfirmedOnce_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	b := e.begin(e.sa)
	e.advance(11 * time.Minute)
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusUnauthorized || e.count("user_secrets") != 0 {
		t.Errorf("confirm after 11 minutes: %d, want 401 and nothing stored", rec.Code)
	}

	old := e.begin(e.sa)
	b = e.begin(e.sa) // the officer starts again: only the newest secret counts
	if old.Secret == b.Secret {
		t.Error("the second set-up shows the same secret")
	}
	if rec := e.confirmCode(old, e.code(old)); rec.Code != http.StatusUnauthorized || e.count("user_secrets") != 0 {
		t.Errorf("confirm of the replaced set-up: %d, want 401", rec.Code)
	}
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d, want 204", rec.Code)
	}
	e.advance(30 * time.Second)
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusUnauthorized {
		t.Errorf("a second confirm: %d, want 401", rec.Code)
	}
}

func TestSetupAccount_TheCodeOfTheSetUpDoesNotSignIn_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	b := e.finish(e.sa)
	if rec := e.signIn(e.sa, setupPassword, e.code(b)); rec.Code != http.StatusUnauthorized {
		t.Errorf("the same code again: %d, want 401", rec.Code)
	}
	e.advance(time.Minute)
	if rec := e.signIn(e.sa, setupPassword, e.code(b)); rec.Code != http.StatusNoContent {
		t.Errorf("the next code: %d, want 204", rec.Code)
	}
}

// Only the first set-up is in this feature: a second one would let a stolen token
// and PIN replace the password and the authenticator.
func TestSetupAccount_ASetPasswordIsNotReplaced_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	b := e.finish(e.sa)
	f := e.form(e.sa)
	f.Password = setupOtherPw
	e.refusedSetup("set up a second time", f)
	e.restart()
	e.refusedSetup("set up a second time after a restart", e.form(e.sa))
	e.advance(time.Minute)
	if rec := e.signIn(e.sa, setupPassword, e.code(b)); rec.Code != http.StatusNoContent {
		t.Errorf("the first password and secret no longer sign in: %d", rec.Code)
	}
}

func TestSetupAccount_OnlyTheHolderOfTheRegisteredDSC_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)

	f := e.form(e.sa)
	f.Chain, f.Signature = e.lm.chain(), e.lm.sign(t, []byte("x"))
	body := e.refusedSetup("another officer's certificate", f)

	c := e.challengeFrom("/api/setup/challenge")
	f = setupForm{ID: c.id, UserID: "u-sa", Password: setupPassword, Chain: e.lm.chain(), Signature: e.lm.sign(t, c.raw)}
	e.refusedSetup("another officer's token", f)

	f = e.form(e.sa)
	f.Signature = e.lm.sign(t, []byte("x"))
	e.refusedSetup("the certificate without its key", f)

	f = e.form(e.sa)
	f.Chain, f.Signature = nil, nil
	e.refusedSetup("no token", f)

	c = e.challengeFrom("/api/sign-in/challenge")
	f = setupForm{ID: c.id, UserID: "u-sa", Password: setupPassword, Chain: e.sa.chain(), Signature: e.sa.sign(t, c.raw)}
	e.refusedSetup("a challenge of the sign-in", f)

	e.advance(16 * time.Minute) // past the limit window of the refusals above
	f = e.form(e.sa)
	if rec := e.post("/api/setup/account", f); rec.Code != http.StatusOK {
		t.Fatalf("set-up: %d", rec.Code)
	}
	e.refusedSetup("a challenge used twice", f)

	e.advance(16 * time.Minute) // past the limit window of the refusals above
	f = e.form(e.sa)
	f.UserID = "u-nobody"
	if got := e.refusedSetup("an unknown user ID", f); got != body {
		t.Errorf("an unknown user is told apart: %q and %q", got, body)
	}
	ev := e.eventsOf("account.setup")
	if last := ev[len(ev)-1]; last["user_id"] != "unknown" {
		t.Errorf("unknown user recorded as %q", last["user_id"])
	}
}

func TestSetupAccount_EmptyPasswordIsRefused_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	f := e.form(e.sa)
	f.Password = ""
	rec := e.post("/api/setup/account", f)
	if rec.Code < 400 || rec.Code > 499 || rec.Code == http.StatusNotFound || strings.Contains(rec.Body.String(), "otpauth") {
		t.Errorf("empty password: %d %s, want a refusal", rec.Code, rec.Body)
	}
}

func TestSetupAccount_RevokedCertificateRefused_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	e.storeList(e.ca.list(t, 2, e.now.Add(-time.Minute), e.sa))
	e.refusedSetup("revoked certificate", e.form(e.sa))
}

func TestSetupAccount_OnlyAUserTheLedgerHoldsAsActive_FR_ADM_04(t *testing.T) {
	e := newSetupEnv(t)
	p1 := e.propose(e.sa, e.sa)
	e.refusedSetup("proposed, not confirmed", e.form(e.sa))
	p2 := e.propose(e.lm, e.lm)
	p3 := e.propose(e.sa, e.au)
	e.confirmProposal(e.lm, p3)
	e.confirmProposal(e.au, p1)
	e.confirmProposal(e.au, p2)

	// A row written straight into the working copy, with no block behind it.
	ghost := e.ca.officer(t, "u-ghost", "Nobody Known", auth.Analyst)
	if _, err := e.app.Exec(`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
		VALUES ($1, $2, $3, decode($4, 'hex'), 'SHA-256', true, 6)`, ghost.id, ghost.name, string(ghost.role), ghost.fingerprint()); err != nil {
		t.Fatal(err)
	}
	e.refusedSetup("a user who is not in the ledger", e.form(ghost))

	// A certificate changed straight in the working copy (SDS §12).
	thief := e.ca.officer(t, "u-sa", "Meera Nair", auth.SuperAdmin)
	if _, err := e.app.Exec(`UPDATE users SET cert_sha256 = decode($1, 'hex') WHERE user_id = 'u-sa'`, thief.fingerprint()); err != nil {
		t.Fatal(err)
	}
	e.refusedSetup("a certificate the ledger does not hold", e.form(thief))
}

func TestSetupAccount_SwitchedOffUserRefused_FR_ADM_04(t *testing.T) {
	e := installedEnv(t)
	an := e.ca.officer(t, "u-an", "Ravi Menon", auth.Analyst)
	e.changeUser(an, true)
	b := e.begin(an)
	e.changeUser(an, false) // switched off before the code is entered
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusUnauthorized || e.count("user_secrets") != 0 {
		t.Errorf("confirm of a switched-off user: %d, want 401 and nothing stored", rec.Code)
	}
	e.refusedSetup("switched off", e.form(an))
}

func TestSetupAccount_ALaterOfficerAfterUserConfirmed_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	an := e.ca.officer(t, "u-an", "Ravi Menon", auth.Analyst)
	e.changeUser(an, true)
	b := e.finish(an)
	e.advance(time.Minute)
	if rec := e.signIn(an, setupPassword, e.code(b)); rec.Code != http.StatusNoContent {
		t.Fatalf("sign-in: %d %s", rec.Code, rec.Body)
	}
}

// The same numbers as sign-in (SDS §12, D-35).
func TestSetupAccount_LimitsRefusedAttempts_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	outsider := func() setupForm {
		f := e.form(e.sa)
		f.Chain, f.Signature = e.lm.chain(), []byte("no")
		return f
	}
	for i := range 5 {
		if rec := e.post("/api/setup/account", outsider()); rec.Code != http.StatusUnauthorized {
			t.Fatalf("refusal %d: %d, want 401", i+1, rec.Code)
		}
	}
	rec := e.post("/api/setup/account", outsider())
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("sixth attempt: %d, Retry-After %q; want 429", rec.Code, rec.Header().Get("Retry-After"))
	}
	ev := e.eventsOf("account.setup")
	if len(ev) != 6 || ev[5]["result"] != "refused:limit" {
		t.Errorf("events %v, want five refusals and refused:limit", ev)
	}
	// Nobody without the token can keep the officer out (D-35).
	e.begin(e.sa)
}

func TestSetup_RefusesForeignOriginContentTypeUnknownFieldsAndSize_FR_AUTH_03(t *testing.T) {
	e := newSetupEnv(t)
	install, err := json.Marshal(proposeForm(e.sa, e.sa))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/setup/installation/prepare", "/api/setup/installation/commit",
		"/api/setup/account", "/api/setup/account/confirm"} {
		body := []byte(`{}`)
		if strings.HasSuffix(path, "prepare") {
			body = install
		}
		for what, c := range map[string]struct {
			body   []byte
			header map[string]string
			want   int
		}{
			"foreign origin": {body, map[string]string{"Content-Type": "application/json", "Origin": "https://evil.test"}, http.StatusForbidden},
			"not JSON":       {body, map[string]string{"Content-Type": "text/plain"}, http.StatusUnsupportedMediaType},
			"unknown field":  {[]byte(`{"extra":1}`), jsonType, http.StatusBadRequest},
			"too large":      {[]byte(`{"id":"` + strings.Repeat("a", 100<<10) + `"}`), jsonType, http.StatusRequestEntityTooLarge},
		} {
			if rec := e.raw("POST", path, c.body, c.header); rec.Code != c.want {
				t.Errorf("%s, %s: %d, want %d", path, what, rec.Code, c.want)
			}
		}
	}
	if e.count("ledger_blocks") != 0 {
		t.Error("a refused request saved a block")
	}
}

func TestSetup_NoSecretInLogsEventsAnswersOrBlocks_NFR_SEC_01(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := installedEnv(t)

	var answers []string
	f := e.form(e.sa)
	f.Password = setupOtherPw
	f.UserID = setupPassword // a password typed where the ID goes
	answers = append(answers, e.post("/api/setup/account", f).Body.String())
	answers = append(answers, e.post("/api/setup/account", map[string]any{"password": setupPassword, "extra": 1}).Body.String())

	b := e.begin(e.sa) // the one answer that holds the secret
	wrong := e.wrongCode(b)
	answers = append(answers, e.confirmCode(b, wrong).Body.String())
	ok := e.confirmCode(b, e.code(b))
	if ok.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d", ok.Code)
	}
	answers = append(answers, ok.Body.String(), e.post("/api/setup/account", e.form(e.sa)).Body.String())

	events, err := json.Marshal(e.events())
	if err != nil {
		t.Fatal(err)
	}
	var blocks []byte
	if err := e.app.QueryRow(`SELECT string_agg(envelope, ''::bytea ORDER BY n) FROM ledger_blocks`).Scan(&blocks); err != nil {
		t.Fatal(err)
	}
	all := logs.String() + string(events) + string(blocks) + strings.Join(answers, "\n")
	for i, s := range []string{setupPassword, setupOtherPw, b.Secret, string(b.key), base64.StdEncoding.EncodeToString(b.key), b.SetupID} {
		if strings.Contains(all, s) {
			t.Errorf("secret %d appears in a log, event, block or later answer", i)
		}
	}
}

// A real clock has parts of a second, which the ledger refuses in a signed time.
func TestSetup_WorksWithAClockThatHasPartsOfASecond_FR_ADM_04(t *testing.T) {
	e := newSetupEnv(t)
	e.now = e.now.Add(123456789 * time.Nanosecond)
	e.install()
	e.finish(e.sa)
}

// D-44: at least 12 characters, counted as characters and not as bytes, and an upper limit.
func TestSetupAccount_LengthOfThePassword_FR_AUTH_01(t *testing.T) {
	e := installedEnv(t)
	for _, c := range []struct {
		name, password string
		want           int
	}{
		{"11 characters", strings.Repeat("a", 11), http.StatusUnprocessableEntity},
		{"11 Hindi letters, 33 bytes", strings.Repeat("क", 11), http.StatusUnprocessableEntity},
		{"1025 bytes", strings.Repeat("a", 1025), http.StatusUnprocessableEntity},
		{"12 characters", strings.Repeat("a", 12), http.StatusOK},
		{"12 Hindi letters", strings.Repeat("क", 12), http.StatusOK},
		{"1024 bytes", strings.Repeat("a", 1024), http.StatusOK},
	} {
		f := e.form(e.sa)
		f.Password = c.password
		if rec := e.post("/api/setup/account", f); rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
