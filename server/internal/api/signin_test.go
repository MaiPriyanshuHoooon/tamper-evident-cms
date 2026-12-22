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
	"encoding/base64"
	"encoding/json"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// The sign-in interface under test:
//
//	type api.Config struct{ DB *sql.DB; Secrets auth.Secrets; Roots *x509.CertPool; Origin string; Now func() time.Time }
//	func api.Routes(api.Config) []api.Route
//
// Limits (SDS §12 names none, so these are the ones chosen): 5 failures for one typed user ID, or 20 from one
// IP address, within 15 minutes. An attempt refused for the limit is recorded but does not count.

const (
	origin   = "https://cms.test"
	password = "Sup3r-Secret-Pw!"
	wrongPw  = "Wrong-Pw-0000!"
	totpKey  = "TOTP-secret-20-bytes!"
	officer  = "u-analyst"
	addrA    = "10.0.0.5"
	addrB    = "10.0.0.6"
)

type signer struct {
	key   *ecdsa.PrivateKey
	chain [][]byte // leaf, then the CA
}

func (s signer) sign(t *testing.T, msg []byte) []byte {
	t.Helper()
	h := sha256.Sum256(msg)
	sig, err := ecdsa.SignASN1(rand.Reader, s.key, h[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

// issueChain makes a test CA and one officer certificate under it.
func issueChain(t *testing.T) (signer, *x509.CertPool) {
	t.Helper()
	newKey := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	caKey, key := newKey(), newKey()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, caKey.Public(), caKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Test Officer"},
		NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, key.Public(), caKey)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return signer{key: key, chain: [][]byte{leafDER, caDER}}, pool
}

type signInEnv struct {
	t          *testing.T
	super, app *sql.DB
	h          http.Handler
	off        signer
	now        time.Time // the fake clock; move it with advance
}

// newSignInEnv: one user per role; u-analyst has a password, a TOTP secret and a certificate.
func newSignInEnv(t *testing.T) *signInEnv {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	if _, err := app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + strings.Repeat("a", 64) + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	off, roots := issueChain(t)
	fpr := sha256.Sum256(off.chain[0])
	for _, r := range auth.Roles() {
		if _, err := app.Exec(`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
			VALUES ($1, $2, $3, $4, 'SHA-256', true, 1)`, "u-"+string(r), "Officer "+string(r), string(r), fpr[:]); err != nil {
			t.Fatal(err)
		}
	}
	secrets := auth.Secrets{Key: [32]byte{1, 2, 3}}
	if err := secrets.SetCredentials(context.Background(), app, officer, password, []byte(totpKey)); err != nil {
		t.Fatal(err)
	}
	e := &signInEnv{t: t, super: super, app: app, off: off, now: time.Now().UTC().Truncate(time.Second)}
	h, err := api.New(api.Routes(api.Config{DB: app, Secrets: secrets, Roots: roots, Origin: origin,
		Now: func() time.Time { return e.now }}), auth.Sessions{DB: app})
	if err != nil {
		t.Fatal(err)
	}
	e.h = h
	return e
}

func (e *signInEnv) advance(d time.Duration) { e.now = e.now.Add(d) }

type req struct {
	method, path, addr string
	body               []byte
	header             map[string]string
}

func (e *signInEnv) send(r req) *httptest.ResponseRecorder {
	q := httptest.NewRequest(r.method, r.path, bytes.NewReader(r.body))
	if r.addr == "" {
		r.addr = addrA
	}
	q.RemoteAddr = r.addr + ":40000"
	for k, v := range r.header {
		q.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, q)
	return rec
}

type challenge struct {
	id  string
	raw []byte
}

func (e *signInEnv) challenge(addr string) challenge {
	e.t.Helper()
	rec := e.send(req{method: "POST", path: "/api/sign-in/challenge", addr: addr})
	if rec.Code != http.StatusOK {
		e.t.Fatalf("challenge: status %d, want 200", rec.Code)
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatalf("challenge: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(out["challenge"])
	if err != nil || out["id"] == "" || len(out) != 2 {
		e.t.Fatalf("challenge: answer %v (err %v), want id and challenge", out, err)
	}
	return challenge{out["id"], raw}
}

// form is a body that signs in u-analyst on challenge c.
func (e *signInEnv) form(c challenge) map[string]any {
	e.t.Helper()
	return map[string]any{"id": c.id, "user_id": officer, "password": password,
		"otp": auth.TOTPCode([]byte(totpKey), e.now), "chain": e.off.chain, "signature": e.off.sign(e.t, c.raw)}
}

var jsonType = map[string]string{"Content-Type": "application/json"}

func (e *signInEnv) post(addr string, form map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	b, err := json.Marshal(form)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.send(req{method: "POST", path: "/api/sign-in", addr: addr, body: b, header: jsonType})
}

// attempt gets a fresh challenge and signs in as user with pw.
func (e *signInEnv) attempt(addr, user, pw string) *httptest.ResponseRecorder {
	e.t.Helper()
	f := e.form(e.challenge(addr))
	f["user_id"], f["password"] = user, pw
	return e.post(addr, f)
}

func (e *signInEnv) wantCode(rec *httptest.ResponseRecorder, want int, what string) {
	e.t.Helper()
	if rec.Code != want {
		e.t.Fatalf("%s: status %d, want %d", what, rec.Code, want)
	}
	if want != http.StatusNoContent && len(rec.Result().Cookies()) != 0 {
		e.t.Fatalf("%s: a refusal set a cookie", what)
	}
}

func (e *signInEnv) events() []map[string]string {
	e.t.Helper()
	rows, err := e.app.Query(`SELECT event FROM audit_queue ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]string
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			e.t.Fatal(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *signInEnv) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.app.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// sessionCookie signs u-analyst in and returns the cookie.
func (e *signInEnv) sessionCookie() *http.Cookie {
	e.t.Helper()
	rec := e.attempt(addrA, officer, password)
	e.wantCode(rec, http.StatusNoContent, "sign-in")
	cs := rec.Result().Cookies()
	if len(cs) != 1 || cs[0].Name != api.CookieName || cs[0].Value == "" {
		e.t.Fatalf("cookies %v, want the session cookie", cs)
	}
	return cs[0]
}

func (e *signInEnv) withCookie(method, path string, c *http.Cookie, csrf string) *httptest.ResponseRecorder {
	h := map[string]string{"Cookie": c.Name + "=" + c.Value}
	if csrf != "" {
		h["X-CSRF-Token"] = csrf
	}
	return e.send(req{method: method, path: path, header: h})
}

func TestRoutes_OnlyTheTwoSignInRoutesArePublic_FR_AUTH_03(t *testing.T) {
	public := map[string]bool{}
	var signOut bool
	for _, rt := range routes(nil) {
		key := rt.Method + " " + rt.Path
		if rt.Public {
			public[key] = true
		}
		if key == "POST /api/sign-out" {
			signOut = !rt.Public && len(rt.Roles) == 6
		}
	}
	if len(public) != 2 || !public["POST /api/sign-in/challenge"] || !public["POST /api/sign-in"] {
		t.Errorf("public routes %v, want the challenge and the sign-in only", public)
	}
	if !signOut {
		t.Error("POST /api/sign-out must be open to all six roles and not public")
	}
}

func TestChallenge_FixedFormAndFreshEachTime_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	form := regexp.MustCompile(`^cms-sign-in:v1:[0-9a-f]{64}$`)
	seenID, seen := map[string]bool{}, map[string]bool{}
	for i := 0; i < 20; i++ {
		c := e.challenge(addrA)
		if !form.Match(c.raw) {
			t.Fatalf("challenge %q has not the signing program's form", c.raw)
		}
		if seenID[c.id] || seen[string(c.raw)] {
			t.Fatal("a challenge or its ID was repeated")
		}
		seenID[c.id], seen[string(c.raw)] = true, true
	}
}

func TestSignIn_SetsTheSessionCookieAndRecords_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	c := e.sessionCookie()
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie HttpOnly %v Secure %v SameSite %v", c.HttpOnly, c.Secure, c.SameSite)
	}
	if code := e.withCookie("GET", "/api/me", c, "").Code; code != http.StatusOK {
		t.Errorf("GET /api/me with the cookie = %d", code)
	}
	ev := e.events()
	if len(ev) != 1 || ev[0]["action"] != "signin" || ev[0]["result"] != "ok" || ev[0]["user_id"] != officer || ev[0]["ip"] != addrA {
		t.Errorf("events %v", ev)
	}
	if e.count("sessions") != 1 || e.count("sign_ins") != 1 {
		t.Error("want one session and one sign-in record")
	}
}

func TestSignIn_EveryRefusalLooksTheSameAndIsRecordedOnce_FR_AUTH_04(t *testing.T) {
	rogue, _ := issueChain(t)
	cases := []struct {
		name, result string
		mod          func(e *signInEnv, f map[string]any, c challenge)
	}{
		{"wrong password", "refused:password", func(e *signInEnv, f map[string]any, _ challenge) { f["password"] = wrongPw }},
		{"unknown user", "refused:password", func(e *signInEnv, f map[string]any, _ challenge) { f["user_id"] = "nobody" }},
		{"wrong code", "refused:code", func(e *signInEnv, f map[string]any, _ challenge) { f["otp"] = "000000" }},
		{"another certificate", "refused:certificate", func(e *signInEnv, f map[string]any, c challenge) {
			f["chain"], f["signature"] = rogue.chain, rogue.sign(e.t, c.raw)
		}},
		{"no certificate", "refused:certificate", func(_ *signInEnv, f map[string]any, _ challenge) { delete(f, "chain") }},
		{"not a certificate", "refused:certificate", func(_ *signInEnv, f map[string]any, _ challenge) { f["chain"] = [][]byte{[]byte("junk")} }},
		{"signature over other text", "refused:signature", func(e *signInEnv, f map[string]any, _ challenge) {
			f["signature"] = e.off.sign(e.t, []byte("other"))
		}},
		{"unknown challenge", "refused:signature", func(_ *signInEnv, f map[string]any, _ challenge) { f["id"] = "no-such-challenge" }},
		{"no challenge id", "refused:signature", func(_ *signInEnv, f map[string]any, _ challenge) { delete(f, "id") }},
		{"another challenge's id", "refused:signature", func(e *signInEnv, f map[string]any, _ challenge) { f["id"] = e.challenge(addrA).id }},
		{"inactive user", "refused:inactive", func(e *signInEnv, _ map[string]any, _ challenge) {
			if _, err := e.super.Exec(`UPDATE users SET active = false WHERE user_id = $1`, officer); err != nil {
				e.t.Fatal(err)
			}
		}},
	}
	var first string
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newSignInEnv(t)
			ch := e.challenge(addrA)
			f := e.form(ch)
			c.mod(e, f, ch)
			rec := e.post(addrA, f)
			e.wantCode(rec, http.StatusUnauthorized, c.name)
			if first == "" {
				first = rec.Body.String()
			} else if rec.Body.String() != first {
				t.Errorf("body %q differs from %q", rec.Body.String(), first)
			}
			ev := e.events()
			if len(ev) != 1 || ev[0]["action"] != "signin" || ev[0]["result"] != c.result || ev[0]["ip"] != addrA {
				t.Errorf("events %v, want one with result %q", ev, c.result)
			}
			if e.count("sessions") != 0 || e.count("sign_ins") != 0 {
				t.Error("a refusal left a session or a sign-in record")
			}
		})
	}
}

func TestSignIn_ChallengeIsUsedOnce_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	c := e.challenge(addrA)
	e.wantCode(e.post(addrA, e.form(c)), http.StatusNoContent, "first use")
	e.advance(30 * time.Second) // a new code, so only the challenge is old
	e.wantCode(e.post(addrA, e.form(c)), http.StatusUnauthorized, "replay")

	c = e.challenge(addrA)
	f := e.form(c)
	f["password"] = wrongPw
	e.wantCode(e.post(addrA, f), http.StatusUnauthorized, "wrong password")
	e.wantCode(e.post(addrA, e.form(c)), http.StatusUnauthorized, "same challenge after a failed attempt")
}

func TestSignIn_ChallengeLastsTenMinutes_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	c := e.challenge(addrA)
	e.advance(10*time.Minute - time.Second)
	e.wantCode(e.post(addrA, e.form(c)), http.StatusNoContent, "just inside 10 minutes")
	c = e.challenge(addrA)
	e.advance(10*time.Minute + time.Second)
	e.wantCode(e.post(addrA, e.form(c)), http.StatusUnauthorized, "after 10 minutes")
}

// The store of challenges is bounded, and one address filling it does not stop another from signing in.
func TestChallenge_BoundedAndAFloodDoesNotLockOthersOut_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	officers := e.challenge(addrB)
	flood := e.challenge(addrA)
	refused := 0
	for i := 0; i < 10000; i++ {
		switch code := e.send(req{method: "POST", path: "/api/sign-in/challenge", addr: addrA}).Code; code {
		case http.StatusOK:
		case http.StatusTooManyRequests, http.StatusServiceUnavailable:
			refused++
		default:
			t.Fatalf("flood request %d: status %d", i, code)
		}
	}
	e.wantCode(e.post(addrB, e.form(officers)), http.StatusNoContent, "a challenge taken before the flood")
	e.advance(30 * time.Second)
	e.wantCode(e.attempt(addrB, officer, password), http.StatusNoContent, "a challenge taken after the flood")
	e.advance(30 * time.Second)
	if refused == 0 {
		e.wantCode(e.post(addrA, e.form(flood)), http.StatusUnauthorized, "10000 newer challenges kept the first one: no bound")
	}
}

func TestSignInEndpoints_ForeignOriginContentTypeFieldsAndSizeRefused_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	refused := func(rec *httptest.ResponseRecorder, what string) {
		t.Helper()
		c := rec.Code
		if c < 400 || c > 499 || c == http.StatusNotFound || c == http.StatusMethodNotAllowed || c == http.StatusTooManyRequests {
			t.Errorf("%s: status %d, want a refusal", what, c)
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: set a cookie", what)
		}
	}
	good := func() []byte {
		e.advance(30 * time.Second)
		b, err := json.Marshal(e.form(e.challenge(addrA)))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	signIn := func(body []byte, h map[string]string) *httptest.ResponseRecorder {
		return e.send(req{method: "POST", path: "/api/sign-in", body: body, header: h})
	}
	for _, o := range []string{"https://evil.example", "null", "http://cms.test", origin + ".evil.example"} {
		refused(signIn(good(), map[string]string{"Content-Type": "application/json", "Origin": o}), "sign-in, Origin "+o)
		refused(e.send(req{method: "POST", path: "/api/sign-in/challenge", header: map[string]string{"Origin": o}}), "challenge, Origin "+o)
	}
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data", "application/jsonx"} {
		refused(signIn(good(), map[string]string{"Content-Type": ct}), "Content-Type "+ct)
	}
	extra := append(bytes.TrimSuffix(good(), []byte("}")), []byte(`,"role":"super_admin"}`)...)
	refused(signIn(extra, jsonType), "unknown field")
	refused(signIn([]byte("not json"), jsonType), "not JSON")

	f := e.form(e.challenge(addrA))
	f["password"] = strings.Repeat("x", 100<<10)
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	rec := signIn(b, jsonType)
	if rec.Code < 400 || rec.Code > 499 {
		t.Errorf("a 100 KiB body: status %d, want a refusal", rec.Code)
	}
	if e.count("sessions") != 0 {
		t.Fatal("a refused request made a session")
	}

	// Controls: the server's own Origin, a charset parameter, and a long but real certificate chain.
	e.advance(30 * time.Second)
	f = e.form(e.challenge(addrA))
	long := append([][]byte{}, e.off.chain...)
	for n := 0; n < 16<<10; n += len(e.off.chain[1]) {
		long = append(long, e.off.chain[1])
	}
	f["chain"] = long
	if b, err = json.Marshal(f); err != nil {
		t.Fatal(err)
	}
	e.wantCode(signIn(b, map[string]string{"Content-Type": "application/json; charset=utf-8", "Origin": origin}), http.StatusNoContent, "own origin, long chain")
	if code := e.send(req{method: "POST", path: "/api/sign-in/challenge", header: map[string]string{"Origin": origin}}).Code; code != http.StatusOK {
		t.Errorf("challenge with our own Origin = %d", code)
	}
}

// S11: what is typed into the user ID box is never recorded when it is no user.
func TestSignIn_UnknownUserRecordedAsUnknown_FR_AUTH_04(t *testing.T) {
	e := newSignInEnv(t)
	e.wantCode(e.attempt(addrA, password, wrongPw), http.StatusUnauthorized, "password typed as the user ID")
	ev := e.events()
	if len(ev) != 1 || ev[0]["user_id"] != "unknown" || ev[0]["role"] != "" {
		t.Fatalf("events %v, want user_id unknown", ev)
	}
}

func TestSignIn_NoSecretInLogsEventsOrAnswers_NFR_SEC_01(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := newSignInEnv(t)

	var answers []string
	var used []challenge
	var codes []string
	try := func(user, pw string) *httptest.ResponseRecorder {
		e.advance(30 * time.Second)
		c := e.challenge(addrA)
		f := e.form(c)
		f["user_id"], f["password"] = user, pw
		used, codes = append(used, c), append(codes, f["otp"].(string))
		rec := e.post(addrA, f)
		answers = append(answers, rec.Body.String())
		return rec
	}
	e.wantCode(try(officer, wrongPw), http.StatusUnauthorized, "wrong password")
	e.wantCode(try(password, wrongPw), http.StatusUnauthorized, "unknown user")
	ok := try(officer, password)
	e.wantCode(ok, http.StatusNoContent, "sign-in")
	token := ok.Result().Cookies()[0].Value

	secrets := []string{password, wrongPw, totpKey, token}
	secrets = append(secrets, codes...)
	for _, c := range used {
		secrets = append(secrets, string(c.raw), base64.StdEncoding.EncodeToString(c.raw))
	}
	ev, err := json.Marshal(e.events())
	if err != nil {
		t.Fatal(err)
	}
	all := logs.String() + string(ev) + strings.Join(answers, "\n")
	for i, s := range secrets {
		if strings.Contains(all, s) {
			t.Errorf("secret %d appears in a log, event or answer", i)
		}
	}
}

// A sign-in that cannot be recorded does not happen, and the reason stays on the server.
func TestSignIn_AuditQueueFailureRefusesTheSignIn_FR_AUTH_04(t *testing.T) {
	e := newSignInEnv(t)
	if _, err := e.super.Exec(`REVOKE INSERT ON audit_queue FROM cms_app`); err != nil {
		t.Fatal(err)
	}
	for name, pw := range map[string]string{"right password": password, "wrong password": wrongPw} {
		rec := e.attempt(addrA, officer, pw)
		e.wantCode(rec, http.StatusInternalServerError, name)
		if strings.Contains(rec.Body.String(), "audit") {
			t.Errorf("%s: the answer tells the cause: %q", name, rec.Body.String())
		}
	}
	if e.count("sessions") != 0 || e.count("sign_ins") != 0 {
		t.Error("an unrecorded sign-in left a session")
	}
}

func (e *signInEnv) fail(n int, addr, user string) {
	e.t.Helper()
	for i := 0; i < n; i++ {
		e.wantCode(e.attempt(addr, user, wrongPw), http.StatusUnauthorized, "failure within the limit")
	}
}

func (e *signInEnv) wantLimited(rec *httptest.ResponseRecorder, retryAfter, what string) {
	e.t.Helper()
	e.wantCode(rec, http.StatusTooManyRequests, what)
	if got := rec.Header().Get("Retry-After"); got != retryAfter {
		e.t.Errorf("%s: Retry-After %q, want %q seconds", what, got, retryAfter)
	}
}

func TestSignInLimit_PerAccountAfterFiveFailures_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	e.fail(5, addrA, officer)
	e.wantLimited(e.attempt(addrA, officer, password), "900", "right password at once")
	ev := e.events()
	if len(ev) != 6 || ev[5]["result"] != "refused:limit" || ev[5]["user_id"] != officer || ev[5]["ip"] != addrA || ev[5]["action"] != "signin" {
		t.Errorf("the limited attempt is not recorded once: %v", ev)
	}
	e.advance(5 * time.Minute)
	e.wantLimited(e.attempt(addrB, officer, password), "600", "from another address, 5 minutes later")
	if e.count("sessions") != 0 {
		t.Error("a limited attempt signed in")
	}
}

// Attempts made while limited do not extend the limit, so nobody can hold an officer out by going on trying.
func TestSignInLimit_EndsByItselfWhileAttemptsGoOn_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	e.fail(5, addrA, officer)
	for i := 0; i < 14; i++ {
		e.advance(time.Minute)
		e.wantCode(e.attempt(addrA, officer, wrongPw), http.StatusTooManyRequests, "while limited")
	}
	c := e.challenge(addrA)
	e.wantCode(e.post(addrA, e.form(c)), http.StatusTooManyRequests, "14 minutes")
	e.advance(time.Minute + time.Second)
	e.wantCode(e.post(addrA, e.form(c)), http.StatusUnauthorized, "a challenge used on a limited attempt")
	e.wantCode(e.attempt(addrA, officer, password), http.StatusNoContent, "after 15 minutes")
}

func TestSignInLimit_UnknownUserIsLimitedLikeAKnownOne_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	e.fail(5, addrA, "nobody")
	e.wantLimited(e.attempt(addrA, "nobody", wrongPw), "900", "unknown user")
	ev := e.events()
	if last := ev[len(ev)-1]; last["result"] != "refused:limit" || last["user_id"] != "unknown" {
		t.Errorf("event %v", last)
	}
}

func TestSignInLimit_SuccessClearsTheAccountCount_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	for round := 0; round < 2; round++ {
		e.fail(4, addrA, officer)
		e.advance(30 * time.Second)
		e.wantCode(e.attempt(addrA, officer, password), http.StatusNoContent, "after four failures")
	}
}

func TestSignInLimit_PerAddressAfterTwentyFailures_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	users := []string{"a", "b", "c", "d", "e"}
	for i := 0; i < 19; i++ {
		e.fail(1, addrA, users[i%len(users)])
	}
	// A success does not clear the address: one known password must not give unlimited guesses at others.
	e.wantCode(e.attempt(addrA, officer, password), http.StatusNoContent, "after 19 failures")
	e.fail(1, addrA, "f")
	e.advance(30 * time.Second)
	e.wantLimited(e.attempt(addrA, officer, password), "870", "21st attempt from the address")
	// A header the caller writes does not change the address.
	f := e.form(e.challenge(addrA))
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	e.wantCode(e.send(req{method: "POST", path: "/api/sign-in", addr: addrA, body: b, header: map[string]string{
		"Content-Type": "application/json", "X-Forwarded-For": "10.9.9.9", "X-Real-IP": "10.9.9.9"}}), http.StatusTooManyRequests, "forged address")
	e.wantCode(e.attempt(addrB, officer, password), http.StatusNoContent, "another address")
}

// Guesses sent at the same moment do not get past the limit.
func TestSignInLimit_HoldsForSimultaneousAttempts_FR_AUTH_01(t *testing.T) {
	e := newSignInEnv(t)
	var bodies [][]byte
	for i := 0; i < 20; i++ {
		f := e.form(e.challenge(addrA))
		f["password"] = wrongPw
		b, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, b)
	}
	codes := make([]int, len(bodies))
	var wg sync.WaitGroup
	for i, b := range bodies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.send(req{method: "POST", path: "/api/sign-in", body: b, header: jsonType}).Code
		}()
	}
	wg.Wait()
	got := map[int]int{}
	for _, c := range codes {
		got[c]++
	}
	if got[http.StatusUnauthorized] != 5 || got[http.StatusTooManyRequests] != 15 {
		t.Errorf("statuses %v, want 5 of 401 and 15 of 429", got)
	}
}

func TestSignOut_NeedsCSRFEndsTheSessionAndKeepsTheRecord_FR_AUTH_05(t *testing.T) {
	e := newSignInEnv(t)
	c := e.sessionCookie()
	for name, token := range map[string]string{"none": "", "wrong": "x"} {
		if code := e.withCookie("POST", "/api/sign-out", c, token).Code; code != http.StatusForbidden {
			t.Errorf("sign-out with CSRF %s = %d, want 403", name, code)
		}
	}
	if code := e.withCookie("GET", "/api/me", c, "").Code; code != http.StatusOK {
		t.Fatalf("a refused sign-out ended the session: %d", code)
	}
	var csrf string
	if err := e.app.QueryRow(`SELECT csrf FROM sessions`).Scan(&csrf); err != nil {
		t.Fatal(err)
	}
	rec := e.withCookie("POST", "/api/sign-out", c, csrf)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("sign-out = %d, want 204", rec.Code)
	}
	cs := rec.Result().Cookies()
	if len(cs) != 1 || cs[0].Name != api.CookieName || cs[0].Value != "" || cs[0].MaxAge >= 0 ||
		cs[0].Path != c.Path || !cs[0].HttpOnly || !cs[0].Secure || cs[0].SameSite != http.SameSiteStrictMode {
		t.Errorf("sign-out cookie %v does not clear the session cookie", cs)
	}
	if code := e.withCookie("GET", "/api/me", c, "").Code; code != http.StatusUnauthorized {
		t.Errorf("the old cookie after sign-out = %d, want 401", code)
	}
	if e.count("sessions") != 0 || e.count("sign_ins") != 1 {
		t.Errorf("%d sessions and %d sign-in records, want 0 and 1", e.count("sessions"), e.count("sign_ins"))
	}
}

func TestMe_IncludesTheName_FR_AUTH_03(t *testing.T) {
	e := newSignInEnv(t)
	rec := e.withCookie("GET", "/api/me", e.sessionCookie(), "")
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["user_id"] != officer || body["role"] != "analyst" || body["name"] != "Officer analyst" {
		t.Errorf("body = %v", body)
	}
}
