package api_test

// The audit log as the main server makes it (FR-LOG-01, FR-ADM-02, SDS §12): every request that acts and every
// refused attempt gives exactly one entry in audit_queue.
//
// WHAT THESE TESTS ASSUME
//   - An entry is the one that auditlog.Queue writes: user_id, role, ip, time, result, action, target.
//   - result is "ok" for what was done and begins with "refused" for what was not.
//   - A handler that writes its own entry (signin, signout, user.change, signature.refused, case.check,
//     installation, account.setup) keeps it, and that is the one entry of the request.
//   - Where no handler writes one, action names the address of the route (its path, or the path as in
//     api.Routes). For an action that is signed it also names the ledger action, and prepare and commit differ.
//   - target is the case number when the request is about a case.
//   - A successful GET of /api/me, /api/dashboard, /api/users and /api/waiting may give an entry or none, and
//     a challenge that is given gives none. A successful opening of a case gives one.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// wholeServer serves the routes of the program: the signed-in ones and the set-up ones.
func (w *world) wholeServer() {
	w.t.Helper()
	cfg := w.config()
	h, err := api.New(slices.Concat(api.Routes(cfg), api.SetupRoutes(cfg)), auth.Sessions{DB: w.app})
	if err != nil {
		w.t.Fatal(err)
	}
	w.h = h
}

// entries sends r and returns the answer and the audit entries that it gave.
func (w *world) entries(r *http.Request) (*httptest.ResponseRecorder, []map[string]string) {
	w.t.Helper()
	before := len(w.audit())
	rec := w.serveReq(r)
	return rec, w.audit()[before:]
}

// oneEntry wants exactly one entry for r, with the address and the time of this request.
func (w *world) oneEntry(r *http.Request, what string) (*httptest.ResponseRecorder, map[string]string) {
	w.t.Helper()
	rec, got := w.entries(r)
	if len(got) != 1 {
		w.t.Errorf("%s (status %d): %d audit entries, want 1: %v", what, rec.Code, len(got), got)
		return rec, nil
	}
	e := got[0]
	if e["ip"] != addrA {
		w.t.Errorf("%s: ip %q, want the address of the connection %q", what, e["ip"], addrA)
	}
	at, err := time.Parse("2006-01-02T15:04:05Z", e["time"])
	if err != nil || time.Since(at).Abs() > 5*time.Minute {
		w.t.Errorf("%s: time %q, want now in UTC", what, e["time"])
	}
	if e["action"] == "" {
		w.t.Errorf("%s: no action", what)
	}
	return rec, e
}

// want compares the user, the role and the kind of result of an entry.
func (w *world) wantWho(e map[string]string, who, result, what string) {
	w.t.Helper()
	if e == nil {
		return
	}
	role := ""
	if who != "" {
		role = string(w.officers[who].role)
	}
	if e["user_id"] != who && !(who == "" && e["user_id"] == "unknown") {
		w.t.Errorf("%s: user %q, want %q", what, e["user_id"], who)
	}
	if e["role"] != role {
		w.t.Errorf("%s: role %q, want %q", what, e["role"], role)
	}
	if !strings.HasPrefix(e["result"], result) {
		w.t.Errorf("%s: result %q, want %s", what, e["result"], result)
	}
}

// namesRoute reports whether the action names the address of the route or of the request.
func namesRoute(e map[string]string, route string, r *http.Request) bool {
	_, path, _ := strings.Cut(route, " ")
	return strings.Contains(e["action"], path) || strings.Contains(e["action"], r.URL.Path)
}

func (w *world) shotRequest(s shot, l *login) *http.Request {
	var r *http.Request
	if s.body == nil {
		r = request(l, s.method, s.path, s.contentType, nil)
	} else {
		r = request(l, s.method, s.path, s.contentType, bytes.NewReader(s.body))
	}
	if s.method == "GET" {
		r.Header.Del("Origin")
	}
	return r
}

