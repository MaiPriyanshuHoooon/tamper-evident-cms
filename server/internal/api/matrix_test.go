package api_test

// Every route times every role times (own case, another's case, no session, no
// CSRF token, wrong origin), from one table (FR-AUTH-03, FR-AUTH-04). A route
// that is not in the table fails the test, so a new route cannot be added
// without saying who may call it.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type shot struct {
	method, path, contentType string
	body                      []byte
}

func get(path string) shot { return shot{method: "GET", path: path} }

func sendJSON(t *testing.T, method, path string, v any) shot {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return shot{method, path, "application/json", b}
}

func uploadShot(t *testing.T) shot {
	typ, b := multipartBody(t, "letter.pdf", "application/pdf", []byte("abc"), nil)
	return shot{"POST", "/api/files", typ, b}
}

func (w *world) matrixCases() {
	w.t.Helper()
	w.register(caseA, uIO, caseOpts{lock: true})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	w.receive(caseA, "M-1", uAN)
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	w.accept(caseB, "urgent")
	w.assign(caseB, uAN2, uAN2)
	w.register(caseC, uIO, caseOpts{})
	w.accept(caseC, "urgent")
	w.assign(caseC, uAN, uAN)
	w.toFinalReview(caseD, uIO)
	w.release(caseD)
	w.reseal(caseD, "M-1", "R-2001", uAN)
	w.reseal(caseD, "M-2", "R-2002", uAN)
}

type routeRow struct {
	route string // "METHOD path", as in api.Routes
	roles []auth.Role
	// own is a request that who, having one of the roles, may make.
	own func(w *world, who string) shot
	// other is the same request for something of somebody else: a case in which who
	// has no part, or an action or draft of another user. nil if there is none.
	other func(w *world, who string) shot
	// everyCase: these roles have a part in every case, so "other" is allowed to them.
	everyCase []auth.Role
}

