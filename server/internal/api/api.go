// Package api is the HTTP layer. It denies by default: every route is listed
// with the roles that may use it, and the router checks the session, role and
// CSRF token before any handler runs (FR-AUTH-03).
package api

import (
	"context"
	"crypto/ecdsa"
	"crypto/subtle"
	"crypto/x509"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/partial"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// CookieName is the session cookie. With __Host- a browser takes it only from this host, over TLS, for all paths
// and with no Domain, so no other site under the same parent name can set it (M6 A10).
const CookieName = "__Host-cms_session"

// lookupWait is how long the look-up of a session may take.
const lookupWait = 10 * time.Second

// Route is one endpoint. A route is either Public or lists the roles allowed. A Quiet route changes no record and
// shows no case: its use is not in the audit log. A refusal on it is.
type Route struct {
	Method string
	Path   string
	Public bool
	Quiet  bool
	Roles  []auth.Role
	// Acting opens the route also to an acting officer whose role acted in is one of Roles (FR-AUTH-06).
	Acting bool
	Handle func(http.ResponseWriter, *http.Request, *auth.Session)

	now func() time.Time // the server's clock, for the limit of the audit log; set by Routes
	// actingRole is the role a user acts in now; set by Routes where Acting is.
	actingRole func(ctx context.Context, userID string) (auth.Role, error)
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
	// Parts holds the large files that are on their way in parts. Without it they are not taken.
	Parts *partial.Store
	// LockKey seals and opens device lock PINs. AuditorKey checks the Auditor's receipts.
	LockKey    secrets.Key
	AuditorKey *ecdsa.PublicKey
	// Auditor is the connection to the Auditor server. Without it no case is compared with the Auditor's copy,
	// and no report is released or downloaded.
	Auditor *feed.Sender
	// Accounts is whom the sign-in endpoints serve; nil means the users of DB.
	Accounts Accounts
	// DatabaseFolder is a folder on the disk of the database, for the health figures; "" when not known.
	DatabaseFolder string
	// JobRecords is the folder where the nightly jobs record how they ended; "" when there is none.
	JobRecords string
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
		cfg.Auditor = feed.OfflineOn(cfg.DB, feed.Offline(cfg.AuditorKey))
	}
	a := &actions{cfg: cfg, lists: &auth.RevocationLists{DB: cfg.DB}}
	up := &uploads{cfg: cfg}
	d := &drafts{cfg: cfg}
	l := &lists{cfg: cfg}
	h := alerts{actions: a}
	manager := []auth.Role{auth.LabManager}
	routes := append(signInRoutes(cfg, auth.Roles()), []Route{
		{Method: "POST", Path: "/api/actions/prepare", Roles: officers, Handle: a.prepare},
		{Method: "POST", Path: "/api/actions/commit", Roles: officers, Handle: a.commit},
		{Method: "POST", Path: "/api/actions/{id}/reveal", Roles: []auth.Role{auth.Analyst}, Handle: a.reveal},
		{Method: "POST", Path: "/api/actions/{id}/refuse", Roles: officers, Handle: a.refuseSigning},
		{Method: "GET", Path: "/api/reminders", Quiet: true, Roles: auth.Roles(), Handle: l.reminders},
		{Method: "GET", Path: "/api/waiting", Quiet: true, Roles: append(slices.Clone(officers), auth.Auditor), Handle: a.waitingList},
		{Method: "POST", Path: "/api/users/changes/prepare", Roles: userChangers, Handle: a.prepareUserChange},
		{Method: "POST", Path: "/api/users/changes/commit", Roles: userChangers, Handle: a.commitUserChange},
		{Method: "POST", Path: "/api/files", Acting: true, Roles: []auth.Role{auth.IO, auth.LabManager, auth.Analyst}, Handle: up.upload},
		{Method: "POST", Path: "/api/drafts", Roles: []auth.Role{auth.IO}, Handle: d.create},
		{Method: "POST", Path: "/api/drafts/check", Roles: []auth.Role{auth.IO}, Handle: a.checkForm},
		{Method: "PUT", Path: "/api/drafts/{id}", Roles: []auth.Role{auth.IO}, Handle: d.save},
		{Method: "PUT", Path: "/api/drafts/{id}/items/{mark}/lock", Roles: []auth.Role{auth.IO}, Handle: d.lock},
		{Method: "POST", Path: "/api/drafts/{id}/delete", Roles: []auth.Role{auth.IO}, Handle: d.remove},
		{Method: "GET", Path: "/api/dashboard", Quiet: true, Roles: officers, Handle: l.dashboard},
		{Method: "GET", Path: "/api/cases/search", Roles: officers, Handle: l.search},
		{Method: "GET", Path: "/api/alerts", Quiet: true, Roles: manager, Handle: h.list},
		{Method: "GET", Path: "/api/maintenance", Quiet: true, Roles: auth.Roles(), Handle: h.maintenance},
		{Method: "POST", Path: "/api/incidents/{alert}/release", Roles: manager, Handle: h.release},
		{Method: "GET", Path: "/api/figures", Roles: manager, Handle: l.figures},
		{Method: "GET", Path: "/api/users", Quiet: true, Roles: []auth.Role{auth.SuperAdmin}, Handle: l.users},
		{Method: "GET", Path: "/api/cases/timeline", Roles: officers, Handle: l.timeline},
		{Method: "GET", Path: "/api/cases/receive", Roles: []auth.Role{auth.Analyst}, Handle: l.receive},
		{Method: "GET", Path: "/api/cases/return", Roles: []auth.Role{auth.IO}, Handle: l.giveBack},
		{Method: "GET", Path: "/api/cases/record", Roles: officers, Handle: l.record},
		{Method: "GET", Path: "/api/acting", Quiet: true, Roles: userChangers, Handle: l.acting},
		{Method: "GET", Path: "/api/drafts", Roles: []auth.Role{auth.IO}, Handle: d.list},
		{Method: "GET", Path: "/api/drafts/{id}", Roles: []auth.Role{auth.IO}, Handle: d.read},
	}...)
	routes = append(routes, up.routes()...)
	routes = append(routes, l.filesRoutes()...)
	routes = append(routes, a.listRoutes()...)
	routes = append(routes, l.courtRoutes()...)
	var all []Route
	routes = append(routes, rolesRoute(func() []Route { return all }),
		Route{Method: "GET", Path: "/api/health", Roles: []auth.Role{auth.SuperAdmin}, Handle: cfg.health},
		Route{Method: "GET", Path: "/api/backups", Roles: []auth.Role{auth.SuperAdmin}, Handle: cfg.backups})
	all = routes
	return ownPagesOnly(cfg, routes)
}