var openOfACase = []string{"GET /api/cases/timeline", "GET /api/cases/receive", "GET /api/cases/return"}

func TestAuditLog_EveryRefusedRequestGivesOneEntry_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	for _, row := range routeTable() {
		t.Run(row.route, func(t *testing.T) {
			w.t = t
			w.serve(w.config()) // a new count of the entries without a session (D-59): all rows share one minute
			method, path, _ := strings.Cut(row.route, " ")
			s := shot{method: method, path: path}
			if row.roles == nil {
				r := request(nil, method, path, "application/json", strings.NewReader("{}"))
				r.Header.Set("Origin", "https://evil.example")
				_, e := w.oneEntry(r, "another origin")
				w.wantWho(e, "", "refused", "another origin")
				return
			}
			check := func(what, who string, r *http.Request, named bool) {
				_, e := w.oneEntry(r, what)
				w.wantWho(e, who, "refused", what)
				if named && e != nil && !namesRoute(e, row.route, r) {
					t.Errorf("%s: action %q does not name the address", what, e["action"])
				}
			}
			who := officerOf[row.roles[0]]
			delete(w.logins, who)
			check("no session", "", w.shotRequest(s, nil), true)
			check("an unknown session", "", w.shotRequest(s, &login{token: "no-such-token", sess: w.as(who).sess}), true)
			r := w.shotRequest(s, w.as(who))
			r.Header.Set("Origin", "https://evil.example")
			check("another origin", who, r, false)
			if isWrite(method) {
				r = w.shotRequest(s, w.as(who))
				r.Header.Del("X-CSRF-Token")
				check("no CSRF token", who, r, true)
			}
			for _, role := range auth.Roles() {
				if !has(row.roles, role) {
					o := officerOf[role]
					delete(w.logins, o)
					check("the role "+string(role), o, w.shotRequest(s, w.as(o)), true)
				}
			}
			// Another officer's case, draft or prepared action.
			for _, role := range row.roles {
				if row.other == nil || has(row.everyCase, role) {
					continue
				}
				o := officerOf[role]
				delete(w.logins, o)
				sh, caller := row.other(w, o), o
				if row.route == "POST /api/actions/{id}/reveal" {
					caller = uAN2
				}
				check("of somebody else, as "+string(role), caller, w.shotRequest(sh, w.as(caller)), false)
			}
		})
	}
}

func TestAuditLog_EveryRequestThatActsAndEveryOpeningOfACaseGivesOneEntry_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	for _, row := range routeTable() {
		t.Run(row.route, func(t *testing.T) {
			w.t = t
			method, path, _ := strings.Cut(row.route, " ")
			if row.roles == nil {
				return // the sign-in routes: TestSignIn_* and the challenge, which gives no entry
			}
			for _, role := range row.roles {
				who := officerOf[role]
				delete(w.logins, who)
				sh := row.own(w, who)
				r := w.shotRequest(sh, w.as(who))
				rec, got := w.entries(r)
				if rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
					t.Fatalf("%s as %s: %d %q", row.route, role, rec.Code, rec.Body)
				}
				if method == "GET" && !slices.Contains(openOfACase, row.route) {
					if len(got) > 1 {
						t.Errorf("as %s: %d entries for one request: %v", role, len(got), got)
					}
					continue
				}
				if len(got) != 1 {
					t.Errorf("as %s: %d audit entries, want 1: %v", role, len(got), got)
					continue
				}
				w.wantWho(got[0], who, "ok", row.route+" as "+string(role))
				if got[0]["ip"] != addrA {
					t.Errorf("as %s: ip %q", role, got[0]["ip"])
				}
				if slices.Contains(openOfACase, row.route) {
					ref := r.URL.Query().Get("case")
					if got[0]["target"] != ref {
						t.Errorf("as %s: target %q, want the case %q", role, got[0]["target"], ref)
					}
					if !strings.Contains(got[0]["action"], path) {
						t.Errorf("as %s: action %q does not name the address", role, got[0]["action"])
					}
				}
			}
		})
	}
}

