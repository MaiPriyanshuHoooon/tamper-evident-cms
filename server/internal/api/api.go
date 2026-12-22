// Package api is the HTTP layer. It denies by default: every route is listed
// with the roles that may use it, and the router checks the session, role and
// CSRF token before any handler runs (FR-AUTH-03).
package api

import (
	"crypto/subtle"
	"crypto/x509"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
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
}

// Routes returns every endpoint the server offers. The open sign-in challenges
// and the counts of wrong attempts belong to the routes of one call, so the
// server calls it once.
func Routes(cfg Config) []Route {
	s := &signIns{cfg: cfg, challenges: newChallenges(), failures: newLimiter()}
	return []Route{
		{Method: "POST", Path: "/api/sign-in/challenge", Public: true, Handle: s.challenge},
		{Method: "POST", Path: "/api/sign-in", Public: true, Handle: s.signIn},
		{Method: "POST", Path: "/api/sign-out", Roles: auth.Roles(), Handle: s.signOut},
		{Method: "GET", Path: "/api/me", Roles: auth.Roles(), Handle: s.me},
	}
}

// New builds the handler. It refuses a route that is neither public nor given
// roles, a public route with roles, and a repeated method and path. Any other
// method and path gets 404.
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt, ok := byKey[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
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
