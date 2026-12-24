package auditor_test

// F6.14: the Auditor's own sign-in and screens on the Auditor server (FR-AUD-09, FR-DASH-03, FR-AUTH-01 to 05,
// FR-LOG-01, FR-ADM-02; SDS 11, 12).
//
// THE INTERFACE UNDER TEST
//
//	type ScreensConfig struct {
//		Secrets auth.Secrets // seals the authenticator secrets; its key is a file of this server only
//		Origin  string       // the address of these pages
//		Web     *os.Root     // the built pages
//	}
//	func (a *Auditor) Screens(ScreensConfig) (http.Handler, error)
//
// Screens takes no main database and no address of the main server: nothing here can use it (CLAUDE.md §6).
// It is served on its own port without a client certificate. (*Auditor).Handler stays the link of the main
// server; neither serves an address of the other.
//
// It reuses the main server's forms and answers (package api), with the Auditor's own accounts, sessions and
// limits in the Auditor's database and on the Auditor's clock:
//
//	POST /api/setup/challenge, /api/setup/account, /api/setup/account/confirm   first password and authenticator
//	POST /api/sign-in/challenge, /api/sign-in, /api/sign-out; GET /api/me       (cookie, CSRF token, Origin)
//
// Who may set up and sign in: an active user with the role auditor in the Auditor's own blocks, holding the
// registered DSC. Nobody else (SDS 11; the Lab Manager sees alerts and signs on the main server).
//
// The other addresses are in screens_data_test.go.

import (
	"bytes"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const (
	pagesOrigin = "https://auditor.lab.example"
	portalIP    = "10.20.4.15"
	portalPass  = "Auditor-Passphrase-4417"
	indexPage   = "<!doctype html><title>auditor pages</title>"
)

type portal struct {
	*site
	t   *testing.T
	h   http.Handler
	cfg auditor.ScreensConfig
	// secrets of the officers who have set up
	totp map[string][]byte
}

func newPortal(t *testing.T, s *site) *portal {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(indexPage), 0o444); err != nil {
		t.Fatal(err)
	}
	web, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { web.Close() })
	p := &portal{site: s, t: t, totp: map[string][]byte{},
		cfg: auditor.ScreensConfig{Secrets: auth.Secrets{Key: [32]byte{7}}, Origin: pagesOrigin, Web: web}}
	p.open()
	return p
}

// open makes the handler again, as after a restart.
func (p *portal) open() {
	p.t.Helper()
	h, err := p.aud.Screens(p.cfg)
	if err != nil {
		p.t.Fatalf("Screens: %v", err)
	}
	p.h = h
}

type visitor struct {
	cookies []*http.Cookie
	csrf    string
}

// request is what the Auditor's pages send. edit may change it.
func (p *portal) request(v *visitor, method, path string, body any, edit ...func(*http.Request)) *httptest.ResponseRecorder {
	p.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			p.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, path, reader)
	r.RemoteAddr = portalIP + ":40000"
	r.Header.Set("Origin", pagesOrigin)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if v != nil {
		for _, c := range v.cookies {
			r.AddCookie(c)
		}
		if method != http.MethodGet {
			r.Header.Set("X-CSRF-Token", v.csrf)
		}
	}
	for _, e := range edit {
		e(r)
	}
	rec := httptest.NewRecorder()
	p.h.ServeHTTP(rec, r)
	return rec
}

// want wants the status, and reads a JSON answer into out when it is given.
func (p *portal) want(rec *httptest.ResponseRecorder, status int, what string, out any) {
	p.t.Helper()
	if rec.Code != status {
		p.t.Fatalf("%s: status %d %q, want %d", what, rec.Code, rec.Body, status)
	}
	if out == nil {
		return
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		p.t.Fatalf("%s: Content-Type %q, want application/json", what, ct)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		p.t.Fatalf("%s: %v in %q", what, err, rec.Body)
	}
}

func (p *portal) get(v *visitor, path string, out any) {
	p.t.Helper()
	p.want(p.request(v, "GET", path, nil), http.StatusOK, "GET "+path, out)
}

