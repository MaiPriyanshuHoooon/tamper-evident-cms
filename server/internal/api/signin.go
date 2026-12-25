package api

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// maxBody is the largest request without a session, such as a sign-in: an ID, a
// password, a code, a certificate chain and a signature.
const maxBody = 32 << 10

// signIns serves the sign-in, sign-out and "who am I" endpoints.
type signIns struct {
	cfg        Config
	accounts   Accounts
	challenges *challenges
	failures   *limiter
	refusals   *auditlog.Limit // of the entries of attempts that failures refused
}

// ownPage reports whether the request may come from the system's own pages: a
// browser names another site in Origin.
func ownPage(w http.ResponseWriter, r *http.Request, origin string) bool {
	w.Header().Set("Cache-Control", "no-store")
	if o := r.Header.Get("Origin"); o != "" && o != origin {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return false
	}
	return true
}

// address is where the connection comes from. Headers are not read: the caller
// writes them.
func address(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("api: the answer did not reach the page", "err", err)
	}
}

// fail answers 500. The cause stays in the server's log; it never holds what
// the caller typed.
func fail(w http.ResponseWriter, what string, err error) {
	slog.Error("api: "+what, "err", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// tooMany answers 429, and says how long to wait if that is known.
func tooMany(w http.ResponseWriter, wait time.Duration) {
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.FormatInt(int64((wait+time.Second-1)/time.Second), 10))
	}
	http.Error(w, "too many attempts", http.StatusTooManyRequests)
}

// giveChallenge answers with a new challenge of store.
func giveChallenge(w http.ResponseWriter, r *http.Request, cfg Config, store *challenges) {
	if !ownPage(w, r, cfg.Origin) {
		return
	}
	id, raw, ok := store.issue(address(r), cfg.Origin, cfg.Now())
	if !ok {
		tooMany(w, 0)
		return
	}
	writeJSON(w, map[string]any{"id": id, "challenge": raw})
}

func (s *signIns) challenge(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	giveChallenge(w, r, s.cfg, s.challenges)
}

type signInForm struct {
	ID        string   `json:"id"`
	UserID    string   `json:"user_id"`
	Password  string   `json:"password"`
	OTP       string   `json:"otp"`
	Chain     [][]byte `json:"chain"`
	Signature []byte   `json:"signature"`
}

// readForm reads exactly one JSON object of known fields, of a request without a session.
// If it cannot, it answers and returns false.
func readForm(w http.ResponseWriter, r *http.Request, f any) bool { return readJSON(w, r, maxBody, f) }

// readJSON reads exactly one JSON object of known fields, at most limit bytes long.
// If it cannot, it answers and returns false.
func readJSON(w http.ResponseWriter, r *http.Request, limit int64, into any) bool {
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
		refuse(w, badType)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	// An empty body and a value that is not an object leave into as it was, so the first byte is looked at.
	var raw json.RawMessage
	err := dec.Decode(&raw)
	if err == nil && (len(raw) == 0 || raw[0] != '{') {
		err = errors.New("not an object")
	}
	if err == nil {
		if _, end := dec.Token(); end != io.EOF {
			err = errors.Join(errors.New("more than one value"), end)
		}
	}
	if err == nil {
		fields := json.NewDecoder(bytes.NewReader(raw))
		fields.DisallowUnknownFields()
		err = fields.Decode(into)
	}
	if err == nil {
		return true
	}
	// err is not sent or logged: it can quote the body, which holds secrets.
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		refuse(w, tooLarge)
	} else {
		refuse(w, badRequest)
	}
	return false
}

// parseChain returns the certificates, or none if any of them cannot be read.
// An empty chain is refused and recorded as a certificate failure.
func parseChain(der [][]byte) []*x509.Certificate {
	var chain []*x509.Certificate
	for _, d := range der {
		c, err := x509.ParseCertificate(d)
		if err != nil {
			return nil
		}
		chain = append(chain, c)
	}
	return chain
}