// signInRoutes are sign-in, sign-out and "who am I", for the roles that may use these pages.
func signInRoutes(cfg Config, roles []auth.Role) []Route {
	s := &signIns{cfg: cfg, accounts: cfg.accounts(), challenges: newChallenges(forSignIn), failures: newLimiter(),
		refusals: limited(cfg.Now, cfg.accounts())}
	return []Route{
		{Method: "POST", Path: "/api/sign-in/challenge", Public: true, Quiet: true, Handle: s.challenge},
		{Method: "POST", Path: "/api/sign-in", Public: true, Handle: s.signIn},
		{Method: "POST", Path: "/api/sign-out", Roles: roles, Handle: s.signOut},
		{Method: "GET", Path: "/api/me", Quiet: true, Roles: roles, Handle: s.me},
	}
}

// AccountRoutes returns sign-in and account set-up alone, for pages whose users all have the roles: the Auditor
// server's. Like Routes, the server calls it once.
func AccountRoutes(cfg Config, roles []auth.Role) []Route {
	return append(ownPagesOnly(cfg, signInRoutes(cfg, roles)), accountSetupRoutes(newSetup(cfg))...)
}

func ownPagesOnly(cfg Config, routes []Route) []Route {
	for i := range routes {
		routes[i].Handle = OnlyOwnPages(cfg.Origin, routes[i].Handle)
		routes[i].now = cfg.Now
		if routes[i].Acting {
			routes[i].actingRole = cfg.actingRole
		}
	}
	return routes
}

// OnlyOwnPages puts the check of ownPage before a handler, on every route.
func OnlyOwnPages(origin string, next func(http.ResponseWriter, *http.Request, *auth.Session)) func(http.ResponseWriter, *http.Request, *auth.Session) {
	return func(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
		if ownPage(w, r, origin) {
			next(w, r, sess)
		}
	}
}

