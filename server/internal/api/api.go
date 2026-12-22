// Package api is the HTTP layer. It denies by default: every route is listed
// with the roles that may use it, and the router checks the session, role and
// CSRF token before any handler runs (FR-AUTH-03).
package api

import (
	"crypto/ecdsa"
	"crypto/subtle"
	"crypto/x509"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// CookieName is the session cookie.
const CookieName = "cms_session"

// Route is one endpoint. A route is either Public or lists the roles allowed.
type Route struct {
	Method string
	Path   string
	Public bool
	Roles  []auth.Role
	Handle func(http.ResponseWriter, *http.Request, *auth.Session)
}

// Config is what the endpoints need. Origin is the address of the web pages,
// for example https://cms.lab.example. Now is the server's clock.
type Config struct {
	DB      *sql.DB
	Secrets auth.Secrets
	Roots   *x509.CertPool
	Origin  string
	Now     func() time.Time
	// Files is the write-once store of evidence files. MaxUpload is the largest file in bytes; 0 is the
	// built-in limit.
	Files     *storage.Store
	MaxUpload int64
	// LockKey seals and opens device lock PINs. AuditorKey checks the Auditor's receipts.
	LockKey    secrets.Key
	AuditorKey *ecdsa.PublicKey
	// Auditor is the connection to the Auditor server. Without it no case is compared with the Auditor's copy,
	// and no report is released or downloaded.
	Auditor *feed.Sender
}

// The officers who work on case records. No admin or Auditor role is among them (CLAUDE.md §6).
var officers = []auth.Role{auth.IO, auth.LabManager, auth.TeamLead, auth.Analyst}

// Those who propose or confirm a change of users (FR-ADM-04). The rules for users say who may do which.
var userChangers = []auth.Role{auth.SuperAdmin, auth.LabManager, auth.Auditor}

// Routes returns every endpoint the server offers. The open sign-in challenges
// and the counts of wrong attempts belong to the routes of one call, so the
// server calls it once.
func Routes(cfg Config) []Route {
	if cfg.Auditor == nil {
		cfg.Auditor = feed.Offline(cfg.AuditorKey)
	}
	s := &signIns{cfg: cfg, challenges: newChallenges(), failures: newLimiter()}
	a := &actions{cfg: cfg, lists: &auth.RevocationLists{DB: cfg.DB}}
	up := &uploads{cfg: cfg}
	d := &drafts{cfg: cfg}
	l := &lists{cfg: cfg}
	routes := []Route{
		{Method: "POST", Path: "/api/sign-in/challenge", Public: true, Handle: s.challenge},
		{Method: "POST", Path: "/api/sign-in", Public: true, Handle: s.signIn},
		{Method: "POST", Path: "/api/sign-out", Roles: auth.Roles(), Handle: s.signOut},
		{Method: "GET", Path: "/api/me", Roles: auth.Roles(), Handle: s.me},
		{Method: "POST", Path: "/api/actions/prepare", Roles: officers, Handle: a.prepare},
		{Method: "POST", Path: "/api/actions/commit", Roles: officers, Handle: a.commit},
		{Method: "POST", Path: "/api/actions/{id}/reveal", Roles: []auth.Role{auth.Analyst}, Handle: a.reveal},
		{Method: "POST", Path: "/api/actions/{id}/refuse", Roles: officers, Handle: a.refuseSigning},
		{Method: "GET", Path: "/api/waiting", Roles: append(slices.Clone(officers), auth.Auditor), Handle: a.waitingList},
		{Method: "POST", Path: "/api/users/changes/prepare", Roles: userChangers, Handle: a.prepareUserChange},
		{Method: "POST", Path: "/api/users/changes/commit", Roles: userChangers, Handle: a.commitUserChange},
		{Method: "POST", Path: "/api/files", Roles: []auth.Role{auth.IO, auth.LabManager, auth.Analyst}, Handle: up.upload},
		{Method: "POST", Path: "/api/drafts", Roles: []auth.Role{auth.IO}, Handle: d.create},
		{Method: "PUT", Path: "/api/drafts/{id}", Roles: []auth.Role{auth.IO}, Handle: d.save},
		{Method: "PUT", Path: "/api/drafts/{id}/items/{mark}/lock", Roles: []auth.Role{auth.IO}, Handle: d.lock},
		{Method: "GET", Path: "/api/dashboard", Roles: officers, Handle: l.dashboard},
		{Method: "GET", Path: "/api/users", Roles: []auth.Role{auth.SuperAdmin}, Handle: l.users},
		{Method: "GET", Path: "/api/cases/timeline", Roles: officers, Handle: l.timeline},
		{Method: "GET", Path: "/api/cases/receive", Roles: []auth.Role{auth.Analyst}, Handle: l.receive},
		{Method: "GET", Path: "/api/cases/return", Roles: []auth.Role{auth.IO}, Handle: l.giveBack},
	}
	for i := range routes {
		routes[i].Handle = onlyOwnPages(cfg.Origin, routes[i].Handle)
	}
	return routes
}

// onlyOwnPages puts the check of ownPage before a handler, on every route.
func onlyOwnPages(origin string, next func(http.ResponseWriter, *http.Request, *auth.Session)) func(http.ResponseWriter, *http.Request, *auth.Session) {
	return func(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
		if ownPage(w, r, origin) {
			next(w, r, sess)
		}
	}
}

// New builds the handler. It refuses a route that is neither public nor given
// roles, a public route with roles, and a repeated method and path. Any other
// method and path gets 404. A part of a path written as {name} stands for any one
// part, which the handler reads with r.PathValue.
func New(routes []Route, sessions auth.Sessions) (http.Handler, error) {
	byKey := map[string]Route{}
	for _, rt := range routes {
		key := rt.Method + " " + rt.Path
		switch {
		case rt.Public == (len(rt.Roles) > 0):
			return nil, errors.New("api: route " + key + " must be public or list roles, not both or neither")
		case rt.Handle == nil:
			return nil, errors.New("api: route " + key + " has no handler")
		}
		if _, dup := byKey[key]; dup {
			return nil, errors.New("api: route " + key + " is registered twice")
		}
		byKey[key] = rt
	}
	table := slices.Clone(routes)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := slices.IndexFunc(table, func(rt Route) bool { return rt.Method == r.Method && matches(rt.Path, r) })
		if i < 0 {
			http.NotFound(w, r)
			return
		}
		rt := table[i]
		if rt.Public {
			rt.Handle(w, r, nil)
			return
		}
		sess, status := authorise(r, rt, sessions)
		if status != 0 {
			http.Error(w, http.StatusText(status), status)
			return
		}
		rt.Handle(w, r, sess)
	}), nil
}

