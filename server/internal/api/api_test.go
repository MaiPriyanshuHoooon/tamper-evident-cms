package api_test

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// apiDB returns a migrated database as cms_app with one user per role (u-<role>) and one block.
func apiDB(t *testing.T) *sql.DB {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	code := strings.Repeat("a", 64)
	if _, err := app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	for _, r := range auth.Roles() {
		_, err := app.Exec(`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
			VALUES ($1, 'Test Officer', $2, decode(repeat('ab', 32), 'hex'), 'SHA-256', true, 1)`, "u-"+string(r), string(r))
		if err != nil {
			t.Fatal(err)
		}
	}
	return app
}

// routes is the real route table over app.
func routes(app *sql.DB) []api.Route {
	return api.Routes(api.Config{DB: app, Roots: x509.NewCertPool(), Origin: origin, Now: time.Now})
}

type login struct {
	token string
	sess  auth.Session
}

func loginAs(t *testing.T, s auth.Sessions, r auth.Role) login {
	t.Helper()
	tok, sess, err := s.Create(context.Background(), "u-"+string(r), "10.0.0.5", time.Now()) // the router looks sessions up at time.Now(); sessions expire (D-11)
	if err != nil {
		t.Fatal(err)
	}
	return login{tok, sess}
}

func do(h http.Handler, method, path string, l *login, csrf string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if l != nil {
		req.AddCookie(&http.Cookie{Name: api.CookieName, Value: l.token})
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func isWrite(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch || m == http.MethodDelete
}

func has(roles []auth.Role, r auth.Role) bool {
	for _, x := range roles {
		if x == r {
			return true
		}
	}
	return false
}

func TestRoutes_RoleMatrix_FR_AUTH_03(t *testing.T) {
	app := apiDB(t)
	sessions := auth.Sessions{DB: app}
	h, err := api.New(routes(app), sessions)
	if err != nil {
		t.Fatal(err)
	}
	all := routes(app)
	if len(all) == 0 {
		t.Fatal("Routes() is empty")
	}
	for _, rt := range all {
		name := rt.Method + " " + rt.Path
		if rt.Public {
			continue
		}
		if code := do(h, rt.Method, rt.Path, nil, "").Code; code != http.StatusUnauthorized {
			t.Errorf("%s without a session = %d, want 401", name, code)
		}
		for _, r := range auth.Roles() {
			l := loginAs(t, sessions, r)
			csrf := ""
			if isWrite(rt.Method) {
				csrf = l.sess.CSRF
			}
			code := do(h, rt.Method, rt.Path, &l, csrf).Code
			if has(rt.Roles, r) {
				if code == http.StatusUnauthorized || code == http.StatusForbidden {
					t.Errorf("%s as %s = %d, want it allowed", name, r, code)
				}
			} else if code != http.StatusForbidden {
				t.Errorf("%s as %s = %d, want 403", name, r, code)
			}
		}
	}
}

func TestRoutes_MeOpenToAllSixRoles_FR_AUTH_03(t *testing.T) {
	var found bool
	for _, rt := range routes(nil) {
		if rt.Method == "GET" && rt.Path == "/api/me" {
			found = true
			if rt.Public || len(rt.Roles) != 6 {
				t.Errorf("GET /api/me: public %v, roles %v; want all six roles", rt.Public, rt.Roles)
			}
		}
	}
	if !found {
		t.Error("GET /api/me is not in Routes()")
	}
}

func TestMe_ReturnsUserAndRole_FR_AUTH_03(t *testing.T) {
	app := apiDB(t)
	sessions := auth.Sessions{DB: app}
	h, err := api.New(routes(app), sessions)
	if err != nil {
		t.Fatal(err)
	}
	l := loginAs(t, sessions, auth.TeamLead)
	rec := do(h, "GET", "/api/me", &l, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["user_id"] != "u-team_lead" || body["role"] != "team_lead" {
		t.Errorf("body = %v", body)
	}
}

func TestNew_RefusesBadRegistrations_FR_AUTH_03(t *testing.T) {
	ok := func(http.ResponseWriter, *http.Request, *auth.Session) {}
	s := auth.Sessions{}
	cases := map[string][]api.Route{
		"no roles and not public": {{Method: "GET", Path: "/x", Handle: ok}},
		"public with roles":       {{Method: "GET", Path: "/x", Public: true, Roles: []auth.Role{auth.IO}, Handle: ok}},
		"duplicate method+path": {
			{Method: "GET", Path: "/x", Roles: []auth.Role{auth.IO}, Handle: ok},
			{Method: "GET", Path: "/x", Roles: []auth.Role{auth.Analyst}, Handle: ok},
		},
	}
	for name, routes := range cases {
		if _, err := api.New(routes, s); err == nil {
			t.Errorf("%s: accepted, want error", name)
		}
	}
	if _, err := api.New([]api.Route{
		{Method: "GET", Path: "/x", Roles: []auth.Role{auth.IO}, Handle: ok},
		{Method: "POST", Path: "/x", Roles: []auth.Role{auth.IO}, Handle: ok},
	}, s); err != nil {
		t.Errorf("same path with different methods refused: %v", err)
	}
}

func TestRouter_UnknownRoute404_FR_AUTH_03(t *testing.T) {
	app := apiDB(t)
	sessions := auth.Sessions{DB: app}
	h, err := api.New(routes(app), sessions)
	if err != nil {
		t.Fatal(err)
	}
	l := loginAs(t, sessions, auth.SuperAdmin)
	for _, c := range [][2]string{{"GET", "/api/nope"}, {"DELETE", "/api/me"}, {"GET", "/"}} {
		if code := do(h, c[0], c[1], &l, l.sess.CSRF).Code; code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", c[0], c[1], code)
		}
	}
}

func TestRouter_RoleNotListedHandlerNotCalled_FR_AUTH_03(t *testing.T) {
	app := apiDB(t)
	sessions := auth.Sessions{DB: app}
	called := 0
	h, err := api.New([]api.Route{{Method: "GET", Path: "/only-io", Roles: []auth.Role{auth.IO},
		Handle: func(http.ResponseWriter, *http.Request, *auth.Session) { called++ }}}, sessions)
	if err != nil {
		t.Fatal(err)
	}
	l := loginAs(t, sessions, auth.Analyst)
	if code := do(h, "GET", "/only-io", &l, "").Code; code != http.StatusForbidden || called != 0 {
		t.Errorf("code %d, handler calls %d; want 403 and 0", code, called)
	}
	l2 := loginAs(t, sessions, auth.IO)
	if code := do(h, "GET", "/only-io", &l2, "").Code; code != http.StatusOK || called != 1 {
		t.Errorf("code %d, handler calls %d; want 200 and 1", code, called)
	}
}

func TestRouter_BadCookieIs401_FR_AUTH_03(t *testing.T) {
	app := apiDB(t)
	sessions := auth.Sessions{DB: app}
	h, err := api.New(routes(app), sessions)
	if err != nil {
		t.Fatal(err)
	}
	bad := login{token: "not-a-session"}
	if code := do(h, "GET", "/api/me", &bad, "").Code; code != http.StatusUnauthorized {
		t.Errorf("unknown token = %d, want 401", code)
	}
}

func TestRouter_CSRFOnWrites_FR_AUTH_03(t *testing.T) {
	app := apiDB(t)
	sessions := auth.Sessions{DB: app}
	called := 0
	h, err := api.New([]api.Route{{Method: "POST", Path: "/w", Roles: []auth.Role{auth.LabManager},
		Handle: func(w http.ResponseWriter, _ *http.Request, _ *auth.Session) { called++ }}}, sessions)
	if err != nil {
		t.Fatal(err)
	}
	l := loginAs(t, sessions, auth.LabManager)
	for name, tok := range map[string]string{"missing": "", "wrong": "x" + l.sess.CSRF, "the session token": l.token} {
		if code := do(h, "POST", "/w", &l, tok).Code; code != http.StatusForbidden {
			t.Errorf("%s CSRF = %d, want 403", name, code)
		}
	}
	if called != 0 {
		t.Fatalf("handler called %d times without a valid CSRF token", called)
	}
	if code := do(h, "POST", "/w", &l, l.sess.CSRF).Code; code == http.StatusForbidden || called != 1 {
		t.Errorf("right CSRF: code %d, calls %d; want handler called once", code, called)
	}
}

func TestRouter_GETNeedsNoCSRF_FR_AUTH_03(t *testing.T) {
	app := apiDB(t)
	sessions := auth.Sessions{DB: app}
	h, err := api.New(routes(app), sessions)
	if err != nil {
		t.Fatal(err)
	}
	l := loginAs(t, sessions, auth.Auditor)
	if code := do(h, "GET", "/api/me", &l, "").Code; code != http.StatusOK {
		t.Errorf("GET without CSRF = %d, want 200", code)
	}
}