func TestAuditLog_ASignedActionIsNamedWithItsCase_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	form := func(method, path string, body any) *http.Request {
		return w.shotRequest(sendJSON(t, method, path, body), w.as(uTL))
	}
	before := len(w.audit())
	p := w.prepare(uTL, "comment.added", caseA, comment("Checked with the court clerk"))
	prepared := w.audit()[before:]
	_, saved := w.oneEntry(form("POST", "/api/actions/commit",
		map[string]any{"actions": []any{w.sig(uTL, p)}}), "commit")
	if len(prepared) != 1 || saved == nil {
		t.Fatalf("entries of prepare %v, of commit %v; want one of each", prepared, saved)
	}
	for what, e := range map[string]map[string]string{"prepare": prepared[0], "commit": saved} {
		if !strings.Contains(e["action"], "comment.added") || e["target"] != caseA || e["result"] != "ok" || e["user_id"] != uTL {
			t.Errorf("%s: %v; want comment.added on %s by %s, ok", what, e, caseA, uTL)
		}
	}
	if prepared[0]["action"] == saved["action"] {
		t.Errorf("prepare and commit have the same action %q: the log does not tell which was done", saved["action"])
	}
}

// Addresses that the server does not have: nothing deletes, edits or approves a case from outside an action.
var noSuchAddresses = []string{
	"GET /api/cases", "GET /api/cases/311%2F2026", "DELETE /api/cases/timeline?case=311%2F2026",
	"DELETE /api/cases/311%2F2026", "PUT /api/cases/311%2F2026", "PATCH /api/cases/311%2F2026",
	"POST /api/cases", "DELETE /api/drafts/00000000000000000000000000000000",
	"DELETE /api/files", "POST /api/approve", "GET /api/ledger", "POST /api/actions/sign",
}

func TestAuditLog_AnAddressThatDoesNotExistIsLogged_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	for _, who := range []string{"", uSA, uAN} {
		for _, a := range noSuchAddresses {
			method, path, _ := strings.Cut(a, " ")
			var l *login
			if who != "" {
				l = w.as(who)
			}
			r := request(l, method, path, "", nil)
			rec, e := w.oneEntry(r, a+" by "+who)
			if rec.Code < 400 || rec.Code > 499 {
				t.Errorf("%s: %d, want a refusal", a, rec.Code)
			}
			w.wantWho(e, who, "refused", a)
			if e != nil && !strings.Contains(e["action"], r.URL.Path) && !strings.Contains(e["action"], r.URL.EscapedPath()) {
				t.Errorf("%s: action %q does not name the address", a, e["action"])
			}
		}
	}
}

func TestAuditLog_TheAddressIsNotReadFromAHeader_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	r := request(w.as(uSA), "GET", "/api/dashboard", "", nil)
	r.Header.Set("X-Forwarded-For", "10.9.9.9")
	r.Header.Set("X-Real-IP", "10.9.9.9")
	r.Header.Set("Forwarded", "for=10.9.9.9")
	_, e := w.oneEntry(r, "forged address")
	w.wantWho(e, uSA, "refused", "forged address")
}

