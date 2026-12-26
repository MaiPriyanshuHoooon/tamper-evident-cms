package api_test

// F10.1, an acting officer for fixed dates (FR-AUTH-06, FR-AUTH-03, FR-ADM-04, FR-WF-11).
//
// THE INTERFACE THESE TESTS ASSUME
//
//	POST /api/users/changes/prepare and commit (Super Admin, Lab Manager, Auditor), as for a user change
//	    {action: "acting.proposed", acting: {user_id, for, from, to}}  from and to are dates in IST, "YYYY-MM-DD";
//	        to is the last day. The server writes "role" and the two times in UTC into the block: from 00:00 IST of
//	        the first day until 00:00 IST of the day after the last.
//	    {action: "acting.proposed", ends: <proposal id>}  ends it early.
//	    {action: "user.confirmed", proposal}  the server puts user_id, for, role, from and until into the content.
//	GET /api/waiting   user_changes: such a row has "acting": {for, for_name, role, from, until}, with the times
//	                   of the block.
//	GET /api/acting    (Super Admin, Lab Manager, Auditor) {appointments: [{proposal, user_id, name, for,
//	                   for_name, role, from, until}]}: those confirmed and not over.
//	GET /api/me        "acting": {for, name, role, until} while an appointment of the officer is in force; "name"
//	                   is that of the person acted for, "role" the role acted in. Left out otherwise.
//	GET /api/dashboard?as=<role>  the dashboard of the role acted in; 403 when none is in force.
//	POST /api/actions/prepare  adds "for" to the content when only the role acted in may take the action.
//	GET /api/cases/timeline    a step taken by an acting officer has "acting_for": the name of that person.
//
// An acting officer gets the case duties of the role: its actions, and reading the cases they need. Not the
// oversight and administration of a Lab Manager: confirming user changes, lists of cancelled certificates,
// alerts and releases of a hold, court packages.

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const uTL2 = "u-tl2"

// secondLead adds another Team Lead.
func (w *world) secondLead() {
	w.t.Helper()
	w.newOfficer(uTL2, "Lead Two", auth.TeamLead)
	p := w.userBlock("user.proposed", uSA, w.userRecord(uTL2))
	w.userBlock("user.confirmed", uLM, map[string]any{"proposal": p})
}

func appointment(who, forID, from, to string) map[string]any {
	return map[string]any{"action": "acting.proposed",
		"acting": map[string]any{"user_id": who, "for": forID, "from": from, "to": to}}
}

func endOf(proposal string) map[string]any {
	return map[string]any{"action": "acting.proposed", "ends": proposal}
}

// appoint makes who act for forID on the days from tomorrow (IST) to two days later, through the endpoints.
func (w *world) appoint(who, forID string) string {
	w.t.Helper()
	confirmer := uLM
	if forID == uLM {
		confirmer = uAU
	}
	p := w.prepareUser(uSA, appointment(who, forID, w.istDate(1), w.istDate(3)))
	w.userSaved(uSA, p)
	w.userSaved(confirmer, w.prepareUser(confirmer, confirm(p.ID)))
	return p.ID
}

// The first and the last second of an appointment of appoint.
func (w *world) actingTimes(start time.Time) (from, until time.Time) {
	ist := time.FixedZone("IST", 5*3600+1800)
	d := start.In(ist)
	from = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, ist)
	return from, from.AddDate(0, 0, 3)
}

// at moves the server's clock; every session is new after it.
func (w *world) at(t time.Time) {
	w.now = t.UTC()
	w.logins = map[string]*login{}
}

func (w *world) assignCall(who string, m1, m2 string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/actions/prepare", prepareBody("items.assigned", caseA, assignment(m1, m2)))
}

type meActing struct {
	Acting *struct{ For, Name, Role, Until string } `json:"acting"`
}

func (w *world) me(who string) (out meActing) {
	w.t.Helper()
	w.get(who, "/api/me", "me", &out)
	return out
}