// token is the officer's DSC: the chain and a signature over msg.
func (p *portal) token(o audittest.Actor, msg []byte) (chain [][]byte, sig []byte) {
	p.t.Helper()
	s := p.pki.Sign(o.Cert, o.ID, msg)
	for _, c := range s.Certs {
		der, err := base64.StdEncoding.DecodeString(c)
		if err != nil {
			p.t.Fatal(err)
		}
		chain = append(chain, der)
	}
	sig, err := base64.StdEncoding.DecodeString(s.Sig)
	if err != nil {
		p.t.Fatal(err)
	}
	return chain, sig
}

// challenge asks for a challenge at path and signs it with the token of o.
func (p *portal) challenge(path string, o audittest.Actor) map[string]any {
	p.t.Helper()
	var c struct {
		ID        string
		Challenge []byte
	}
	p.want(p.request(nil, "POST", path, nil), http.StatusOK, path, &c)
	chain, sig := p.token(o, c.Challenge)
	return map[string]any{"id": c.ID, "chain": chain, "signature": sig}
}

// beginSetup is the first step of the account set-up of o.
func (p *portal) beginSetup(o audittest.Actor, password string) *httptest.ResponseRecorder {
	p.t.Helper()
	body := p.challenge("/api/setup/challenge", o)
	body["user_id"], body["password"] = o.ID, password
	return p.request(nil, "POST", "/api/setup/account", body)
}

// setUp gives o a password and an authenticator.
func (p *portal) setUp(o audittest.Actor) {
	p.t.Helper()
	var got struct {
		SetupID string `json:"setup_id"`
		Secret  string `json:"secret"`
		OTPAuth string `json:"otpauth"`
	}
	p.want(p.beginSetup(o, portalPass), http.StatusOK, "set-up of "+o.ID, &got)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(got.Secret)
	if err != nil || len(secret) < 20 || !strings.HasPrefix(got.OTPAuth, "otpauth://totp/") {
		p.t.Fatalf("set-up answer %+v: %v", got, err)
	}
	p.want(p.request(nil, "POST", "/api/setup/account/confirm",
		map[string]any{"setup_id": got.SetupID, "otp": auth.TOTPCode(secret, p.clk.Now())}), http.StatusNoContent, "confirm", nil)
	p.totp[o.ID] = secret
}

// attempt is one sign-in. A new code is used each time.
func (p *portal) attempt(o audittest.Actor, password, code string) *httptest.ResponseRecorder {
	p.t.Helper()
	body := p.challenge("/api/sign-in/challenge", o)
	body["user_id"], body["password"], body["otp"] = o.ID, password, code
	return p.request(nil, "POST", "/api/sign-in", body)
}

func (p *portal) code(o audittest.Actor) string {
	p.clk.advance(30 * time.Second)
	return auth.TOTPCode(p.totp[o.ID], p.clk.Now())
}

// signIn signs o in and returns the session as the page holds it.
func (p *portal) signIn(o audittest.Actor) *visitor {
	p.t.Helper()
	if p.totp[o.ID] == nil {
		p.setUp(o)
	}
	rec := p.attempt(o, portalPass, p.code(o))
	p.want(rec, http.StatusNoContent, "sign-in of "+o.ID, nil)
	v := &visitor{cookies: rec.Result().Cookies()}
	if len(v.cookies) != 1 || !v.cookies[0].HttpOnly || !v.cookies[0].Secure || v.cookies[0].SameSite != http.SameSiteStrictMode {
		p.t.Fatalf("session cookie %+v: want one, HttpOnly, Secure, SameSite=Strict", v.cookies)
	}
	var me struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
		CSRF   string `json:"csrf_token"`
	}
	p.get(v, "/api/me", &me)
	if me.UserID != o.ID || me.Role != "auditor" || me.CSRF == "" {
		p.t.Fatalf("/api/me = %+v", me)
	}
	v.csrf = me.CSRF
	return v
}

