package api

// The audit log of requests (FR-LOG-01, SDS §12): every request that acts, every opening of a case and every
// refused attempt gives exactly one event. A handler that writes its own event (sign-in, sign-out and others)
// gives that one. For every other request the event is written here, when the answer is about to start.
//
// limit: the event of a change is written after the change is saved, in a transaction of its own: a signed or
// session action after its block, and also a saved draft, a file upload and every other save. A server that stops
// between the two, or cannot write the event, leaves the change without it. Upgrade path: queue the event in the
// transaction that saves the change.

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// auditWait is how long the writing of one event may take.
const auditWait = 10 * time.Second

// limited is the limit of the entries of requests without a session. Its own entries are of no one request, so no
// request's context is used.
func limited(now func() time.Time, accounts Accounts) *auditlog.Limit {
	return auditlog.NewLimit(now, func(e auditlog.Event) error {
		ctx, cancel := context.WithTimeout(context.Background(), auditWait)
		defer cancel()
		return accounts.Record(ctx, e)
	})
}

// admitRefusal tells whether an attempt that was refused before any password or code was checked gets its entry,
// by the limit of such attempts. holder is the officer whose DSC the caller showed, or empty. An attempt over the
// limit is marked as recorded: the entry of the limit stands for it.
func admitRefusal(ctx context.Context, l *auditlog.Limit, holder string, r *http.Request) bool {
	ok := false
	if holder != "" {
		ok = l.AdmitUser(holder)
	} else {
		ok = l.Admit(address(r))
	}
	if !ok {
		auditlog.Written(ctx)
	}
	return ok
}

// audited is the answer to one request. It queues the event of the request before the first byte is sent.
type audited struct {
	http.ResponseWriter
	r        *http.Request
	accounts Accounts
	event    *auditlog.Request
	anon     *auditlog.Limit // of the entries of requests without a session
	route    *Route          // nil for an address that the server does not have
	sess     *auth.Session   // nil when nobody is signed in, and on a public route
	started  bool
	withheld bool // the answer must not be sent
}

func (a *audited) Unwrap() http.ResponseWriter { return a.ResponseWriter }

func (a *audited) Write(p []byte) (int, error) {
	a.WriteHeader(http.StatusOK)
	if a.withheld {
		return len(p), nil // dropped: the 500 is already sent
	}
	return a.ResponseWriter.Write(p)
}

func (a *audited) WriteHeader(status int) {
	if a.started || status < http.StatusOK {
		return
	}
	a.started = true
	// What cannot be recorded is not shown, and a refusal that cannot be recorded is answered as a fault. An
	// action that was taken is answered as it is: the answer must not say that nothing happened.
	read := a.r.Method == http.MethodGet || a.r.Method == http.MethodHead
	if !a.record(status) && (read || status >= http.StatusBadRequest) {
		a.withheld = true
		a.Header().Del("Cms-Error")
		http.Error(a.ResponseWriter, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	a.ResponseWriter.WriteHeader(status)
}

// record queues the event of the request, unless the handler has stored its own, the request needs none or it is
// one without a session over the limit (auditlog.Limit). It reports false when the event could not be stored.
func (a *audited) record(status int) bool {
	a.anon.Flush()
	refused := status >= http.StatusBadRequest
	if a.event.Done || !refused && a.route != nil && a.route.Quiet {
		return true
	}
	// Also after a fault of the server: a caller can bring one about, and nothing shows that there was a session.
	if a.sess == nil && !a.anon.Admit(address(a.r)) {
		return true
	}
	result := "ok"
	if refused {
		code := a.Header().Get("Cms-Error")
		if code == "" {
			code = strings.ReplaceAll(strings.ToLower(http.StatusText(status)), " ", "_")
		}
		result = "refused:" + code
	}
	// The address of the route, or else the path as it was sent. Never the query or the body: they can hold
	// anything the caller typed.
	action, target := a.r.Method+" "+a.r.URL.EscapedPath(), a.event.Target
	if a.route != nil {
		action = a.route.Method + " " + a.route.Path
		if ref := a.r.URL.Query().Get("case"); target == "" && cases.ValidRef(ref) {
			target = ref
		}
	}
	if a.event.Detail != "" {
		action += " " + a.event.Detail
	}
	e := auditlog.Event{Time: time.Now(), IP: address(a.r), Action: action, Target: target, Result: result}
	if a.sess != nil {
		e.UserID, e.Role = a.sess.UserID, string(a.sess.Role)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.r.Context()), auditWait)
	defer cancel()
	if err := a.accounts.Record(ctx, e); err != nil {
		slog.Error("api: a request was not recorded in the audit log", "action", e.Action, "user", e.UserID,
			"result", e.Result, "err", err)
		return false
	}
	return true
}

// finish records a request whose handler wrote nothing, and one whose handler panicked.
func (a *audited) finish(returned bool) {
	switch {
	case a.started:
	case returned:
		a.WriteHeader(http.StatusOK)
	default:
		a.record(http.StatusInternalServerError)
	}
}
