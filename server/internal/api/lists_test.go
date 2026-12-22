package api_test

// The lists behind the screens: GET /api/dashboard, /api/users,
// /api/cases/receive and /api/cases/return (FR-DASH-01, FR-AUTH-03,
// FR-CASE-05, FR-WF-03). The shapes are those of web/src/api.ts.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
)

type caseRow struct {
	CaseRef   string   `json:"case_ref"`
	Title     string   `json:"title"`
	Priority  string   `json:"priority"`
	Requested string   `json:"requested"`
	Approved  string   `json:"approved"`
	DueDate   string   `json:"due_date"`
	Status    string   `json:"status"`
	OnHold    bool     `json:"on_hold"`
	Note      string   `json:"note"`
	Analysts  []string `json:"analysts"`
}

type analystRow struct {
	UserID    string `json:"user_id"`
	Name      string `json:"name"`
	OpenItems int    `json:"open_items"`
}

type itemRow struct {
	CaseRef     string `json:"case_ref"`
	Mark        string `json:"mark"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Note        string `json:"note"`
	Priority    string `json:"priority"`
	DueDate     string `json:"due_date"`
	Status      string `json:"status"`
	OnHold      bool   `json:"on_hold"`
}

// dashboard is every field of the four dashboards.
type dashboard struct {
	OpenCases           int `json:"open_cases"`
	OnHold              int `json:"on_hold"`
	ReturnedToMe        int `json:"returned_to_me"`
	ItemsToCollect      int `json:"items_to_collect"`
	AwaitingAcceptance  int `json:"awaiting_acceptance"`
	AwaitingFinalReview int `json:"awaiting_final_review"`
	AwaitingReturn      int `json:"awaiting_return"`
	AwaitingAssignment  int `json:"awaiting_assignment"`
	InExamination       int `json:"in_examination"`
	AwaitingReview      int `json:"awaiting_review"`
	Returned            int `json:"returned"`
	ItemsWithMe         int `json:"items_with_me"`
	Critical            int `json:"critical"`
	Cases               []caseRow
	Collect             []itemRow
	Reports             []struct {
		CaseRef    string `json:"case_ref"`
		Kind       string `json:"kind"`
		ReleasedAt string `json:"released_at"`
	}
	Analysts []analystRow
	Assign   []struct {
		CaseRef    string `json:"case_ref"`
		Title      string `json:"title"`
		Priority   string `json:"priority"`
		AcceptedAt string `json:"accepted_at"`
		Items      []itemRow
	}
	Items []itemRow
	Next  *struct {
		CaseRef  string `json:"case_ref"`
		Mark     string `json:"mark"`
		LockHeld bool   `json:"lock_held"`
		Steps    []struct{ Label, State, At, Hint string }
	}
}

func (d dashboard) refs() []string {
	var out []string
	for _, c := range d.Cases {
		out = append(out, c.CaseRef)
	}
	return out
}

func (d dashboard) row(t *testing.T, ref string) caseRow {
	t.Helper()
	for _, c := range d.Cases {
		if c.CaseRef == ref {
			return c
		}
	}
	t.Fatalf("case %s is not listed: %v", ref, d.refs())
	return caseRow{}
}

const refNew, refBack, refAccepted = "101/2026", "102/2026", "103/2026"

// dashboardWorld has a case of each kind: submitted, rejected, accepted and
// waiting for assignment, in examination (case A, on hold), of another IO (B),
// and re-sealed (D).
func dashboardWorld(t *testing.T) *world {
	w := newWorld(t)
	w.register(refNew, uIO, caseOpts{offence: "Forgery", priority: "critical"})
	w.register(refBack, uIO, caseOpts{offence: "Stalking"})
	w.apply(refBack, "case.rejected", map[string]any{"reason": "Seal photograph missing"}, uLM)
	w.register(refAccepted, uIO, caseOpts{offence: "Mischief", due: w.istDate(10)})
	w.accept(refAccepted, "routine")
	w.register(caseA, uIO, caseOpts{lock: true, priority: "routine"})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	w.receive(caseA, "M-1", uAN)
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	w.toFinalReview(caseD, uIO)
	w.release(caseD)
	w.reseal(caseD, "M-1", "R-2001", uAN)
	w.reseal(caseD, "M-2", "R-2002", uAN)
	w.hold(caseA)
	return w
}

func (w *world) dashboard(who string) (dashboard, string) {
	w.t.Helper()
	rec := w.call(who, "GET", "/api/dashboard", nil)
	var d dashboard
	w.json(rec, &d, "dashboard of "+who)
	return d, rec.Body.String()
}

// noNull fails if a list of the answer is null: the web pages call .map on it.
func noNull(t *testing.T, body string, keys ...string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if !strings.HasPrefix(string(m[k]), "[") {
			t.Errorf("%q is %q, want a list", k, m[k])
		}
	}
}

func TestDashboard_IOSeesOwnCasesOnly_FR_AUTH_03_FR_DASH_01(t *testing.T) {
	w := dashboardWorld(t)
	d, body := w.dashboard(uIO)
	want := []string{refNew, refBack, refAccepted, caseA, caseD}
	got := d.refs()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("cases %v, want %v", got, want)
	}
	if strings.Contains(body, caseB) || strings.Contains(body, offenceB) {
		t.Error("the answer holds another IO's case")
	}
	// The title is the offence. A case waiting for the laboratory is "submitted" (D-18).
	if r := d.row(t, refNew); r.Title != "Forgery" || r.Status != "submitted" || r.Priority != "critical" || r.DueDate != w.istDate(20) || r.OnHold {
		t.Errorf("new case %+v", r)
	}
	if r := d.row(t, refBack); r.Status != "rejected" || r.Note != "Seal photograph missing" {
		t.Errorf("returned case %+v", r)
	}
	if r := d.row(t, caseA); r.Status != "in_examination" || r.Priority != "urgent" || !r.OnHold {
		t.Errorf("case on hold %+v: the approved priority counts", r)
	}
	if d.OnHold != 1 || d.ReturnedToMe != 1 || d.OpenCases != 5 || d.ItemsToCollect != 2 || len(d.Collect) != 2 {
		t.Errorf("counts: open %d, on hold %d, returned %d, to collect %d (%d)", d.OpenCases, d.OnHold, d.ReturnedToMe, d.ItemsToCollect, len(d.Collect))
	}
	for _, c := range d.Collect {
		if c.CaseRef != caseD || !strings.Contains(c.Description, "Acme") || c.Note == "" {
			t.Errorf("item to collect %+v", c)
		}
	}
	if len(d.Reports) != 1 || d.Reports[0].CaseRef != caseD || d.Reports[0].Kind != "report" ||
		d.Reports[0].ReleasedAt != w.now.Format("2006-01-02T15:04:05Z") {
		t.Errorf("reports %+v", d.Reports)
	}
	other, body := w.dashboard(uIO2)
	if !slices.Equal(other.refs(), []string{caseB}) || other.ItemsToCollect != 0 {
		t.Errorf("the other IO: %v", other.refs())
	}
	noNull(t, body, "cases", "collect", "reports")
}

func TestDashboard_LabManagerSeesEveryCaseInQueueOrder_FR_CASE_05_FR_WF_03(t *testing.T) {
	w := dashboardWorld(t)
	d, _ := w.dashboard(uLM)
	if len(d.Cases) != 6 {
		t.Fatalf("cases %v, want all six", d.refs())
	}
	// Approved priority, else the one asked for; then the legal due date.
	if d.Cases[0].CaseRef != refNew || d.Cases[5].CaseRef != refAccepted {
		t.Errorf("order %v: want the critical case first and the routine one last", d.refs())
	}
	if r := d.row(t, refAccepted); r.Requested != "urgent" || r.Approved != "routine" {
		t.Errorf("%+v: the priority asked for is kept beside the approved one", r)
	}
	if r := d.row(t, refNew); r.Requested != "critical" || r.Approved != "" || len(r.Analysts) != 0 {
		t.Errorf("%+v", r)
	}
	r := d.row(t, caseA)
	slices.Sort(r.Analysts)
	if !slices.Equal(r.Analysts, []string{"Analyst Das", "Analyst Rao"}) {
		t.Errorf("analysts %v, want their names", r.Analysts)
	}
	if d.row(t, caseD).Status != "resealed" {
		t.Errorf("case D is %q", d.row(t, caseD).Status)
	}
	if d.AwaitingAcceptance != 2 || d.AwaitingFinalReview != 0 || d.OnHold != 1 || d.AwaitingReturn != 1 {
		t.Errorf("counts: acceptance %d, final review %d, on hold %d, return %d",
			d.AwaitingAcceptance, d.AwaitingFinalReview, d.OnHold, d.AwaitingReturn)
	}
	// M-1 received by u-an and M-2 assigned to u-an2 are open; the re-sealed items of case D are not.
	want := []analystRow{{uAN2, "Analyst Das", 1}, {uAN, "Analyst Rao", 1}}
	slices.SortFunc(d.Analysts, func(a, b analystRow) int { return strings.Compare(a.Name, b.Name) })
	if !slices.Equal(d.Analysts, want) {
		t.Errorf("analysts %+v, want %+v", d.Analysts, want)
	}
}

func TestDashboard_TeamLeadGetsTheCasesToAssign_FR_DASH_01(t *testing.T) {
	w := dashboardWorld(t)
	d, body := w.dashboard(uTL)
	if d.AwaitingAssignment != 1 || d.InExamination != 1 || d.AwaitingReview != 0 || d.Returned != 0 {
		t.Errorf("counts: assign %d, examination %d, review %d, returned %d", d.AwaitingAssignment, d.InExamination, d.AwaitingReview, d.Returned)
	}
	if len(d.Assign) != 1 {
		t.Fatalf("assign %+v, want case %s only", d.Assign, refAccepted)
	}
	a := d.Assign[0]
	if a.CaseRef != refAccepted || a.Title != "Mischief" || a.Priority != "routine" || a.AcceptedAt != w.now.Format("2006-01-02T15:04:05Z") ||
		len(a.Items) != 2 || a.Items[0].Mark != "M-1" || a.Items[0].Type != "mobile" || !strings.Contains(a.Items[0].Description, "Acme") {
		t.Errorf("assign %+v", a)
	}
	// Only analysts may be chosen, and the list includes one with nothing to do.
	if len(d.Analysts) != 2 || strings.Contains(body, "Lead Thomas") {
		t.Errorf("analysts %+v", d.Analysts)
	}
	noNull(t, body, "analysts", "assign")
}

func TestDashboard_AnalystSeesOnlyItemsAssignedToHimOrHer_FR_AUTH_03(t *testing.T) {
	w := dashboardWorld(t)
	d, body := w.dashboard(uAN)
	if len(d.Items) != 1 || d.ItemsWithMe != 1 || d.Critical != 0 || d.OnHold != 1 || d.Returned != 0 {
		t.Fatalf("items %+v, with me %d, critical %d, on hold %d", d.Items, d.ItemsWithMe, d.Critical, d.OnHold)
	}
	if it := d.Items[0]; it.CaseRef != caseA || it.Mark != "M-1" || it.Priority != "urgent" || it.Status != "received" ||
		!it.OnHold || it.DueDate != w.istDate(20) || !strings.Contains(it.Description, "X1-M-1") {
		t.Errorf("item %+v", it)
	}
	n := d.Next
	if n == nil || n.CaseRef != caseA || n.Mark != "M-1" || !n.LockHeld || len(n.Steps) == 0 {
		t.Fatalf("next %+v", n)
	}
	states := map[string]int{}
	for _, s := range n.Steps {
		states[s.State]++
		if s.Label == "" || (s.State != "done" && s.State != "current" && s.State != "todo") {
			t.Errorf("step %+v", s)
		}
	}
	if states["done"] == 0 || states["current"] != 1 || states["todo"] == 0 {
		t.Errorf("steps %+v", n.Steps)
	}
	noSecretIn(t, "the analyst's dashboard", body, devicePIN)
	if strings.Contains(body, caseB) || strings.Contains(body, refNew) {
		t.Error("the answer holds a case in which the analyst has no part")
	}
}

func TestDashboard_ACorrectedOffenceIsTheTitle_FR_LED_05(t *testing.T) {
	w := newWorld(t)
	b := w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.apply(caseA, "record.corrected", map[string]any{"block": b.N, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "offence", "value": "Forgery"}}}, uIO)
	d, _ := w.dashboard(uIO)
	if d.row(t, caseA).Title != "Forgery" {
		t.Errorf("title %q", d.row(t, caseA).Title)
	}
}

// ---------- no query for each row ----------

type countingConnector struct {
	driver.Connector
	n *atomic.Int64
}

func (c countingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return countingConn{conn.(*stdlib.Conn), c.n}, nil
}

type countingConn struct {
	*stdlib.Conn
	n *atomic.Int64
}

func (c countingConn) QueryContext(ctx context.Context, q string, a []driver.NamedValue) (driver.Rows, error) {
	c.n.Add(1)
	return c.Conn.QueryContext(ctx, q, a)
}

func (c countingConn) ExecContext(ctx context.Context, q string, a []driver.NamedValue) (driver.Result, error) {
	c.n.Add(1)
	return c.Conn.ExecContext(ctx, q, a)
}

func (c countingConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	c.n.Add(1)
	return c.Conn.PrepareContext(ctx, q)
}

// counted serves the API over a database handle that counts statements.
func (w *world) counted() *atomic.Int64 {
	w.t.Helper()
	u, err := url.Parse(w.url)
	if err != nil {
		w.t.Fatal(err)
	}
	u.User = url.User("cms_app")
	connector, err := stdlib.GetDefaultDriver().(driver.DriverContext).OpenConnector(u.String())
	if err != nil {
		w.t.Fatal(err)
	}
	n := new(atomic.Int64)
	pool := sql.OpenDB(countingConnector{connector, n})
	w.t.Cleanup(func() { pool.Close() })
	cfg := w.config()
	cfg.DB = pool
	w.serve(cfg)
	return n
}

func TestLists_TheNumberOfQueriesDoesNotGrowWithTheNumberOfCases_NFR_PERF(t *testing.T) {
	w := newWorld(t)
	n := w.counted()
	add := func(from, to int) {
		for i := from; i < to; i++ {
			ref := fmt.Sprintf("%d/2026", 600+i)
			w.register(ref, uIO, caseOpts{})
			w.accept(ref, "urgent")
			if i%2 == 0 {
				w.assign(ref, uAN, uAN2)
			}
		}
	}
	who := []string{uIO, uLM, uTL, uAN}
	measure := func() map[string]int64 {
		out := map[string]int64{}
		for _, u := range who {
			w.as(u)
			before := n.Load()
			w.dashboard(u)
			out[u] = n.Load() - before
		}
		return out
	}
	add(0, 2)
	few := measure()
	add(2, 60)
	many := measure()
	for _, u := range who {
		if few[u] == 0 || many[u] > few[u] {
			t.Errorf("%s: %d statements for 2 cases, %d for 60", u, few[u], many[u])
		}
	}
	// The documents ask for no paging here: every case is in the answer.
	if d, _ := w.dashboard(uLM); len(d.Cases) != 60 {
		t.Errorf("%d cases listed, want 60", len(d.Cases))
	}
}

// ---------- users ----------

func TestUsers_SuperAdminSeesUsersAndNoCaseContent_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	type page struct {
		Users []struct {
			UserID      string `json:"user_id"`
			Name        string `json:"name"`
			Role        string `json:"role"`
			Certificate string `json:"certificate"`
			Active      bool   `json:"active"`
		}
		Pending *struct {
			Name       string `json:"name"`
			Role       string `json:"role"`
			Change     string `json:"change"`
			ProposedBy string `json:"proposed_by"`
			Confirmer  string `json:"confirmer"`
		}
	}
	var p page
	rec := w.call(uSA, "GET", "/api/users", nil)
	w.json(rec, &p, "users")
	if len(p.Users) != 8 || p.Pending != nil {
		t.Fatalf("%d users, pending %+v", len(p.Users), p.Pending)
	}
	for _, u := range p.Users {
		o := w.officers[u.UserID]
		if o == nil || u.Name != o.name || u.Role != string(o.role) || u.Certificate != "registered" || !u.Active {
			t.Errorf("user %+v", u)
		}
	}
	for _, secret := range []string{caseA, offenceA, "password", "totp", "PRIVATE KEY"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("the answer holds %q", secret)
		}
	}

	// A proposed change that nobody has confirmed yet.
	data := w.userRecord(uAN2)
	data["active"] = false
	w.userBlock("user.proposed", uSA, data)
	p = page{}
	w.get(uSA, "/api/users", "users", &p)
	if p.Pending == nil || p.Pending.Name != "Analyst Das" || p.Pending.Role != "analyst" || p.Pending.Change == "" ||
		p.Pending.ProposedBy != "Super Admin Sen" || p.Pending.Confirmer == "" {
		t.Fatalf("pending %+v", p.Pending)
	}
	for _, u := range p.Users {
		if want := map[bool]string{true: "change_proposed", false: "registered"}[u.UserID == uAN2]; u.Certificate != want || !u.Active {
			t.Errorf("user %+v: nothing changes before the confirmation", u)
		}
	}
}

// ---------- receiving and return ----------

func TestReceive_ShowsOnlyTheCallersItemsAwaitingReceipt_FR_ITEM_01_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	var r struct {
		CaseRef      string `json:"case_ref"`
		Title        string `json:"title"`
		Priority     string `json:"priority"`
		HandedOverBy string `json:"handed_over_by"`
		Items        []struct {
			Mark        string `json:"mark"`
			Description string `json:"description"`
			SealNo      string `json:"seal_no"`
			Upload      bool   `json:"upload"`
		}
	}
	w.get(uAN, "/api/cases/receive"+q(caseA), "receive", &r)
	// The person who hands the items over is the custodian who took them in.
	if r.CaseRef != caseA || r.Title != offenceA || r.Priority != "urgent" || r.HandedOverBy != custodian {
		t.Errorf("%+v", r)
	}
	if len(r.Items) != 1 || r.Items[0].Mark != "M-1" || r.Items[0].SealNo != "S-1001" || r.Items[0].Upload ||
		!strings.Contains(r.Items[0].Description, "X1-M-1") {
		t.Fatalf("items %+v", r.Items)
	}
	w.receive(caseA, "M-1", uAN)
	rec := w.call(uAN, "GET", "/api/cases/receive"+q(caseA), nil)
	if rec.Code == 200 && strings.Contains(rec.Body.String(), `"M-1"`) {
		t.Errorf("a received item is still offered: %s", rec.Body)
	}
}

func TestReturn_ShowsTheResealedItemsToTheCasesIO_FR_WF_14(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseD, uIO)
	w.release(caseD)
	w.reseal(caseD, "M-1", "R-2001", uAN)
	w.reseal(caseD, "M-2", "R-2002", uAN)
	var r struct {
		CaseRef    string `json:"case_ref"`
		Title      string `json:"title"`
		ReleasedAt string `json:"released_at"`
		Items      []struct {
			Mark        string `json:"mark"`
			Description string `json:"description"`
			SealNo      string `json:"seal_no"`
			ResealedBy  string `json:"resealed_by"`
			Condition   string `json:"condition"`
			Examination string `json:"examination"`
			Photographs int    `json:"photographs"`
		}
	}
	w.get(uIO, "/api/cases/return"+q(caseD), "return", &r)
	if r.CaseRef != caseD || r.Title != offenceA || r.ReleasedAt != w.now.Format("2006-01-02T15:04:05Z") || len(r.Items) != 2 {
		t.Fatalf("%+v", r)
	}
	i := r.Items[0]
	if i.Mark != "M-1" || i.SealNo != "R-2001" || i.ResealedBy != "Analyst Rao" || i.Condition == "" || i.Examination == "" ||
		i.Photographs != 1 || !strings.Contains(i.Description, "X1-M-1") {
		t.Errorf("item %+v: the seal is the new one", i)
	}
}

func TestCases_OwnCaseFollowsAChangeOfIOAndOfAnalyst_FR_WF_12(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	timeline := "/api/cases/timeline" + q(caseA)
	status := func(who string) int { return w.call(who, "GET", timeline, nil).Code }

	w.apply(caseA, "case.io_changed", map[string]any{"new_io": uIO2, "reason": "Transfer"}, uLM, uIO2)
	if status(uIO) != 404 || status(uIO2) != 200 {
		t.Errorf("after the change of IO: old %d, new %d; want 404 and 200", status(uIO), status(uIO2))
	}
	if d, _ := w.dashboard(uIO); len(d.Cases) != 0 {
		t.Errorf("the former IO still lists %v", d.refs())
	}
	w.wantError(w.tryPrepare(uIO, "comment.added", caseA, comment("x")), 404, "not_found", "the former IO")

	if status(uAN2) != 404 {
		t.Fatalf("an analyst with no item: %d", status(uAN2))
	}
	w.apply(caseA, "item.reassigned", map[string]any{"items": []any{"M-1", "M-2"}, "analyst": uAN2}, uTL)
	if status(uAN) != 404 || status(uAN2) != 200 {
		t.Errorf("after the change of analyst: old %d, new %d; want 404 and 200", status(uAN), status(uAN2))
	}
}