// New builds the handler. It refuses a route that is neither public nor given
// roles, a public route with roles, and a repeated method and path. Any other
// method and path gets 404. Every request is put into the audit log of the database
// of sessions (audit.go). A part of a path written as {name} stands for any one
// part, which the handler reads with r.PathValue.
func New(routes []Route, sessions auth.Sessions) (http.Handler, error) {
	return Serve(routes, Config{DB: sessions.DB}.accounts())
}

// Serve is New with the sessions and the audit log of accounts.
func Serve(routes []Route, accounts Accounts) (http.Handler, error) {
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
	now := time.Now
	if i := slices.IndexFunc(table, func(rt Route) bool { return rt.now != nil }); i >= 0 {
		now = table[i].now
	}
	anon := limited(now, accounts)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, event := auditlog.ForRequest(r.Context())
		r = r.WithContext(readingOnce(ctx))
		a := &audited{ResponseWriter: w, r: r, accounts: accounts, event: event, anon: anon}
		returned := false
		defer func() { a.finish(returned) }()
		serve(a, r, table, accounts)
		returned = true
	}), nil
}

func serve(a *audited, r *http.Request, table []Route, accounts Accounts) {
	i := slices.IndexFunc(table, func(rt Route) bool { return rt.Method == r.Method && matches(rt.Path, r) })
	if i < 0 {
		// Who asked for what is not there is recorded too.
		sess, status := signedIn(r, accounts)
		if status == http.StatusInternalServerError {
			http.Error(a, http.StatusText(status), status)
			return
		}
		a.sess = sess
		http.NotFound(a, r)
		return
	}
	rt := table[i]
	a.route = &rt
	if rt.Public {
		rt.Handle(a, r, nil)
		return
	}
	sess, status := authorise(r, rt, accounts)
	a.sess = sess
	if status == http.StatusForbidden && !slices.Contains(rt.Roles, sess.Role) {
		refuse(a, notAllowed)
		return
	}
	if status != 0 {
		http.Error(a, http.StatusText(status), status)
		return
	}
	rt.Handle(a, r, sess)
}

// matches reports whether the path of r is the path of a route, and keeps the parts that stand for a {name}.
// The path is cut before it is unescaped, so that a part may hold a "/" (an item mark may). A part that the database
// cannot hold as text (a zero byte, bytes that are no UTF-8) names nothing, for every address with a {name}.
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
		if name, ok := strings.CutPrefix(w, "{"); ok && part != "" && utf8NoNUL(part) {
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

// signedIn returns the session of the request, or the HTTP status that says why there is none.
func signedIn(r *http.Request, accounts Accounts) (*auth.Session, int) {
	c, err := r.Cookie(accounts.Cookie())
	if err != nil {
		return nil, http.StatusUnauthorized
	}
	// To the end even if the caller hangs up: the audit log names who asked.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), lookupWait)
	defer cancel()
	sess, err := accounts.Lookup(ctx, c.Value)
	if errors.Is(err, auth.ErrNoSession) {
		return nil, http.StatusUnauthorized
	}
	if err != nil {
		slog.Error("api: the session could not be looked up", "err", err) // detail stays server-side
		return nil, http.StatusInternalServerError
	}
	return &sess, 0
}

// authorise returns the session, or the HTTP status that refuses the request. With a refusal of a signed-in
// user it returns the session too, so that the audit log names him or her.
func authorise(r *http.Request, rt Route, accounts Accounts) (*auth.Session, int) {
	sess, status := signedIn(r, accounts)
	if status != 0 {
		return nil, status
	}
	if !slices.Contains(rt.Roles, sess.Role) {
		if rt.actingRole == nil {
			return sess, http.StatusForbidden
		}
		acted, err := rt.actingRole(r.Context(), sess.UserID)
		if err != nil {
			slog.Error("api: the appointments could not be read", "err", err)
			return sess, http.StatusInternalServerError
		}
		if !slices.Contains(rt.Roles, acted) {
			return sess, http.StatusForbidden
		}
	}
	if rt.Method != http.MethodGet && rt.Method != http.MethodHead &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(sess.CSRF)) != 1 {
		return sess, http.StatusForbidden
	}
	return sess, 0
}