// What the caller writes into an address or a body does not reach the log: no secret, no case text, and no
// entry that is as long as the caller likes.
func TestAuditLog_HoldsNoSecretNoCaseTextAndNothingLong_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	const typed, remark = "hunter2-Passw0rd", "Remark-that-belongs-to-the-case"
	long := strings.Repeat("A", 20000)
	tl, sa, an := w.as(uTL), w.as(uSA), w.as(uAN)
	p := w.prepare(uTL, "comment.added", caseA, comment(remark))
	w.json(w.commit(uTL, w.sig(uTL, p)), new(map[string]any), "comment")
	w.call(uAN, "POST", "/api/actions/prepare", prepareBody("comment.added", caseB, comment(remark)))
	reveal := w.prepare(uAN, "secret.revealed", caseA, revealData)
	w.reveal(uAN, reveal)
	for _, r := range []*http.Request{
		request(sa, "GET", "/api/nothing?password="+typed, "", nil),
		request(sa, "GET", "/api/cases/timeline?case="+long, "", nil),
		request(tl, "GET", "/api/cases/timeline?case="+long, "", nil),
		request(tl, "GET", "/api/cases/timeline?case="+typed, "", nil),
		request(sa, "GET", "/api/"+long, "", nil),
		request(tl, "POST", "/api/actions/"+long+"/reveal", "application/json", strings.NewReader(`{"password":"`+typed+`"}`)),
		request(sa, "POST", "/api/actions/prepare", "application/json", strings.NewReader(`{"data":"`+remark+`"}`)),
		request(an, "POST", "/api/actions/commit", "application/json", strings.NewReader(`{"`+typed+`":1}`)),
	} {
		rec, got := w.entries(r)
		if len(got) != 1 {
			t.Errorf("%s %.60s (%d): %d entries, want 1", r.Method, r.URL.Path, rec.Code, len(got))
		}
	}
	for _, e := range w.audit() {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) > 2048 {
			t.Errorf("an entry of %d bytes: %.120s", len(raw), raw)
		}
		for name, secret := range map[string]string{"a typed password": typed, "the text of a comment": remark,
			"the lock PIN": devicePIN, "the offence": offenceA, "a session token": sa.token, "a session token of an officer": tl.token,
			"a CSRF token": tl.sess.CSRF} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Errorf("an entry holds %s: %.200s", name, raw)
			}
		}
	}
}

func TestAuditLog_BytesThatAreNoTextDoNotKeepAnAttemptOut_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	for _, path := range []string{"/api/cases/timeline?case=%ff%00%01", "/api/%ff%fe%00", "/api/cases/receive?case=%00"} {
		rec, e := w.oneEntry(request(w.as(uSA), "GET", path, "", nil), path)
		if rec.Code >= 500 {
			t.Errorf("%s: %d", path, rec.Code)
		}
		w.wantWho(e, uSA, "refused", path)
	}
}

// Fail closed: what cannot be recorded is not shown.
func TestAuditLog_ACaseIsNotShownWhenTheOpeningCannotBeRecorded_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	tl := w.as(uTL)
	if _, err := w.super.ExecContext(context.Background(), `REVOKE INSERT ON audit_queue FROM cms_app`); err != nil {
		t.Fatal(err)
	}
	rec := w.serveReq(request(tl, "GET", "/api/cases/timeline"+q(caseA), "", nil))
	if rec.Code < 500 || strings.Contains(rec.Body.String(), offenceA) {
		t.Errorf("status %d, and the record is in the answer: %v; want 500 and no record", rec.Code,
			strings.Contains(rec.Body.String(), offenceA))
	}
}

// ---------- FR-ADM-02: the activity log is not given to an admin (nor, on the main server, to anybody) ----------

func TestAdminLog_NoAddressGivesTheActivityLogAndEveryTryIsLogged_FR_ADM_02(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	w.serveReq(request(nil, "GET", "/api/users", "", nil)) // something is in the log
	for _, who := range []string{uSA, uLM, uAU, uTL} {
		for _, path := range []string{"/api/audit-log", "/api/audit-log?user=" + who, "/api/audit", "/api/logs",
			"/api/events", "/api/activity?user=" + uSA, "/api/users/" + uSA + "/activity", "/api/audit_queue"} {
			r := request(w.as(who), "GET", path, "", nil)
			rec, e := w.oneEntry(r, who+" "+path)
			if rec.Code < 400 || rec.Code > 499 {
				t.Errorf("%s %s: %d, want a refusal", who, path, rec.Code)
			}
			w.wantWho(e, who, "refused", path)
			if e != nil && !strings.Contains(e["action"], r.URL.Path) {
				t.Errorf("%s %s: action %q does not say that the log was asked for", who, path, e["action"])
			}
		}
	}
}