func TestActing_ProposedWithDatesInISTAndShownInUTCToTheSecondPerson_FR_AUTH_06_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	p := w.prepareUser(uSA, appointment(uAN, uTL, w.istDate(1), w.istDate(3)))
	// 00:00 IST is 18:30 UTC of the day before.
	from, until := w.istDate(0)+"T18:30:00Z", w.istDate(3)+"T18:30:00Z"
	want := map[string]any{"user_id": uAN, "for": uTL, "role": "team_lead", "from": from, "until": until}
	d := dataOf(t, p.Content)
	for k, v := range want {
		if d[k] != v {
			t.Errorf("proposal %s = %v, want %v", k, d[k], v)
		}
	}
	w.userSaved(uSA, p)
	var waiting struct {
		UserChanges []struct {
			Proposal string
			UserID   string `json:"user_id"`
			Name     string
			Acting   *struct {
				For, Role, From, Until string
				ForName                string `json:"for_name"`
			}
		} `json:"user_changes"`
	}
	w.get(uLM, "/api/waiting", "waiting", &waiting)
	if len(waiting.UserChanges) != 1 {
		t.Fatalf("waiting: %+v", waiting)
	}
	row := waiting.UserChanges[0]
	if row.Proposal != p.ID || row.UserID != uAN || row.Name != "Analyst Rao" || row.Acting == nil ||
		row.Acting.For != uTL || row.Acting.ForName != "Lead Thomas" || row.Acting.Role != "team_lead" ||
		row.Acting.From != from || row.Acting.Until != until {
		t.Errorf("waiting row: %+v %+v", row, row.Acting)
	}
	c := w.prepareUser(uLM, confirm(p.ID))
	d = dataOf(t, c.Content)
	want["proposal"] = p.ID
	for k, v := range want {
		if d[k] != v {
			t.Errorf("confirmation shows %s = %v, want %v", k, d[k], v)
		}
	}
	w.userSaved(uLM, c)

	var list struct {
		Appointments []struct {
			Proposal, Name, For, Role, From, Until string
			UserID                                 string `json:"user_id"`
			ForName                                string `json:"for_name"`
		}
	}
	w.get(uSA, "/api/acting", "list", &list)
	if len(list.Appointments) != 1 {
		t.Fatalf("list: %+v", list)
	}
	a := list.Appointments[0]
	if a.Proposal != p.ID || a.UserID != uAN || a.Name != "Analyst Rao" || a.For != uTL || a.ForName != "Lead Thomas" ||
		a.Role != "team_lead" || a.From != from || a.Until != until {
		t.Errorf("appointment: %+v", a)
	}
	// Once over, it is no longer listed.
	_, end := w.actingTimes(w.now)
	w.at(end)
	w.get(uSA, "/api/acting", "list after the end", &list)
	if len(list.Appointments) != 0 {
		t.Errorf("after the end: %+v", list.Appointments)
	}
}

func TestActing_ABrokenAppointmentIsRefusedAtPrepare_FR_AUTH_06_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	good := appointment(uAN, uTL, w.istDate(1), w.istDate(1)) // one day is a period
	for name, body := range map[string]any{
		"starts yesterday":      appointment(uAN, uTL, w.istDate(-1), w.istDate(3)),
		"last day before first": appointment(uAN, uTL, w.istDate(3), w.istDate(2)),
		"for an admin":          appointment(uTL, uSA, w.istDate(1), w.istDate(3)),
		"by the Auditor's post": appointment(uAU, uTL, w.istDate(1), w.istDate(3)),
		"for oneself":           appointment(uTL, uTL, w.istDate(1), w.istDate(3)),
		"end of nothing":        endOf("00000000000000000000000000000000"),
	} {
		w.wantError(w.tryPrepareUser(uSA, body), http.StatusUnprocessableEntity, "user_rules", name)
	}
	w.wantError(w.tryPrepareUser(uLM, good), http.StatusUnprocessableEntity, "user_rules", "proposed by the Lab Manager")
	p := w.prepareUser(uSA, good)
	w.userSaved(uSA, p)
	w.wantError(w.tryPrepareUser(uAU, confirm(p.ID)), http.StatusUnprocessableEntity, "user_rules", "Auditor confirms for a Team Lead")
}