func routeTable() []routeRow {
	officers := []auth.Role{auth.IO, auth.LabManager, auth.TeamLead, auth.Analyst}
	managers := []auth.Role{auth.LabManager, auth.TeamLead}
	commentOn := func(ref string) func(*world, string) shot {
		return func(w *world, _ string) shot {
			return sendJSON(w.t, "POST", "/api/actions/prepare", prepareBody("comment.added", ref, comment("x")))
		}
	}
	commitOf := func(w *world, p prepared) shot {
		return sendJSON(w.t, "POST", "/api/actions/commit", map[string]any{"actions": []any{map[string]any{"id": p.ID}}})
	}
	at := func(path string) func(*world, string) shot {
		return func(*world, string) shot { return get(path) }
	}
	draftPut := func(owner, id func(w *world, who string) string, lock bool) func(*world, string) shot {
		return func(w *world, who string) shot {
			path := "/api/drafts/" + id(w, owner(w, who))
			if lock {
				return sendJSON(w.t, "PUT", path+"/items/M-1/lock", map[string]any{"kind": "pin", "value": devicePIN})
			}
			return sendJSON(w.t, "PUT", path, draftOf(w, "77/2026"))
		}
	}
	self := func(_ *world, who string) string { return who }
	io2 := func(*world, string) string { return uIO2 }
	made := func(w *world, owner string) string {
		if owner != uIO && owner != uIO2 {
			return "00000000000000000000000000000000" // only an IO may have a draft
		}
		return w.newDraft(owner, draftOf(w, "77/2026"))
	}
	rows := append([]routeRow{
		{route: "POST /api/sign-in/challenge"}, // public
		{route: "POST /api/sign-in"},           // public
		{route: "POST /api/sign-out", roles: auth.Roles(), own: func(*world, string) shot { return shot{method: "POST", path: "/api/sign-out"} }},
		{route: "GET /api/me", roles: auth.Roles(), own: at("/api/me")},
		{route: "POST /api/actions/prepare", roles: officers, own: commentOn(caseA), other: commentOn(caseB), everyCase: managers},
		{route: "POST /api/actions/commit", roles: officers,
			own: func(w *world, who string) shot {
				return commitOf(w, w.prepare(who, "comment.added", caseA, comment("x")))
			},
			other: func(w *world, who string) shot {
				author := uLM
				if who == uLM {
					author = uTL
				}
				return commitOf(w, w.prepare(author, "comment.added", caseA, comment("x")))
			}},
		{route: "POST /api/actions/{id}/reveal", roles: []auth.Role{auth.Analyst},
			own: func(w *world, who string) shot {
				p := w.prepare(who, "secret.revealed", caseA, revealData)
				return sendJSON(w.t, "POST", "/api/actions/"+p.ID+"/reveal",
					map[string]any{"chain": w.chain(who), "signature": w.signature(who, p.Content)})
			},
			other: func(w *world, who string) shot {
				// u-an2 has a part in case B but the action is u-an's.
				p := w.prepare(uAN, "secret.revealed", caseA, revealData)
				return sendJSON(w.t, "POST", "/api/actions/"+p.ID+"/reveal",
					map[string]any{"chain": w.chain(uAN2), "signature": w.signature(uAN2, p.Content)})
			}},
		{route: "GET /api/dashboard", roles: officers, own: at("/api/dashboard")},
		// F5.15: what it holds for whom is in search_test.go.
		{route: "GET /api/cases/search", roles: officers, own: at("/api/cases/search?q=123")},
		{route: "GET /api/reminders", roles: auth.Roles(), own: at("/api/reminders")},
		{route: "GET /api/users", roles: []auth.Role{auth.SuperAdmin}, own: at("/api/users")},
		{route: "GET /api/figures", roles: []auth.Role{auth.LabManager}, own: at("/api/figures?month=2026-12")},
		{route: "GET /api/cases/timeline", roles: officers, own: at("/api/cases/timeline" + q(caseA)),
			other: at("/api/cases/timeline" + q(caseB)), everyCase: managers},
		{route: "GET /api/cases/receive", roles: []auth.Role{auth.Analyst}, own: at("/api/cases/receive" + q(caseC)),
			other: at("/api/cases/receive" + q(caseB))},
		{route: "GET /api/cases/return", roles: []auth.Role{auth.IO}, own: at("/api/cases/return" + q(caseD)),
			other: at("/api/cases/return" + q(caseB))},
		{route: "GET /api/cases/record", roles: officers, own: at("/api/cases/record" + q(caseA)),
			other: at("/api/cases/record" + q(caseB)), everyCase: managers},
		// F5.3: the report files of the review step. The case is brought to the step of the caller's role.
		{route: "GET /api/cases/file", roles: managers, own: func(w *world, who string) shot {
			if who == uTL {
				w.toTechReview(caseTR, uIO)
				return get(filePath(caseTR, "M-1", "report"))
			}
			w.toFinalReview(caseFR, uIO)
			return get(filePath(caseFR, "M-1", "report"))
		}},
		// F6.15: the released report needs an Auditor, which the other rows do without.
		{route: "GET /api/cases/report", roles: []auth.Role{auth.IO}, own: func(w *world, _ string) shot {
			w.oneAuditor().deliver()
			return get(reportPath(caseD, "M-1"))
		}, other: at(reportPath(caseB, "M-1"))},
		{route: "GET /api/drafts", roles: []auth.Role{auth.IO}, own: at("/api/drafts")},
		{route: "GET /api/drafts/{id}", roles: []auth.Role{auth.IO},
			own:   func(w *world, who string) shot { return get("/api/drafts/" + made(w, who)) },
			other: func(w *world, _ string) shot { return get("/api/drafts/" + made(w, uIO2)) }},
		{route: "POST /api/files", roles: []auth.Role{auth.IO, auth.LabManager, auth.Analyst},
			own: func(w *world, _ string) shot { return uploadShot(w.t) }},
		{route: "POST /api/uploads", roles: []auth.Role{auth.IO, auth.LabManager, auth.Analyst},
			own: func(w *world, _ string) shot {
				return sendJSON(w.t, "POST", "/api/uploads", map[string]any{"name": "a.dd", "size": 3, "sha256": shaABC, "type": "application/pdf"})
			}},
		{route: "POST /api/uploads/{id}/part", roles: []auth.Role{auth.IO, auth.LabManager, auth.Analyst},
			own: func(w *world, who string) shot {
				return shot{"POST", "/api/uploads/" + w.partWaits(who, 0) + "/part?offset=0", "application/octet-stream", []byte("xyz")}
			},
			other: func(w *world, _ string) shot {
				return shot{"POST", "/api/uploads/" + w.partWaits(uIO2, 0) + "/part?offset=0", "application/octet-stream", []byte("xyz")}
			}},
		{route: "POST /api/uploads/{id}/finish", roles: []auth.Role{auth.IO, auth.LabManager, auth.Analyst},
			own: func(w *world, who string) shot {
				return shot{method: "POST", path: "/api/uploads/" + w.partWaits(who, 3) + "/finish"}
			},
			other: func(w *world, _ string) shot {
				return shot{method: "POST", path: "/api/uploads/" + w.partWaits(uIO2, 3) + "/finish"}
			}},
		{route: "POST /api/uploads/{id}/stop", roles: []auth.Role{auth.IO, auth.LabManager, auth.Analyst},
			own: func(w *world, who string) shot {
				return shot{method: "POST", path: "/api/uploads/" + w.partWaits(who, 3) + "/stop"}
			},
			other: func(w *world, _ string) shot {
				return shot{method: "POST", path: "/api/uploads/" + w.partWaits(uIO2, 3) + "/stop"}
			}},
		{route: "POST /api/drafts", roles: []auth.Role{auth.IO},
			own: func(w *world, _ string) shot { return sendJSON(w.t, "POST", "/api/drafts", draftOf(w, "78/2026")) }},
		{route: "POST /api/drafts/check", roles: []auth.Role{auth.IO},
			own: func(w *world, _ string) shot {
				form := draftOf(w, "78/2026")
				delete(form, "items") // the first step: the case only
				return sendJSON(w.t, "POST", "/api/drafts/check", form)
			}},
		{route: "PUT /api/drafts/{id}", roles: []auth.Role{auth.IO},
			own: draftPut(self, made, false), other: draftPut(io2, made, false)},
		{route: "PUT /api/drafts/{id}/items/{mark}/lock", roles: []auth.Role{auth.IO},
			own: draftPut(self, made, true), other: draftPut(io2, made, true)},
		{route: "POST /api/drafts/{id}/delete", roles: []auth.Role{auth.IO},
			own: func(w *world, who string) shot {
				return shot{method: "POST", path: "/api/drafts/" + made(w, who) + "/delete"}
			},
			other: func(w *world, _ string) shot {
				return shot{method: "POST", path: "/api/drafts/" + made(w, uIO2) + "/delete"}
			}},
	}, append(cosignRouteRows(), append(revocationRouteRows(), courtRouteRows()...)...)...)
	// Last: the release row puts case A on hold.
	rows = append(rows, adminRouteRows()...)
	return append(append(rows, actingRouteRows()...), holdRouteRows()...)
}