// matches reports whether the path of r is the path of a route, and keeps the parts that stand for a {name}.
// The path is cut before it is unescaped, so that a part may hold a "/" (an item mark may).
func matches(path string, r *http.Request) bool {
	want, got := strings.Split(path, "/"), strings.Split(r.URL.EscapedPath(), "/")
	if len(want) != len(got) {
		return false
	}
	values := map[string]string{}
	for i, w := range want {
		part, err := url.PathUnescape(got[i])
		if err != nil {
			return false
		}
		if name, ok := strings.CutPrefix(w, "{"); ok && part != "" {
			values[strings.TrimSuffix(name, "}")] = part
		} else if part != w {
			return false
		}
	}
	for name, v := range values {
		r.SetPathValue(name, v)
	}
	return true
}

// authorise returns the session, or the HTTP status that refuses the request.
func authorise(r *http.Request, rt Route, sessions auth.Sessions) (*auth.Session, int) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return nil, http.StatusUnauthorized
	}
	sess, err := sessions.Lookup(r.Context(), c.Value, time.Now())
	if errors.Is(err, auth.ErrNoSession) {
		return nil, http.StatusUnauthorized
	}
	if err != nil {
		return nil, http.StatusInternalServerError // detail stays server-side
	}
	if !slices.Contains(rt.Roles, sess.Role) {
		return nil, http.StatusForbidden
	}
	if rt.Method != http.MethodGet && rt.Method != http.MethodHead &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(sess.CSRF)) != 1 {
		return nil, http.StatusForbidden
	}
	return &sess, 0
}