func TestActing_BeforeDuringAndAfterTheDates_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.appoint(uAN2, uTL)
	from, until := w.actingTimes(w.now)

	none := func(when string) {
		t.Helper()
		if a := w.me(uAN2).Acting; a != nil {
			t.Errorf("%s: me says acting %+v", when, a)
		}
		w.wantError(w.assignCall(uAN2, uAN, uAN), http.StatusForbidden, "not_allowed", when+": assign")
		if rec := w.call(uAN2, "GET", "/api/dashboard?as=team_lead", nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s: the Team Lead's dashboard: %d", when, rec.Code)
		}
	}
	none("before")
	w.at(from.Add(-time.Second))
	none("one second before")

	w.at(from)
	a := w.me(uAN2).Acting
	if a == nil || a.For != uTL || a.Name != "Lead Thomas" || a.Role != "team_lead" || a.Until != until.UTC().Format(time.RFC3339) {
		t.Fatalf("during: me says %+v", a)
	}
	if rec := w.call(uAN2, "GET", "/api/dashboard?as=team_lead", nil); rec.Code != http.StatusOK {
		t.Errorf("during: the Team Lead's dashboard: %d %s", rec.Code, rec.Body)
	}
	if rec := w.call(uAN2, "GET", "/api/dashboard?as=lab_manager", nil); rec.Code != http.StatusForbidden {
		t.Errorf("during: another role's dashboard: %d", rec.Code)
	}

	// Signed before the end, saved at it: the same session, refused.
	w.at(until.Add(-5 * time.Minute))
	late := w.prepare(uAN2, "items.assigned", caseA, assignment(uAN, uAN))
	w.now = until.UTC()
	n := w.blocks()
	if rec := w.commit(uAN2, w.sig(uAN2, late)); rec.Code == http.StatusOK || w.blocks() != n {
		t.Errorf("committed at the end: %d %s", rec.Code, rec.Body)
	}
	// The session begun before the end goes on with the own role only.
	w.wantError(w.assignCall(uAN2, uAN, uAN), http.StatusForbidden, "not_allowed", "after, same session")
	if w.me(uAN2).Acting != nil {
		t.Error("after: me still says acting")
	}
	if rec := w.call(uAN2, "GET", "/api/dashboard", nil); rec.Code != http.StatusOK {
		t.Errorf("after: the own dashboard: %d", rec.Code)
	}
}

func TestActing_TheBlockAndTheTimelineSayActingFor_FR_AUTH_06_FR_DASH_02(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.appoint(uAN2, uTL)
	from, _ := w.actingTimes(w.now)
	w.at(from.Add(time.Hour))

	w.wantError(w.assignCall(uAN2, uAN2, uAN2), http.StatusForbidden, "not_allowed", "assigning to oneself")
	p := w.prepare(uAN2, "items.assigned", caseA, assignment(uAN, uAN))
	var c struct{ Actor, Role, For string }
	if err := json.Unmarshal(p.Content, &c); err != nil {
		t.Fatal(err)
	}
	if c.Actor != uAN2 || c.Role != "team_lead" || c.For != uTL {
		t.Errorf("content: %s", p.Content)
	}
	if rec := w.commit(uAN2, w.sig(uAN2, p)); rec.Code != http.StatusOK {
		t.Fatalf("commit: %d %s", rec.Code, rec.Body)
	}
	// What the own role may do is done in the own role.
	own := w.prepare(uAN2, "comment.added", caseB2(w), comment("x"))
	if strings.Contains(string(own.Content), `"for"`) || !strings.Contains(string(own.Content), `"role":"analyst"`) {
		t.Errorf("own action: %s", own.Content)
	}

	var story struct {
		Steps []struct {
			Officer, Role string
			ActingFor     *string `json:"acting_for"`
		}
	}
	w.get(uLM, "/api/cases/timeline"+q(caseA), "timeline", &story)
	n := len(story.Steps)
	if n != 3 {
		t.Fatalf("steps: %+v", story.Steps)
	}
	last := story.Steps[n-1]
	if last.Officer != "Analyst Das" || last.Role != "team_lead" || last.ActingFor == nil || *last.ActingFor != "Lead Thomas" {
		t.Errorf("the acting step: %+v", last)
	}
	for _, s := range story.Steps[:n-1] {
		if s.ActingFor != nil {
			t.Errorf("a step in one's own role says acting for %q", *s.ActingFor)
		}
	}
}

// caseB2 is a case in which u-an2 examines an item, made when first asked for.
func caseB2(w *world) string {
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	w.accept(caseB, "urgent")
	w.assign(caseB, uAN2, uAN2)
	return caseB
}

func TestActing_TheTechnicalReviewerCannotThenReleaseAsActingLabManager_FR_AUTH_06_FR_WF_11(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseD, uIO) // u-tl approved
	w.appoint(uTL, uLM)
	from, _ := w.actingTimes(w.now)
	w.at(from.Add(time.Hour))
	w.wantError(w.call(uTL, "POST", "/api/actions/prepare", prepareBody("final.returned", caseD,
		map[string]any{"items": []any{"M-1"}, "reasons": []any{map[string]any{"mark": "M-1", "reason": "again"}}})),
		http.StatusForbidden, "not_allowed", "returning after one's own technical review")
}