func (s *signIns) signIn(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var f signInForm
	if !readForm(w, r, &f) {
		return
	}
	// An attempt is checked and recorded to the end even if the caller hangs up,
	// so that hanging up cannot keep a guess out of the record.
	ctx := context.WithoutCancel(r.Context())
	ip, now := address(r), s.cfg.Now()
	// Every attempt uses up its challenge. nil, for one that is unknown, used or
	// expired, is refused like a wrong signature.
	expected, _ := s.challenges.take(f.ID, now)
	attempt := auth.Attempt{Password: f.Password, Code: f.OTP, Chain: parseChain(f.Chain),
		Challenge: expected, ChallengeSig: f.Signature}

	caller, err := s.cfg.Secrets.IdentifyIn(ctx, s.accounts, f.UserID, attempt, expected, s.cfg.Roots, now)
	if err != nil {
		fail(w, "sign-in", err)
		return
	}
	// The attempt is counted before the password is checked, so that guesses
	// sent at the same moment cannot all pass the limit.
	if wait := s.failures.admit(now, limitsFor(caller, f.UserID, ip)...); wait > 0 {
		holder := ""
		if caller.HasToken {
			holder = f.UserID
		}
		if admitRefusal(ctx, s.refusals, holder, r) {
			if err := s.cfg.Secrets.RefuseLimited(ctx, s.accounts, f.UserID, caller, ip, now); err != nil {
				fail(w, "record a limited sign-in", err)
				return
			}
		}
		tooMany(w, wait)
		return
	}

	token, _, err := s.cfg.Secrets.AuthenticateIn(ctx, s.accounts, f.UserID, attempt, expected, ip, s.cfg.Roots, now)
	if errors.Is(err, auth.ErrSignInRefused) {
		http.Error(w, auth.ErrSignInRefused.Error(), http.StatusUnauthorized)
		return
	}
	if err != nil {
		fail(w, "sign-in", err)
		return
	}
	s.failures.clear(f.UserID)
	http.SetCookie(w, sessionCookie(s.accounts.Cookie(), token))
	w.WriteHeader(http.StatusNoContent)
}

// sessionCookie is the cookie of a session. Sign-out clears it with the same attributes.
func sessionCookie(name, token string) *http.Cookie {
	return &http.Cookie{Name: name, Value: token, Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteStrictMode}
}

func (s *signIns) signOut(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	c, err := r.Cookie(s.accounts.Cookie())
	if err == nil {
		err = s.accounts.SignOut(context.WithoutCancel(r.Context()), c.Value, auditlog.Event{Time: s.cfg.Now(),
			UserID: sess.UserID, Role: string(sess.Role), IP: address(r), Action: "signout", Result: "ok"})
	}
	if err != nil {
		fail(w, "sign-out", err)
		return
	}
	gone := sessionCookie(s.accounts.Cookie(), "")
	gone.MaxAge = -1
	http.SetCookie(w, gone)
	w.WriteHeader(http.StatusNoContent)
}

// me tells the page who is signed in, and gives it the CSRF token for its writes.
func (s *signIns) me(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	u, found, err := s.accounts.Registered(r.Context(), sess.UserID)
	if err == nil && !found {
		err = errors.New("the user of the session is not there")
	}
	if err != nil {
		fail(w, "read the signed-in user", err)
		return
	}
	me := m{"user_id": sess.UserID, "role": sess.Role, "name": u.Name, "csrf_token": sess.CSRF}
	if mayStandIn(sess.Role) {
		a, ok, err := s.cfg.appointment(r.Context(), sess.UserID)
		var absent users.User
		if err == nil && ok {
			absent, _, err = s.accounts.Registered(r.Context(), a.For)
		}
		if err != nil {
			fail(w, "read the appointment of the signed-in user", err)
			return
		}
		if ok {
			me["acting"] = m{"for": a.For, "name": absent.Name, "role": a.Role, "until": a.Until.UTC().Format(stamp)}
		}
	}
	renewed, err := s.accounts.Renewed(r.Context(), *sess)
	if err == nil && len(renewed) > 0 {
		var text []byte
		text, err = json.Marshal(renewed)
		me["secrets_changed"] = string(text)
	}
	if err != nil {
		fail(w, "tell of a new password or authenticator", err)
		return
	}
	// The Auditor server's accounts are made on that server, not by ledger blocks.
	if s.cfg.Accounts == nil {
		changes, err := s.accountChanges(r.Context(), sess)
		if err == nil {
			err = tell(me, changes)
		}
		if err != nil {
			fail(w, "tell of a change of the account", err)
			return
		}
	}
	if n, known := s.accounts.Alerts(r.Context(), sess.Role); known {
		me["alerts"] = n
	}
	// Those who bring lists in, confirm them or oversee are told of an old one (FR-SIG-03).
	if slices.Contains(listReaders, sess.Role) {
		old, err := (&auth.RevocationLists{DB: s.cfg.DB}).OldIssuers(r.Context(), s.cfg.Now())
		if err != nil {
			fail(w, "read the age of the revocation lists", err)
			return
		}
		if len(old) > 0 {
			me["list_warning"] = auth.OldListWords(old)
		}
	}
	writeJSON(w, me)
}
