package api

// What each role may and may never do, for the Super Admin, read only (F5.12). It is worked out from the roles of
// the endpoints of the server and from the rules of who signs, so it cannot say more or less than they give.

import (
	"net/http"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// Plain words for every endpoint and action. Those with the same words are shown once. One that has no words here
// is shown by its own name, which the test of this page refuses.
var roleWords = map[string]string{
	"case.accepted":        "Accept a case",
	"case.io_changed":      "Change the Investigating Officer",
	"case.registered":      "Register a case",
	"case.rejected":        "Reject a case",
	"case.reopened":        "Reopen a released case",
	"case.resubmitted":     "Send a rejected case again",
	"case.retention_set":   "Set the retention period",
	"comment.added":        "Add a comment to a case",
	"erasure.ordered":      "Order the erasure of the files of a case",
	"final.returned":       "Return items from the final review",
	"item.imaged":          "Record the imaging of an item",
	"item.kept":            "Keep an item in the laboratory",
	"item.mismatch":        "Record a mismatch",
	"item.not_examined":    "Mark an item as not examined",
	"item.reassigned":      "Change the analyst of an item",
	"item.reseal_assigned": "Name an analyst for re-sealing",
	"item.seal_accepted":   "Allow work on an item with a broken seal",
	"items.assigned":       "Assign an analyst",
	"items.received":       "Receive items",
	"items.resealed":       "Re-seal items",
	"items.returned":       "Sign for returned items",
	"record.corrected":     "Correct a record",
	"report.downloaded":    "Download the released report",
	"report.released":      "Release a report",
	"report.signed":        "Sign a report",
	"review.approved":      "Approve a technical review",
	"review.returned":      "Return items from the technical review",
	"secret.revealed":      "Reveal the lock PIN of an own item",

	"clock.compared":      "Record the monthly comparison of the clock",
	"auditor.key_changed": "Change the Auditor server's key",
	"hold.released":       "Release a hold",
	"incident.restored":   "Write an incident record",
	"maintenance.closed":  "End a maintenance window",
	"maintenance.opened":  "Open a maintenance window",

	"GET /api/me":                            "Sign in and out",
	"POST /api/sign-out":                     "Sign in and out",
	"GET /api/maintenance":                   "See whether a maintenance window is open",
	"GET /api/dashboard":                     "See the dashboard of the own role",
	"GET /api/waiting":                       "See what waits for your signature",
	"GET /api/reminders":                     "See your reminders",
	"POST /api/actions/prepare":              "Prepare and save records",
	"POST /api/actions/commit":               "Prepare and save records",
	"POST /api/actions/{id}/refuse":          "Refuse to sign what waits for you",
	"POST /api/actions/{id}/reveal":          "Reveal the lock PIN of an own item",
	"POST /api/files":                        "Upload files for a case",
	"POST /api/uploads":                      "Upload files for a case",
	"POST /api/uploads/{id}/part":            "Upload files for a case",
	"POST /api/uploads/{id}/finish":          "Upload files for a case",
	"POST /api/uploads/{id}/stop":            "Upload files for a case",
	"POST /api/drafts":                       "Keep unfinished cases as drafts",
	"POST /api/drafts/check":                 "Keep unfinished cases as drafts",
	"GET /api/drafts":                        "Keep unfinished cases as drafts",
	"GET /api/drafts/{id}":                   "Keep unfinished cases as drafts",
	"PUT /api/drafts/{id}":                   "Keep unfinished cases as drafts",
	"PUT /api/drafts/{id}/items/{mark}/lock": "Keep unfinished cases as drafts",
	"POST /api/drafts/{id}/delete":           "Keep unfinished cases as drafts",
	"GET /api/cases/timeline":                "Open a case and its custody history",
	"GET /api/cases/record":                  "Open a case and its custody history",
	"GET /api/cases/search":                  "Find a case among those the officer may open",
	"GET /api/cases/receive":                 "Open the items to be received",
	"GET /api/cases/return":                  "Open the items to be collected",
	"GET /api/cases/file":                    "Get a copy of a report or log under review",
	"GET /api/cases/report":                  "Download the released report",
	"GET /api/cases/court-package":           "Make the court package and certificate",
	"GET /api/cases/certificate":             "Make the court package and certificate",
	"GET /api/alerts":                        "See the integrity alerts and holds",
	"POST /api/incidents/{alert}/release":    "Release a hold",
	"GET /api/figures":                       "See the turnaround and rejection figures",
	"GET /api/users":                         "See the users and their certificates",
	"POST /api/users/changes/prepare":        "Propose or confirm a change of a user, with a second person",
	"POST /api/users/changes/commit":         "Propose or confirm a change of a user, with a second person",
	"GET /api/acting":                        "See the appointments of acting officers",
	"GET /api/revocation-lists":              "See the lists of cancelled certificates",
	"POST /api/revocation-lists/prepare":     "Bring in a list of cancelled certificates, with a second person",
	"POST /api/revocation-lists/commit":      "Bring in a list of cancelled certificates, with a second person",
	"GET /api/roles":                         "See what each role may do",
	"GET /api/health":                        "See the health figures of the server",
	"GET /api/backups":                       "See the state of the backups",
}

type roleMay struct {
	Words string   `json:"words"`
	From  []string `json:"from"` // the endpoints and actions that give it
}

type roleRow struct {
	Role  auth.Role `json:"role"`
	May   []roleMay `json:"may"`
	Never []string  `json:"never"`
}

// twoPersons is one thing that needs more than one signature: who signs first and who after.
type twoPersons struct {
	What    string      `json:"what"`
	First   auth.Role   `json:"first"`
	Then    []auth.Role `json:"then"`
	Actions []string    `json:"actions"` // of the rules of the case and of holds
}

// capability is something that the page says a role may never do when the server gives the role none of it.
type capability struct {
	words string
	roles []auth.Role
}

func rolesPage(routes []Route) []roleRow {
	routeRoles := func(key string) []auth.Role {
		i := slices.IndexFunc(routes, func(rt Route) bool { return rt.Method+" "+rt.Path == key })
		if i < 0 {
			return nil
		}
		return routes[i].Roles
	}
	actionRoles := func(names ...string) (out []auth.Role) {
		for _, name := range names {
			out = append(out, workflow.RolesOf(name)...)
		}
		return out
	}
	var signed []string
	for _, name := range workflow.Actions() {
		if kind, err := workflow.KindOf(name); err == nil && kind == workflow.DSC {
			signed = append(signed, name)
		}
	}
	capabilities := []capability{
		{"Open a case record on the main system", routeRoles("GET /api/cases/record")},
		{"Register or change a case record", actionRoles("case.registered", "case.resubmitted", "record.corrected")},
		{"Approve a case, a review or a release", actionRoles("case.accepted", "review.approved", "report.released")},
		{"Sign a step of a case", actionRoles(signed...)},
		{"Download the released report", actionRoles("report.downloaded")},
		{"Propose or confirm a change of a user", routeRoles("POST /api/users/changes/prepare")},
	}

	out := []roleRow{}
	for _, role := range auth.Roles() {
		row := roleRow{Role: role, May: []roleMay{}, Never: []string{}}
		may := func(from string) {
			words := roleWords[from]
			if words == "" {
				words = from
			}
			i := slices.IndexFunc(row.May, func(m roleMay) bool { return m.Words == words })
			if i < 0 {
				row.May = append(row.May, roleMay{Words: words})
				i = len(row.May) - 1
			}
			row.May[i].From = append(row.May[i].From, from)
		}
		for _, name := range slices.Concat(workflow.Actions(), workflow.HoldActions()) {
			if slices.Contains(workflow.RolesOf(name), role) {
				may(name)
			}
		}
		for _, rt := range routes {
			if slices.Contains(rt.Roles, role) {
				may(rt.Method + " " + rt.Path)
			}
		}
		for _, c := range capabilities {
			if !slices.Contains(c.roles, role) {
				row.Never = append(row.Never, c.words)
			}
		}
		// Rules of the whole system that no list of roles states.
		row.Never = append(row.Never, "Change a user, a role or a certificate alone",
			"Change or delete a record of the ledger")
		if role == auth.SuperAdmin {
			row.Never = append(row.Never, "Open your own activity log") // FR-ADM-02
		}
		out = append(out, row)
	}
	return out
}

// twoPersonRules takes the signers from the rules where they are a list there (users and holds). For an action of
// a case with several signers the rules name the first role; who follows is stated here.
func twoPersonRules() []twoPersons {
	change := func(what string, of auth.Role) twoPersons {
		first, then := users.ChangeSigners(of)
		return twoPersons{What: what, First: first, Then: []auth.Role{then}, Actions: []string{}}
	}
	acting := func(what string, of auth.Role) twoPersons {
		_, then := users.ChangeSigners(of)
		return twoPersons{What: what, First: auth.SuperAdmin, Then: []auth.Role{then}, Actions: []string{}}
	}
	hold := func(what string, actions ...string) twoPersons {
		roles := workflow.RolesOf(actions[0])
		return twoPersons{What: what, First: roles[0], Then: roles[1:], Actions: actions}
	}
	ofCase := func(what, action string, then ...auth.Role) twoPersons {
		return twoPersons{What: what, First: workflow.RolesOf(action)[0], Then: then, Actions: []string{action}}
	}
	return []twoPersons{
		change("Change a user, or reset a sign-in", auth.IO),
		change("Change the account of a Lab Manager", auth.LabManager),
		change("Change the record of a Super Admin", auth.SuperAdmin),
		acting("Appoint an acting Lab Manager", auth.LabManager),
		acting("Appoint an acting Team Lead", auth.TeamLead),
		{What: "Bring in a list of cancelled DSCs", First: auth.SuperAdmin, Then: []auth.Role{auth.LabManager}, Actions: []string{}},
		hold("Release a hold", "hold.released"),
		hold("Open or end a maintenance window", "maintenance.opened", "maintenance.closed"),
		hold("Change the Auditor server's key", ledger.ActionKeyChanged),
		ofCase("Order the erasure of the files of a case", "erasure.ordered", auth.TeamLead),
		ofCase("Change the Investigating Officer", "case.io_changed", auth.IO),
		ofCase("Change the analyst of an item after receipt", "item.reassigned", auth.Analyst, auth.Analyst),
		ofCase("Correct what identifies a device", "record.corrected", auth.LabManager),
	}
}

// rolesRoute answers with the page. routes is asked at the request, when the whole table is built.
func rolesRoute(routes func() []Route) Route {
	return Route{Method: "GET", Path: "/api/roles", Roles: []auth.Role{auth.SuperAdmin},
		Handle: func(w http.ResponseWriter, _ *http.Request, _ *auth.Session) {
			writeJSON(w, map[string]any{"roles": rolesPage(routes()), "two_persons": twoPersonRules()})
		}}
}