// holdRouteRows are the addresses that ask the Auditor server (F6.14). The row of an allowed role is served with the
// one real Auditor of the world, for that subtest only; every other row and role keeps the world without one.
func holdRouteRows() []routeRow {
	manager := []auth.Role{auth.LabManager}
	return []routeRow{
		{route: "GET /api/alerts", roles: manager, own: func(w *world, _ string) shot {
			w.oneAuditor()
			return get("/api/alerts")
		}},
		{route: "GET /api/maintenance", roles: auth.Roles(), own: func(w *world, _ string) shot {
			w.oneAuditor()
			return get("/api/maintenance")
		}},
		{route: "POST /api/incidents/{alert}/release", roles: manager, own: func(w *world, who string) shot {
			a := w.oneAuditor()
			a.deliver()
			a.holdCase(caseA)
			alert, content := a.auditorSigns()
			return sendJSON(w.t, "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/release",
				map[string]any{"content": content, "chain": w.chain(who), "signature": w.signature(who, content)})
		}},
	}
}

func TestRoutes_TheTableHasEveryRouteAndNoOther_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	want := map[string]routeRow{}
	for _, r := range routeTable() {
		want[r.route] = r
	}
	for _, rt := range api.Routes(w.config()) {
		k := rt.Method + " " + rt.Path
		r, ok := want[k]
		if !ok {
			t.Errorf("route %s is not in the table of this test", k)
			continue
		}
		delete(want, k)
		if rt.Public != (r.roles == nil) {
			t.Errorf("%s: public = %v", k, rt.Public)
		}
		for _, role := range auth.Roles() {
			if !rt.Public && has(rt.Roles, role) != has(r.roles, role) {
				t.Errorf("%s: open to %s = %v, the table says %v", k, role, has(rt.Roles, role), has(r.roles, role))
			}
		}
	}
	for k := range want {
		t.Errorf("route %s is missing", k)
	}
}

