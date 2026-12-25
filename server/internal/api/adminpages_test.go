package api_test

// The Super Admin's pages about the system: what each role may do (F5.12) and the health figures (F5.13) and the
// backups (F5.14).

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// adminRouteRows are the rows of these pages in the table of every route (matrix_test.go).
func adminRouteRows() []routeRow {
	admin := []auth.Role{auth.SuperAdmin}
	row := func(path string) routeRow {
		return routeRow{route: "GET " + path, roles: admin, own: func(*world, string) shot { return get(path) }}
	}
	return []routeRow{row("/api/roles"), row("/api/health"), row("/api/backups")}
}

// onlySuperAdmin wants path to answer the Super Admin and to refuse every other role, each with one audit entry.
func onlySuperAdmin(t *testing.T, path string) {
	t.Helper()
	w := newWorld(t)
	for _, role := range auth.Roles() {
		who := officerOf[role]
		rec, e := w.oneEntry(w.shotRequest(get(path), w.as(who)), string(role))
		want, result := http.StatusForbidden, "refused"
		if role == auth.SuperAdmin {
			want, result = http.StatusOK, "ok"
		}
		if rec.Code != want {
			t.Errorf("%s: %d, want %d: %s", role, rec.Code, want, rec.Body)
		}
		w.wantWho(e, who, result, string(role))
		if e != nil && !strings.Contains(e["action"], path) {
			t.Errorf("%s: action %q", role, e["action"])
		}
	}
}

func TestRolesPage_OnlyTheSuperAdmin_FR_AUTH_03(t *testing.T) { onlySuperAdmin(t, "/api/roles") }

type rolesPage struct {
	Roles []struct {
		Role string
		May  []struct {
			Words string
			From  []string
		}
		Never []string
	}
	TwoPersons []struct {
		What, First string
		Then        []string
	} `json:"two_persons"`
}

// The page is compared with the endpoints of the server and the rules of who signs: each role is told of exactly
// what these give it, in words.
func TestRolesPage_AgreesWithTheEndpointsAndTheSigners_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	var page rolesPage
	w.get(uSA, "/api/roles", "roles", &page)
	if len(page.Roles) != len(auth.Roles()) {
		t.Fatalf("%d roles", len(page.Roles))
	}
	routes := api.Routes(w.config())
	for i, role := range auth.Roles() {
		got := page.Roles[i]
		if got.Role != string(role) {
			t.Fatalf("role %d is %q, want %q", i, got.Role, role)
		}
		var want, from []string
		for _, rt := range routes {
			if slices.Contains(rt.Roles, role) {
				want = append(want, rt.Method+" "+rt.Path)
			}
		}
		for _, name := range append(workflow.Actions(), workflow.HoldActions()...) {
			if slices.Contains(workflow.RolesOf(name), role) {
				want = append(want, name)
			}
		}
		for _, m := range got.May {
			from = append(from, m.From...)
			// Words, not the address or name of the code.
			if m.Words == "" || strings.Contains(m.Words, "/api/") || slices.Contains(want, m.Words) {
				t.Errorf("%s: no words for %v: %q", role, m.From, m.Words)
			}
			if slices.Contains(got.Never, m.Words) {
				t.Errorf("%s: %q both may and may never", role, m.Words)
			}
		}
		slices.Sort(want)
		slices.Sort(from)
		if !slices.Equal(from, slices.Compact(want)) {
			t.Errorf("%s: told of\n%v\nthe server gives\n%v", role, from, want)
		}
	}

	never := func(role auth.Role, words string) bool {
		return slices.Contains(page.Roles[slices.Index(auth.Roles(), role)].Never, words)
	}
	for _, role := range []auth.Role{auth.SuperAdmin, auth.Auditor} {
		for _, words := range []string{"Open a case record on the main system", "Sign a step of a case"} {
			if !never(role, words) {
				t.Errorf("%s: not told that it may never %q", role, words)
			}
		}
	}
	if never(auth.LabManager, "Open a case record on the main system") {
		t.Error("the Lab Manager opens cases")
	}
	if !never(auth.SuperAdmin, "Open your own activity log") {
		t.Error("FR-ADM-02 is not told")
	}

	two := map[string]string{}
	for _, c := range page.TwoPersons {
		two[c.What] = c.First + " > " + strings.Join(c.Then, ", ")
	}
	for what, signers := range map[string]string{
		"Change a user, or reset a sign-in":        "super_admin > lab_manager",
		"Change the account of a Lab Manager":      "super_admin > auditor",
		"Change the record of a Super Admin":       "lab_manager > auditor",
		"Appoint an acting Lab Manager":            "super_admin > auditor",
		"Appoint an acting Team Lead":              "super_admin > lab_manager",
		"Bring in a list of cancelled DSCs":        "super_admin > lab_manager",
		"Release a hold":                           "auditor > lab_manager",
		"Open or end a maintenance window":         "auditor > lab_manager",
		"Order the erasure of the files of a case": "lab_manager > team_lead",
		"Change the Investigating Officer":         "lab_manager > io",
	} {
		if two[what] != signers {
			t.Errorf("%q: %q, want %q", what, two[what], signers)
		}
	}
}