func TestScreens_NeedsItsOriginAndPages_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	for name, cfg := range map[string]auditor.ScreensConfig{
		"no origin": {Secrets: p.cfg.Secrets, Web: p.cfg.Web},
		"no pages":  {Secrets: p.cfg.Secrets, Origin: pagesOrigin},
	} {
		if _, err := s.aud.Screens(cfg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSignIn_AuditorWithPasswordCodeAndDSC_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	v := p.signIn(audittest.AU)

	// Each factor is needed, and every refusal looks the same.
	refused := map[string]*httptest.ResponseRecorder{
		"wrong password": p.attempt(audittest.AU, "Not-The-Passphrase-1", p.code(audittest.AU)),
		"wrong code":     p.attempt(audittest.AU, portalPass, "000000"),
		"another officer's token": func() *httptest.ResponseRecorder {
			body := p.challenge("/api/sign-in/challenge", audittest.LM)
			body["user_id"], body["password"], body["otp"] = audittest.AU.ID, portalPass, p.code(audittest.AU)
			return p.request(nil, "POST", "/api/sign-in", body)
		}(),
		"no challenge": p.request(nil, "POST", "/api/sign-in", map[string]any{"id": "", "user_id": audittest.AU.ID,
			"password": portalPass, "otp": p.code(audittest.AU)}),
	}
	var words []string
	for name, rec := range refused {
		if rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %q, want 401 and no cookie", name, rec.Code, rec.Body)
		}
		words = append(words, rec.Body.String())
	}
	if len(slices.Compact(words)) != 1 {
		t.Errorf("the refusals differ: %q", words)
	}

	p.want(p.request(v, "POST", "/api/sign-out", nil), http.StatusNoContent, "sign-out", nil)
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "after sign-out", nil)
}

// SDS 11: only the Auditor enters here. An admin therefore never reaches the audit log (FR-ADM-02).
func TestSignIn_NoOtherRoleSetsUpOrSignsIn_FR_AUTH_03_FR_ADM_02(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	for _, o := range []audittest.Actor{audittest.SA, audittest.LM, audittest.IO, audittest.TL, audittest.AN} {
		p.want(p.beginSetup(o, portalPass), http.StatusUnauthorized, "set-up of "+string(o.Role), nil)
		p.want(p.attempt(o, portalPass, "123456"), http.StatusUnauthorized, "sign-in of "+string(o.Role), nil)
	}
	// Installation of the first users is not an address of this server.
	for _, path := range []string{"/api/setup/installation/prepare", "/api/setup/installation/commit"} {
		p.want(p.request(nil, "POST", path, map[string]any{}), http.StatusNotFound, path, nil)
	}
}

// CLAUDE.md §6: the two servers share no credentials.
func TestSignIn_TheMainServersCredentialsDoNotWorkHere_FR_AUD_09(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	secret := bytes.Repeat([]byte{9}, 20)
	if err := p.cfg.Secrets.SetCredentials(t.Context(), p.main, audittest.AU.ID, portalPass, secret); err != nil {
		t.Fatal(err)
	}
	p.clk.advance(time.Minute)
	p.want(p.attempt(audittest.AU, portalPass, auth.TOTPCode(secret, p.clk.Now())), http.StatusUnauthorized,
		"sign-in with the main server's password", nil)
}

func TestSetup_IsDoneOnceAndSurvivesARestart_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	p.setUp(audittest.AU)
	p.want(p.beginSetup(audittest.AU, "Another-Passphrase-9902"), http.StatusUnauthorized, "a second set-up", nil)
	p.want(p.beginSetup(audittest.AU, "short"), http.StatusUnprocessableEntity, "a short password", nil)
	p.open()
	p.signIn(audittest.AU)
}

func TestSignIn_ADeactivatedAuditorLosesAccessAtOnce_FR_AUTH_03(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	s.c.At = p.clk.Now()
	prop := s.c.Propose(audittest.SA, audittest.AU, "Auditor", false)
	s.c.Confirm(audittest.LM, prop)
	for _, b := range s.c.Blocks[count(t, s.admin, "blocks"):] {
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "session of a closed account", nil)
	p.want(p.attempt(audittest.AU, portalPass, p.code(audittest.AU)), http.StatusUnauthorized, "sign-in", nil)
}

func TestSignIn_ACancelledDSCIsRefused_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	p.setUp(audittest.AU)
	p.clk.advance(time.Minute)
	audittest.StoreList(t, s.admin, s.pki.List(p.clk.Now(), s.pki.Revoked(audittest.AU.Cert, p.clk.Now())))
	p.want(p.attempt(audittest.AU, portalPass, p.code(audittest.AU)), http.StatusUnauthorized, "a cancelled DSC", nil)
}