var officerOf = map[auth.Role]string{auth.IO: uIO, auth.LabManager: uLM, auth.TeamLead: uTL,
	auth.Analyst: uAN, auth.Auditor: uAU, auth.SuperAdmin: uSA}

func TestRoutes_EveryRouteRoleAndCase_FR_AUTH_03_FR_AUTH_04(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	for _, row := range routeTable() {
		t.Run(row.route, func(t *testing.T) {
			w.t = t
			method, path, _ := bytes.Cut([]byte(row.route), []byte(" "))
			plain := shot{method: string(method), path: string(path)}
			if row.roles == nil { // public: only the origin is checked here
				r := request(nil, plain.method, plain.path, "application/json", bytes.NewReader([]byte("{}")))
				r.Header.Set("Origin", "https://evil.example")
				if rec := w.serveReq(r); rec.Code != http.StatusForbidden {
					t.Errorf("wrong origin: %d, want 403", rec.Code)
				}
				return
			}
			for _, role := range auth.Roles() {
				t.Run(string(role), func(t *testing.T) {
					w.t = t
					who, allowed := officerOf[role], has(row.roles, role)
					delete(w.logins, who)
					send := func(s shot, l *login, edit func(*http.Request)) (int, string) {
						var r *http.Request
						if s.body == nil {
							r = request(l, s.method, s.path, s.contentType, nil)
						} else {
							r = request(l, s.method, s.path, s.contentType, bytes.NewReader(s.body))
						}
						if s.method == "GET" {
							r.Header.Del("Origin") // a browser sends none on a GET of its own pages
						}
						if edit != nil {
							edit(r)
						}
						rec := w.serveReq(r)
						return rec.Code, rec.Body.String()
					}
					// A request of the right shape for this route; only allowed roles can have it built.
					s := plain
					if allowed {
						s = row.own(w, who)
					}
					if code, _ := send(s, nil, nil); code != http.StatusUnauthorized {
						t.Errorf("no session: %d, want 401", code)
					}
					evil := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
					if code, _ := send(s, w.as(who), evil); code != http.StatusForbidden {
						t.Errorf("wrong origin: %d, want 403", code)
					}
					if isWrite(s.method) {
						noToken := func(r *http.Request) { r.Header.Del("X-CSRF-Token") }
						if code, _ := send(s, w.as(who), noToken); code != http.StatusForbidden {
							t.Errorf("no CSRF token: %d, want 403", code)
						}
					}
					if !allowed {
						if code, _ := send(s, w.as(who), nil); code != http.StatusForbidden {
							t.Errorf("role not allowed: %d, want 403", code)
						}
						return
					}
					if row.other != nil {
						o := row.other(w, who)
						caller := who
						if row.route == "POST /api/actions/{id}/reveal" {
							caller = uAN2
						}
						code, body := send(o, w.as(caller), nil)
						switch {
						case has(row.everyCase, role):
							if code != http.StatusOK {
								t.Errorf("another officer's case: %d %q, want 200 for this role", code, body)
							}
						case code != http.StatusNotFound:
							t.Errorf("of somebody else: %d %q, want 404", code, body)
						}
					}
					code, body := send(s, w.as(who), nil)
					want := http.StatusOK
					if row.route == "POST /api/sign-out" || (s.method == "PUT") {
						want = http.StatusNoContent
					}
					if code != want {
						t.Errorf("own: %d %q, want %d", code, body, want)
					}
				})
			}
		})
	}
}
