package auditor_test

// The audit log on the Auditor's pages (FR-AUD-09, FR-LOG-01, FR-AUTH-04, FR-ADM-02).
//
//	GET /api/audit  ?before=no&role=&result=ok|refused&from=YYYY-MM-DD&to=YYYY-MM-DD (days in IST)
//	    entries[{source:"main"|"auditor",no,time,user_id,role,ip,action,target,result}], newest first, 100 a page;
//	    "no" grows with each entry the Auditor stored and is what "before" takes.
//
// The entries of this server's own requests are in the same log with source "auditor". Their numbers are not the
// main server's (the page's "no" is the Auditor's own count over both): they never disturb the gap check of the main server's log.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

type pageEntry struct {
	Source string `json:"source"`
	No     int64  `json:"no"`
	Time   string `json:"time"`
	UserID string `json:"user_id"`
	Role   string `json:"role"`
	IP     string `json:"ip"`
	Action string `json:"action"`
	Target string `json:"target"`
	Result string `json:"result"`
}

func (p *portal) entries(v *visitor, query string) []pageEntry {
	p.t.Helper()
	var got struct {
		Entries []pageEntry `json:"entries"`
	}
	p.get(v, "/api/audit"+query, &got)
	return got.Entries
}

func (p *portal) own(v *visitor) (out []pageEntry) {
	p.t.Helper()
	for _, e := range p.entries(v, "") {
		// Reading the log may itself be on record or not.
		if e.Source == "auditor" && !(e.Result == "ok" && strings.Contains(e.Action, "/api/audit")) {
			out = append(out, e)
		}
	}
	return out
}

func TestAuditPage_TheMainServersEntriesAndTheFilters_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	l := linkTo(t, s.aud)
	var sent []map[string]any
	for i := 1; i <= 120; i++ {
		result := "ok"
		if i%10 == 0 {
			result = "refused:role"
		}
		sent = append(sent, wire(i, "u-an", result))
	}
	l.stored(t, sent...)
	v := p.signIn(audittest.AU)

	first := p.entries(v, "")
	if len(first) != 100 || first[0].Source != "auditor" {
		t.Fatalf("%d entries, newest %+v", len(first), first[0])
	}
	if !slices.IsSortedFunc(first, func(a, b pageEntry) int { return int(b.No - a.No) }) {
		t.Error("not newest first")
	}
	second := p.entries(v, "?before="+strconv.FormatInt(first[99].No, 10))
	if len(second) == 0 || second[0].No >= first[99].No {
		t.Fatalf("second page %+v", second)
	}

	analysts := p.entries(v, "?role=analyst")
	refused := p.entries(v, "?role=analyst&result=refused")
	if len(analysts) != 100 || len(refused) != 12 {
		t.Errorf("role filter %d, with result %d, want 100 and 12", len(analysts), len(refused))
	}
	for _, e := range refused {
		if e.Result != "refused:role" || e.Role != "analyst" || e.Source != "main" || e.IP != "10.0.0.5" ||
			e.UserID != "u-an" || e.Action != "comment.added" || e.Target == "" {
			t.Errorf("entry %+v", e)
		}
	}
	// The main server's entries are dated 15 Dec 2026 08:59 UTC, which is that day in IST.
	if got := p.entries(v, "?role=analyst&from=2026-12-15&to=2026-12-15"); len(got) != 100 {
		t.Errorf("the day of the entries: %d", len(got))
	}
	for _, q := range []string{"?role=analyst&to=2026-12-14", "?role=analyst&from=2026-12-16"} {
		if got := p.entries(v, q); len(got) != 0 {
			t.Errorf("%s: %d entries, want none", q, len(got))
		}
	}
	for _, q := range []string{"?before=x", "?from=15-12-2026", "?result=maybe", "?role=emperor"} {
		p.want(p.request(v, "GET", "/api/audit"+q, nil), http.StatusBadRequest, q, nil)
	}
}

// FR-LOG-01: one entry for each request that acts or is refused. The Auditor's own sign-ins are on record.
func TestAuditPage_OneEntryForEachRequestOfThesePages_FR_LOG_01_FR_AUTH_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	l := linkTo(t, s.aud)
	l.stored(t, wire(1, "u-an", "ok"), wire(2, "u-an", "ok"))
	v := p.signIn(audittest.AU)
	// The actions are named as on the main server: account.setup, signin, signout.
	wantOwn := func(action string) {
		t.Helper()
		if !slices.ContainsFunc(p.own(v), func(e pageEntry) bool {
			return e.Action == action && e.Result == "ok" && e.UserID == audittest.AU.ID && e.Role == "auditor" && e.IP == portalIP
		}) {
			t.Errorf("no entry %s in %+v", action, p.own(v))
		}
	}
	wantOwn("account.setup")
	wantOwn("signin")
	other := p.signIn(audittest.AU)
	p.want(p.request(other, "POST", "/api/sign-out", nil), http.StatusNoContent, "sign-out", nil)
	wantOwn("signout")
	for name, do := range map[string]func(){
		"a refused sign-in":           func() { p.attempt(audittest.LM, portalPass, "000000") },
		"a request without a session": func() { p.request(nil, "GET", "/api/incidents", nil) },
		"another origin": func() {
			p.request(v, "POST", "/api/checks/run", map[string]any{},
				func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") })
		},
		"a check asked for": func() { p.request(v, "POST", "/api/checks/run", map[string]any{}) },
		"a record refused":  func() { p.request(v, "PUT", "/api/incidents/999/record", map[string]any{}) },
	} {
		before := len(p.own(v))
		do()
		// The challenge of a sign-in is a request of its own.
		added := p.own(v)[:len(p.own(v))-before]
		added = slices.DeleteFunc(added, func(e pageEntry) bool { return strings.Contains(e.Action, "challenge") })
		if len(added) != 1 {
			t.Errorf("%s: %d entries %+v, want one", name, len(added), added)
			continue
		}
		if strings.HasPrefix(name, "a check") != (added[0].Result == "ok") {
			t.Errorf("%s: result %q", name, added[0].Result)
		}
	}

	// The main server's numbering goes on as before: no gap is reported.
	l.stored(t, wire(3, "u-an", "ok"))
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ofKind(alerts, auditor.AlertAuditLog); len(got) != 0 {
		t.Errorf("alerts %+v", got)
	}
}

// CLAUDE.md §6: the log is add-only, also the Auditor's own entries.
func TestAuditPage_NoAddressChangesAnEntry_FR_LOG_01(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	v := p.signIn(audittest.AU)
	first := p.own(v)
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		for _, path := range []string{"/api/audit", "/api/audit/1"} {
			if rec := p.request(v, method, path, map[string]any{}); rec.Code < 400 {
				t.Errorf("%s %s: %d", method, path, rec.Code)
			}
		}
	}
	after := p.own(v)
	if len(after) < len(first) || !slices.Equal(after[len(after)-len(first):], first) {
		t.Error("an earlier entry is not as it was")
	}
}