// Every action that more than one officer signs is on the list of actions that need two persons.
func TestRolesPage_ListsEveryActionWithSeveralSigners_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	var page struct {
		TwoPersons []struct{ Actions []string } `json:"two_persons"`
	}
	w.get(uSA, "/api/roles", "roles", &page)
	var listed []string
	for _, c := range page.TwoPersons {
		listed = append(listed, c.Actions...)
	}
	for _, name := range append(workflow.Actions(), workflow.HoldActions()...) {
		several := len(workflow.RolesOf(name)) > 1 && slices.Contains(workflow.HoldActions(), name)
		if (workflow.Several(name) || several) && !slices.Contains(listed, name) {
			t.Errorf("%s is not listed", name)
		}
	}
}

func TestHealth_OnlyTheSuperAdmin_FR_ADM_03(t *testing.T) { onlySuperAdmin(t, "/api/health") }

type healthPage struct {
	Database struct {
		Reachable bool
		Bytes     *int64
	}
	Storage      *struct{ Free, Total uint64 }
	DatabaseDisk *struct{ Free, Total uint64 } `json:"database_disk"`
	Auditor      *struct {
		LastContact  string `json:"last_contact"`
		DifferenceMS int64  `json:"difference_ms"`
	}
	WaitingReceipts *int64 `json:"waiting_receipts"`
	Lists           []struct {
		Authority, Issued string
		NextDue           string `json:"next_due"`
	}
	Version   string
	CheckedAt string `json:"checked_at"`
}