// SDS 12: five wrong attempts of the token holder, counted for the account; others cannot lock the officer out.
func TestSignIn_LimitsWrongAttempts_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	p.setUp(audittest.AU)
	// Without the token: the typed ID and the address are limited, not the officer.
	for range 8 {
		p.request(nil, "POST", "/api/sign-in", map[string]any{"id": "x", "user_id": audittest.AU.ID, "password": "p", "otp": "000000"},
			func(r *http.Request) { r.RemoteAddr = "10.9.9.9:1000" })
	}
	p.signIn(audittest.AU)
	for range 5 {
		p.want(p.attempt(audittest.AU, "Not-The-Passphrase-1", p.code(audittest.AU)), http.StatusUnauthorized, "attempt", nil)
	}
	rec := p.attempt(audittest.AU, portalPass, p.code(audittest.AU))
	p.want(rec, http.StatusTooManyRequests, "the sixth attempt, with the right password", nil)
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	p.clk.advance(16 * time.Minute)
	p.want(p.attempt(audittest.AU, portalPass, p.code(audittest.AU)), http.StatusNoContent, "after 15 minutes", nil)
}

// D-11: 2 hours without use, 12 hours in all, by the Auditor's clock.
func TestSession_EndsByTheAuditorsClock_FR_AUTH_05(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	v := p.signIn(audittest.AU)
	p.clk.advance(2*time.Hour + time.Minute)
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "idle for two hours", nil)

	v = p.signIn(audittest.AU)
	for range 7 {
		p.clk.advance(110 * time.Minute)
		if rec := p.request(v, "GET", "/api/me", nil); rec.Code != http.StatusOK {
			return // ended at 12 hours
		}
	}
	t.Error("a session in use did not end after 12 hours")
}

// every is every address of the Auditor's pages that needs a session.
var everyAddress = []struct{ method, path string }{
	{"POST", "/api/sign-out"}, {"GET", "/api/me"},
	{"GET", "/api/state"}, {"GET", "/api/checks"}, {"POST", "/api/checks/run"}, {"GET", "/api/ledger"},
	{"GET", "/api/alerts"}, {"GET", "/api/alerts/1"},
	{"GET", "/api/incidents"}, {"GET", "/api/incidents/1"}, {"PUT", "/api/incidents/1/record"},
	{"POST", "/api/incidents/1/prepare"}, {"POST", "/api/incidents/1/sign"},
	{"GET", "/api/audit"},
	{"GET", "/api/maintenance"}, {"POST", "/api/maintenance/prepare"}, {"POST", "/api/maintenance/sign"},
	{"GET", "/api/clock-records"}, {"POST", "/api/clock-records/prepare"}, {"POST", "/api/clock-records/sign"},
}

func TestScreens_EveryAddressNeedsASessionTheCSRFTokenAndItsOrigin_FR_AUTH_03(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	v := p.signIn(audittest.AU)
	evil := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
	for _, a := range everyAddress {
		name := a.method + " " + a.path
		var body any
		if a.method != "GET" {
			body = map[string]any{}
		}
		p.want(p.request(nil, a.method, a.path, body), http.StatusUnauthorized, "no session: "+name, nil)
		forged := &visitor{cookies: []*http.Cookie{{Name: v.cookies[0].Name, Value: strings.Repeat("A", 43)}}, csrf: v.csrf}
		p.want(p.request(forged, a.method, a.path, body), http.StatusUnauthorized, "made-up session: "+name, nil)
		p.want(p.request(v, a.method, a.path, body, evil), http.StatusForbidden, "another origin: "+name, nil)
		if a.method != "GET" {
			p.want(p.request(&visitor{cookies: v.cookies, csrf: "wrong"}, a.method, a.path, body), http.StatusForbidden,
				"no CSRF token: "+name, nil)
		}
	}
	p.get(v, "/api/me", nil) // none of the above ended the session
}