func TestActing_AnEarlyEndByTwoPersonsStopsIt_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	id := w.appoint(uAN2, uTL)
	from, _ := w.actingTimes(w.now)
	w.at(from.Add(time.Hour))
	end := w.prepareUser(uSA, endOf(id))
	w.userSaved(uSA, end)
	if w.me(uAN2).Acting == nil {
		t.Fatal("one person alone ended it")
	}
	w.userSaved(uLM, w.prepareUser(uLM, confirm(end.ID)))
	if a := w.me(uAN2).Acting; a != nil {
		t.Errorf("after the early end: %+v", a)
	}
	w.wantError(w.assignCall(uAN2, uAN, uAN), http.StatusForbidden, "not_allowed", "after the early end")
}

// Every route that the role acted in may use and the own role may not: open to an acting officer, or closed.
func TestActing_EveryRouteOfTheRoleActedInIsOpenedOrKeptClosed_FR_AUTH_06_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	w.secondLead()
	w.toFinalReview(caseD, uIO)
	w.appoint(uTL2, uLM) // a Team Lead as acting Lab Manager
	w.appoint(uAN2, uTL) // an analyst as acting Team Lead
	from, until := w.actingTimes(w.now)

	type try struct {
		path string
		open bool
	}
	for _, v := range []struct {
		who        string
		own, acted auth.Role
		routes     map[string]try
	}{
		{uTL2, auth.TeamLead, auth.LabManager, map[string]try{
			"POST /api/files":                     {"/api/files", true},
			"POST /api/uploads":                   {"/api/uploads", true},
			"POST /api/uploads/{id}/part":         {"/api/uploads/" + strings.Repeat("0", 64) + "/part?offset=0", true},
			"POST /api/uploads/{id}/finish":       {"/api/uploads/" + strings.Repeat("0", 64) + "/finish", true},
			"POST /api/uploads/{id}/stop":         {"/api/uploads/" + strings.Repeat("0", 64) + "/stop", true},
			"POST /api/users/changes/prepare":     {"/api/users/changes/prepare", false},
			"POST /api/users/changes/commit":      {"/api/users/changes/commit", false},
			"GET /api/alerts":                     {"/api/alerts", false},
			"POST /api/incidents/{alert}/release": {"/api/incidents/1/release", false},
			"GET /api/cases/court-package":        {"/api/cases/court-package" + q(caseD), false},
			"GET /api/cases/certificate":          {"/api/cases/certificate" + q(caseD), false},
			"GET /api/revocation-lists":           {"/api/revocation-lists", false},
			"POST /api/revocation-lists/commit":   {"/api/revocation-lists/commit", false},
			"GET /api/figures":                    {"/api/figures", false},
			"GET /api/acting":                     {"/api/acting", false},
		}},
		{uAN2, auth.Analyst, auth.TeamLead, map[string]try{
			"GET /api/cases/file": {filePath(caseD, "M-1", "report"), true},
		}},
	} {
		seen := map[string]bool{}
		for _, rt := range api.Routes(w.config()) {
			k := rt.Method + " " + rt.Path
			if !has(rt.Roles, v.acted) || has(rt.Roles, v.own) {
				continue
			}
			r, known := v.routes[k]
			if !known {
				t.Errorf("%s acting as %s: route %s is not said to be open or closed", v.who, v.acted, k)
				continue
			}
			seen[k] = true
			for when, clock := range map[string]time.Time{"before": from.Add(-time.Second), "during": from, "after": until} {
				w.at(clock)
				var body any
				if rt.Method != "GET" {
					body = map[string]any{}
				}
				code := w.call(v.who, rt.Method, r.path, body).Code
				// An open route fails on the empty request, or succeeds; it does not answer 401 or 403.
				open := code != http.StatusForbidden && code != http.StatusUnauthorized
				if want := r.open && when == "during"; open != want {
					t.Errorf("%s acting as %s, %s: %s answers %d, open = %v", v.who, v.acted, when, k, code, want)
				}
			}
		}
		for _, k := range slices.Sorted(maps.Keys(v.routes)) {
			if !seen[k] && k != "GET /api/acting" { // GET /api/acting is new with this feature
				t.Errorf("%s: no route %s", v.who, k)
			}
		}
	}
}

func actingRouteRows() []routeRow {
	return []routeRow{
		{route: "GET /api/acting", roles: []auth.Role{auth.SuperAdmin, auth.LabManager, auth.Auditor},
			own: func(*world, string) shot { return get("/api/acting") }},
	}
}
