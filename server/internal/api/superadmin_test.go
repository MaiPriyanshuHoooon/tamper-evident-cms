package api_test

// FR-ADM-01, MVP scenario step 4: the Super Admin has no right to read, create, edit, approve, sign or delete a
// case record, and every attempt is in the audit log. The assumptions on an entry are in auditlog_test.go.

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// caseState is everything of the case records, to show that an attempt changed nothing.
func (w *world) caseState() (s string) {
	w.t.Helper()
	for _, table := range []string{"ledger_blocks", "cases", "items", "case_files", "drafts", "files", "file_uploads",
		"item_secrets", "pending_actions"} {
		var one string
		if err := w.super.QueryRow(`SELECT coalesce(md5(string_agg(t::text, ',' ORDER BY t::text)), '') FROM ` + table + ` t`).Scan(&one); err != nil {
			w.t.Fatal(err)
		}
		s += table + "=" + one + " "
	}
	return s
}

func (w *world) noCaseText(body, what string) {
	w.t.Helper()
	for _, text := range []string{caseA, caseB, offenceA, offenceB, "SN-M-1", "S-1001", "490154203237518", devicePIN} {
		if strings.Contains(body, text) {
			w.t.Errorf("%s: the answer holds %q", what, text)
		}
	}
}

// Every address of the program that is not for the Super Admin. A route added later is covered without a change
// here.
func TestSuperAdmin_EveryRouteOfTheOfficersIsRefusedAndLogged_FR_ADM_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	w.wholeServer()
	cfg := w.config()
	n := 0
	for _, rt := range slices.Concat(api.Routes(cfg), api.SetupRoutes(cfg)) {
		if rt.Public || has(rt.Roles, auth.SuperAdmin) {
			continue
		}
		n++
		name := rt.Method + " " + rt.Path
		path := strings.NewReplacer("{id}", strings.Repeat("0", 32), "{mark}", "M-1").Replace(rt.Path) + q(caseA)
		before := w.caseState()
		r := request(w.as(uSA), rt.Method, path, "application/json", strings.NewReader(`{}`))
		rec, e := w.oneEntry(r, name)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", name, rec.Code)
		}
		w.noCaseText(rec.Body.String(), name)
		w.wantWho(e, uSA, "refused", name)
		if e != nil && !namesRoute(e, name, r) {
			t.Errorf("%s: action %q does not name the address", name, e["action"])
		}
		if w.caseState() != before {
			t.Errorf("%s: a case record changed", name)
		}
	}
	if n < 10 {
		t.Fatalf("only %d routes were tried", n)
	}
}

func TestSuperAdmin_OpeningACaseIsRefusedAndTheEntryNamesTheCase_FR_ADM_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	for _, path := range []string{"/api/cases/timeline", "/api/cases/receive", "/api/cases/return"} {
		for _, ref := range []string{caseA, noCase} {
			rec, e := w.oneEntry(request(w.as(uSA), "GET", path+q(ref), "", nil), path+" "+ref)
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d, want 403", path, ref, rec.Code)
			}
			w.wantWho(e, uSA, "refused", path)
			if e != nil && e["target"] != ref {
				t.Errorf("%s: target %q, want %q", path, e["target"], ref)
			}
		}
	}
}

// The addresses that are open to the Super Admin give no way to a case either.
func TestSuperAdmin_ItsOwnRoutesDoNotReachACase_FR_ADM_01(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	w.wholeServer()
	for _, path := range []string{"/api/me", "/api/users", "/api/users" + q(caseA)} {
		rec := w.call(uSA, "GET", path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		w.noCaseText(rec.Body.String(), path)
	}
	for _, action := range []string{"case.registered", "review.approved", "report.released", "comment.added"} {
		before := w.caseState()
		r := w.shotRequest(sendJSON(t, "POST", "/api/users/changes/prepare", map[string]any{"action": action}), w.as(uSA))
		rec, e := w.oneEntry(r, action)
		if rec.Code < 400 || rec.Code > 499 {
			t.Errorf("%s through the user changes: %d %q, want a refusal", action, rec.Code, rec.Body)
		}
		w.noCaseText(rec.Body.String(), action)
		w.wantWho(e, uSA, "refused", action)
		if w.caseState() != before {
			t.Errorf("%s: a case record changed", action)
		}
	}
	// An action that an officer prepared cannot be signed or saved by the Super Admin.
	p := w.prepare(uTL, "comment.added", caseA, comment("x"))
	before := w.caseState()
	for name, path := range map[string]string{"commit as a user change": "/api/users/changes/commit",
		"commit": "/api/actions/commit", "reveal": "/api/actions/" + p.ID + "/reveal"} {
		var body any = map[string]any{"id": p.ID, "chain": w.chain(uSA), "signature": w.signature(uSA, p.Content)}
		if path == "/api/actions/commit" {
			body = map[string]any{"actions": []any{w.sig(uSA, p)}}
		}
		rec, e := w.oneEntry(w.shotRequest(sendJSON(t, "POST", path, body), w.as(uSA)), name)
		if rec.Code < 400 || rec.Code > 499 {
			t.Errorf("%s: %d %q, want a refusal", name, rec.Code, rec.Body)
		}
		w.wantWho(e, uSA, "refused", name)
	}
	if w.caseState() != before {
		t.Error("a case record changed")
	}
}