// The Auditor reads: no address takes a case action, and the link of the main server is not served here.
func TestScreens_NoAddressChangesACaseOrTakesTheMainServersCalls_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	blocks := count(t, s.admin, "blocks")
	for _, a := range []struct{ method, path string }{
		{"POST", "/api/actions/prepare"}, {"POST", "/api/actions/commit"}, {"POST", "/api/files"}, {"POST", "/api/drafts"},
		{"GET", "/api/cases/timeline"}, {"GET", "/api/dashboard"}, {"POST", "/api/users/changes/prepare"},
		{"POST", "/api/blocks"}, {"POST", "/api/events"}, {"POST", "/api/dblog"},
	} {
		var body any
		if a.method != "GET" {
			body = map[string]any{}
		}
		p.want(p.request(v, a.method, a.path, body), http.StatusNotFound, a.method+" "+a.path, nil)
	}
	// These are no API here: at most the pages answer them, and the pages take no POST.
	for _, path := range []string{"/blocks", "/events", "/dblog", "/clock", "/checks", "/checks/full", "/incidents/1/sign"} {
		if rec := p.request(v, "POST", path, map[string]any{}); rec.Code < 400 {
			t.Errorf("POST %s: %d, want a refusal", path, rec.Code)
		}
	}
	if n := count(t, s.admin, "blocks"); n != blocks {
		t.Errorf("%d blocks, were %d", n, blocks)
	}
	// And the link serves no page address, even to the holder of the certificate.
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	ts := audittest.ServeTLS(t, s.aud.Handler(), auditor.ServerTLS(server.TLS, main.FP))
	client := (&httpEnv{server: server, main: main}).client(t, 0, main.TLS)
	for _, path := range []string{"/api/sign-in/challenge", "/api/state", "/api/audit"} {
		status, _ := do(t, client, "GET", ts.URL+path, nil)
		if status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
			t.Errorf("link GET %s: %d, want 404", path, status)
		}
	}
}

func TestScreens_SecurityHeadersAndThePages_FR_AUD_09(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	for _, path := range []string{"/", "/alerts", "/api/me", "/nothing.js"} {
		h := p.request(nil, "GET", path, nil).Header()
		csp := h.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "connect-src 'self' http://127.0.0.1:47615", "frame-ancestors 'none'", "object-src 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: policy %q lacks %q", path, csp, want)
			}
		}
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "same-origin" || h.Get("Strict-Transport-Security") == "" {
			t.Errorf("%s: headers %v", path, h)
		}
		if strings.HasPrefix(path, "/api/") && h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", path, h.Get("Cache-Control"))
		}
	}
	if rec := p.request(nil, "GET", "/", nil); rec.Code != http.StatusOK || rec.Body.String() != indexPage {
		t.Errorf("GET /: %d %q, want the built page", rec.Code, rec.Body)
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// Not parallel: it takes the process's log.
func TestScreens_NoSecretInTheLogOrTheAuditLog_FR_AUTH_04(t *testing.T) {
	out := &lockedBuffer{}
	before, flags := slog.Default(), log.Flags()
	writer := log.Writer()
	slog.SetDefault(slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(out)
	defer func() { slog.SetDefault(before); log.SetOutput(writer); log.SetFlags(flags) }()

	p := newPortal(t, newSite(t))
	v := p.signIn(audittest.AU)
	const typed = "Typed-As-A-User-ID-By-Mistake-77"
	p.attempt(audittest.Actor{ID: typed, Cert: audittest.AU.Cert}, "Wrong-Passphrase-5531", "000000")
	p.attempt(audittest.AU, "Wrong-Passphrase-5531", p.code(audittest.AU))
	all := p.request(v, "GET", "/api/audit", nil)
	p.want(all, http.StatusOK, "audit log", nil)
	for _, secret := range []string{portalPass, "Wrong-Passphrase-5531", typed, v.cookies[0].Value, v.csrf,
		base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(p.totp[audittest.AU.ID]),
		base64.StdEncoding.EncodeToString(p.totp[audittest.AU.ID])} {
		out.mu.Lock()
		logged := out.b.String()
		out.mu.Unlock()
		if strings.Contains(logged, secret) || strings.Contains(all.Body.String(), secret) {
			t.Errorf("a secret is in the log or the audit log: %.12q", secret)
		}
	}
}