func TestHealth_FiguresOnly_FR_ADM_03(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	var waiting int64
	if err := w.super.QueryRow(`SELECT count(*) FROM ledger_blocks b WHERE NOT EXISTS (SELECT 1 FROM receipts r WHERE r.n = b.n)`).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	if waiting == 0 {
		t.Fatal("the world has no waiting block")
	}

	var h healthPage
	w.get(uSA, "/api/health", "health", &h)
	if !h.Database.Reachable || h.Database.Bytes == nil || *h.Database.Bytes <= 0 {
		t.Errorf("database: %+v", h.Database)
	}
	if h.Storage == nil || h.Storage.Total == 0 || h.Storage.Free > h.Storage.Total {
		t.Errorf("storage: %+v", h.Storage)
	}
	// No folder is configured and the Auditor was never asked: not known, not zero.
	if h.DatabaseDisk != nil || h.Auditor != nil {
		t.Errorf("shown without being known: %+v %+v", h.DatabaseDisk, h.Auditor)
	}
	if h.WaitingReceipts == nil || *h.WaitingReceipts != waiting {
		t.Errorf("waiting: %v, want %d", h.WaitingReceipts, waiting)
	}
	if len(h.Lists) != 1 || h.Lists[0].Authority != "CN=API Test Root" || h.Lists[0].Issued == "" || h.Lists[0].NextDue == "" {
		t.Errorf("lists: %+v", h.Lists)
	}
	if h.CheckedAt != w.now.UTC().Format("2006-01-02T15:04:05Z") {
		t.Errorf("checked at %q", h.CheckedAt)
	}

	a := w.oneAuditor()
	a.deliver()
	if _, err := a.sender.CheckClock(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := w.config()
	cfg.Auditor, cfg.DatabaseFolder = a.sender, t.TempDir()
	w.serve(cfg)
	rec := w.call(uSA, "GET", "/api/health", nil)
	var after healthPage
	w.json(rec, &after, "health")
	if after.Auditor == nil || after.Auditor.LastContact == "" || after.DatabaseDisk == nil || after.DatabaseDisk.Total == 0 {
		t.Errorf("after contact: %+v %+v", after.Auditor, after.DatabaseDisk)
	}
	if after.WaitingReceipts == nil || *after.WaitingReceipts != 0 {
		t.Errorf("waiting after delivery: %v", after.WaitingReceipts)
	}
	// Figures only: no case, file, officer or action.
	secrets := []string{caseA, caseB, "letter", "case.", "M-1", offenceB}
	for id, o := range w.officers {
		secrets = append(secrets, id, o.name)
	}
	for _, s := range secrets {
		if strings.Contains(rec.Body.String(), s) {
			t.Errorf("the answer holds %q: %s", s, rec.Body)
		}
	}
}

// A figure that cannot be read is left out, and the others are still given.
func TestHealth_AFigureThatIsNotKnownIsLeftOut_FR_ADM_03(t *testing.T) {
	w := newWorld(t)
	cfg := w.config()
	cfg.DatabaseFolder = w.dir + "/not-there"
	w.serve(cfg)
	var h healthPage
	w.get(uSA, "/api/health", "health", &h)
	if h.DatabaseDisk != nil || h.Database.Bytes == nil || h.Storage == nil {
		t.Errorf("%+v", h)
	}
}

func TestBackups_OnlyTheSuperAdmin_FR_ADM_03(t *testing.T) { onlySuperAdmin(t, "/api/backups") }

type lastRun struct{ State, Ended string }

type backupsPage struct {
	Backup    lastRun
	Filecopy  lastRun
	CheckedAt string `json:"checked_at"`
}

func TestBackups_NeverASuccessThatIsNotKnown_NFR_AVL_01(t *testing.T) {
	w := newWorld(t)
	dir := t.TempDir()
	cfg := w.config()
	cfg.JobRecords = dir
	w.serve(cfg)
	at := func(ago time.Duration) string { return w.now.Add(-ago).UTC().Format("2006-01-02T15:04:05Z") }
	record := func(ago time.Duration, ok bool) string {
		return fmt.Sprintf(`{"ended":%q,"ok":%t}`, at(ago), ok)
	}
	for _, c := range []struct{ name, content, state, ended string }{
		{"no record", "", "missing", ""},
		{"made an hour ago", record(time.Hour, true), "ok", at(time.Hour)},
		{"made 26 hours ago", record(26*time.Hour, true), "ok", at(26 * time.Hour)},
		{"older", record(26*time.Hour+time.Second, true), "old", at(26*time.Hour + time.Second)},
		{"failed", record(time.Hour, false), "failed", at(time.Hour)},
		{"failed long ago", record(100*time.Hour, false), "failed", at(100 * time.Hour)},
		{"of the future", record(-time.Hour, true), "unreadable", ""},
		{"no JSON", "done", "unreadable", ""},
		{"no result", fmt.Sprintf(`{"ended":%q}`, at(time.Hour)), "unreadable", ""},
		{"no time", `{"ok":true}`, "unreadable", ""},
		{"too long", record(time.Hour, true) + strings.Repeat(" ", 5000), "unreadable", ""},
	} {
		for _, job := range []string{"backup", "filecopy"} {
			path := filepath.Join(dir, job+".json")
			if err := os.RemoveAll(path); err != nil {
				t.Fatal(err)
			}
			if c.content == "" {
				continue
			}
			if err := os.WriteFile(path, []byte(c.content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var p backupsPage
		w.get(uSA, "/api/backups", c.name, &p)
		want := lastRun{c.state, c.ended}
		if p.Backup != want || p.Filecopy != want {
			t.Errorf("%s: %+v %+v, want %+v", c.name, p.Backup, p.Filecopy, want)
		}
		if p.CheckedAt != at(0) {
			t.Errorf("checked at %q", p.CheckedAt)
		}
	}
	// A server with no folder of records knows nothing.
	cfg.JobRecords = ""
	w.serve(cfg)
	var p backupsPage
	w.get(uSA, "/api/backups", "no folder", &p)
	if p.Backup.State != "missing" || p.Filecopy.State != "missing" {
		t.Errorf("%+v", p)
	}
}
