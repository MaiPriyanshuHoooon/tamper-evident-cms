package api

// The lists behind the screens (FR-DASH-01, FR-AUTH-03). Each answer is read at one moment with a fixed number of
// queries, however many cases there are. They show the working rows without the check of a case (SDS §5.1,
// limit): opening a case runs it.
//
// limit: no list of a dashboard is paged: each holds every case the officer may see, and the pages draw a long one
// in parts. The search (search.go) is paged; the upgrade is the same paging here, with counts over all cases.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	actionRejected       = "case.rejected"
	actionAccepted       = "case.accepted"
	actionReviewReturned = "review.returned"
	actionFinalReturned  = "final.returned"
	actionReport         = "report.signed"
	actionNotExamined    = "item.not_examined"
	actionResealed       = "items.resealed"

	stamp = "2006-01-02T15:04:05Z"
)

type lists struct {
	cfg     Config
	figured sync.Mutex // held while the figures are worked out
}

// view reads with f in one read-only transaction and answers with what it gives.
func (l *lists) view(w http.ResponseWriter, r *http.Request, f func(ctx context.Context, tx *sql.Tx) (any, error)) {
	var out any
	err := readTx(r.Context(), l.cfg.DB, func(tx *sql.Tx) (err error) {
		out, err = f(r.Context(), tx)
		return err
	})
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, out)
}

// rows runs a query and calls scan for every row.
func rows(ctx context.Context, tx *sql.Tx, scan func(*sql.Rows) error, query string, args ...any) error {
	r, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("read a list: %w", err)
	}
	defer r.Close()
	for r.Next() {
		if err := scan(r); err != nil {
			return fmt.Errorf("read a list: %w", err)
		}
	}
	return r.Err()
}

// ---------- cases, items and blocks ----------

type listedCase struct {
	ref, title, requested, approved, due, status string
	lastBlock                                    int64
	onHold                                       bool
	items                                        []listedItem
	// reopened are the marks under amendment, while a released case is reopened (FR-WF-16); nil otherwise.
	reopened []string
}

// released reports whether the item keeps its released report while others of the case are amended.
func (c *listedCase) released(mark string) bool {
	return c.reopened != nil && !slices.Contains(c.reopened, mark)
}

// beforeRelease reports whether a case with this status has its report still to be released.
func beforeRelease(status string) bool {
	switch workflow.CaseState(status) {
	case workflow.CaseInExamination, workflow.CaseTechReview, workflow.CaseFinalReview:
		return true
	}
	return false
}

// priority is the approved one, else the one asked for.
func (c *listedCase) priority() string {
	if c.approved != "" {
		return c.approved
	}
	return c.requested
}

// shown is the status as the pages name it: a case that waits for the laboratory is "submitted" (D-18).
func shown(status string) string {
	if status == "registered" {
		return string(workflow.CaseSubmitted)
	}
	return status
}

type listedItem struct {
	mark, kind, description, seal, newSeal, status, analyst string
	lockHeld                                                bool
	resealed                                                []byte // condition_resealed
}

// sealNow is the number of the seal the item has now.
func (i listedItem) sealNow() string {
	if i.newSeal != "" {
		return i.newSeal
	}
	return i.seal
}

var itemTypes = map[string]string{"mobile": "Mobile phone", "computer": "Computer", "storage_media": "Storage media",
	"cctv": "CCTV recorder", "drone": "Drone", "sim": "SIM card", "digital_files": "Digital files", "online_account": "Online account"}

// putDue puts the legal due date of the case in a row of a queue (FR-CASE-05), and says that it is overdue: the date
// is before today in India and no report has been released, as in the search. today is a date of India.
func (c *listedCase) putDue(row m, today string) {
	optional(row, "due_date", c.due)
	released := c.reopened != nil // a case reopened for an amendment had its report
	switch workflow.CaseState(c.status) {
	case workflow.CaseReleased, workflow.CaseResealed, workflow.CaseClosed, workflow.CaseErased:
		released = true
	}
	if c.due != "" && c.due < today && !released {
		row["overdue"] = true
	}
}

// readCases returns, in queue order, the cases that where picks, each with its items and its hold. where is one of
// the fixed conditions of this package, never text of a request. An item that a resubmission left out ("removed") is
// not part of the case any more, so no list has it; the history keeps it.
func readCases(ctx context.Context, tx *sql.Tx, where string, args ...any) ([]*listedCase, error) {
	var out []*listedCase
	var refs []string
	byRef := map[string]*listedCase{}
	err := rows(ctx, tx, func(r *sql.Rows) error {
		c := &listedCase{}
		var approved sql.NullString
		var due sql.NullTime
		if err := r.Scan(&c.ref, &c.title, &c.requested, &approved, &due, &c.status, &c.lastBlock); err != nil {
			return err
		}
		c.approved, c.status = approved.String, shown(c.status)
		if due.Valid {
			c.due = due.Time.Format(time.DateOnly)
		}
		out, refs, byRef[c.ref] = append(out, c), append(refs, c.ref), c
		return nil
	}, `SELECT case_ref, offence, priority_requested, priority_approved, due_date, status, last_block FROM cases
		WHERE `+where+` ORDER BY `+cases.QueueOrder, args...)
	if err != nil {
		return nil, err
	}
	err = rows(ctx, tx, func(r *sql.Rows) error {
		var ref string
		var i listedItem
		var maker, model, newSeal, analyst sql.NullString
		if err := r.Scan(&ref, &i.mark, &i.kind, &maker, &model, &i.seal, &newSeal, &i.status, &analyst, &i.lockHeld, &i.resealed); err != nil {
			return err
		}
		i.newSeal, i.analyst = newSeal.String, analyst.String
		i.description = itemTypes[i.kind]
		if device := strings.TrimSpace(maker.String + " " + model.String); device != "" {
			i.description += ", " + device
		}
		byRef[ref].items = append(byRef[ref].items, i)
		return nil
	}, `SELECT case_ref, mark, type, make, model, seal_no, new_seal_no, status, analyst, lock_held, condition_resealed
		FROM items WHERE case_ref = ANY($1::text[]) AND status <> 'removed' ORDER BY case_ref, mark`, refs)
	if err != nil {
		return nil, err
	}
	if err := markReopened(ctx, tx, out); err != nil {
		return nil, err
	}
	held, err := workflow.Held(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, c := range out {
		c.onHold = held[c.ref] || held[""]
	}
	return out, nil
}

// readOwnCases is readCases of the cases in which the user has a part (casesSeenBy).
func readOwnCases(ctx context.Context, tx *sql.Tx, role auth.Role, userID string) ([]*listedCase, error) {
	where, err := casesSeenBy(role)
	if err != nil {
		return nil, err
	}
	return readCases(ctx, tx, where, userID)
}

// markReopened sets the reopened marks of each case that is before release and has a case.reopened block: a case
// that far back with such a block has been released and not yet released again.
func markReopened(ctx context.Context, tx *sql.Tx, list []*listedCase) error {
	var refs []string
	for _, c := range list {
		if beforeRelease(c.status) {
			refs = append(refs, c.ref)
		}
	}
	blocks, err := lastOf(ctx, tx, refs, actionReopened)
	if err != nil {
		return err
	}
	for _, c := range list {
		if b, ok := blocks[c.ref]; ok {
			var d struct {
				Items []string `json:"items"`
			}
			if err := json.Unmarshal(b.Data, &d); err != nil {
				return fmt.Errorf("block %d: %w", b.n, err)
			}
			c.reopened = d.Items
		}
	}
	return nil
}

// blockContent is what the lists read of a stored block.
type blockContent struct {
	n       int64
	savedAt time.Time
	Action  string          `json:"action"`
	Actor   string          `json:"actor"`
	Case    string          `json:"case"`
	Role    string          `json:"role"`
	For     string          `json:"for"`
	Data    json.RawMessage `json:"data"`
}

func readContent(b ledger.Block) (blockContent, ledger.Envelope, error) {
	c := blockContent{n: b.N}
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err == nil {
		c.savedAt = e.SavedAt
		err = json.Unmarshal(e.Content, &c)
	}
	if err != nil {
		return c, e, fmt.Errorf("block %d: %w", b.N, err)
	}
	return c, e, nil
}

// lastOf returns, for each of the cases, its newest block of the action.
func lastOf(ctx context.Context, tx *sql.Tx, refs []string, action string) (map[string]blockContent, error) {
	out := map[string]blockContent{}
	if len(refs) == 0 {
		return out, nil
	}
	err := rows(ctx, tx, func(r *sql.Rows) error {
		var b ledger.Block
		if err := r.Scan(&b.N, &b.Envelope); err != nil {
			return err
		}
		c, _, err := readContent(b)
		out[c.Case] = c
		return err
	}, `SELECT n, envelope FROM ledger_blocks WHERE case_ref = ANY($1::text[]) AND position($2::bytea in envelope) > 0
		ORDER BY case_ref, case_seq`, refs, []byte(`"content":{"action":"`+action+`",`))
	return out, err
}

// returnedForRework are the cases whose newest change was a return by a review.
func returnedForRework(ctx context.Context, tx *sql.Tx, list []*listedCase) (map[string]bool, error) {
	var at []int64
	for _, c := range list {
		if c.status == string(workflow.CaseInExamination) {
			at = append(at, c.lastBlock)
		}
	}
	out := map[string]bool{}
	err := rows(ctx, tx, func(r *sql.Rows) error {
		var b ledger.Block
		if err := r.Scan(&b.N, &b.Envelope); err != nil {
			return err
		}
		c, _, err := readContent(b)
		out[c.Case] = c.Action == actionReviewReturned || c.Action == actionFinalReturned
		return err
	}, `SELECT n, envelope FROM ledger_blocks WHERE n = ANY($1::bigint[])`, at)
	return out, err
}

type person struct{ id, name, role string }

// people returns every user, by name.
func people(ctx context.Context, tx *sql.Tx) (list []person, names map[string]string, active map[string]bool, err error) {
	names, active = map[string]string{}, map[string]bool{}
	err = rows(ctx, tx, func(r *sql.Rows) error {
		var p person
		var on bool
		if err := r.Scan(&p.id, &p.name, &p.role, &on); err != nil {
			return err
		}
		list, names[p.id], active[p.id] = append(list, p), p.name, on
		return nil
	}, `SELECT user_id, name, role, active FROM users ORDER BY name, user_id`)
	return list, names, active, err
}

// ---------- dashboards ----------

type m = map[string]any

var ist = time.FixedZone("IST", 5*3600+30*60)

// holdAlert is what the Lab Manager's dashboard says while a hold lasts (FR-ALR-01, FR-DASH-03), and what every
// dashboard says while holds are not known. The Auditor server is asked, before the database is read: it places
// and ends the holds.
func (l *lists) holdAlert(ctx context.Context) m {
	incidents, err := l.cfg.Auditor.Incidents(ctx)
	if err != nil {
		slog.Warn("api: the holds could not be asked", "err", err)
		return m{"case_ref": "", "unknown": true,
			"detail": "The Auditor server cannot be reached, so it is not known whether a case is on hold."}
	}
	if len(incidents) == 0 {
		return nil
	}
	held := slices.IndexFunc(incidents, func(i feed.Incident) bool { return i.Ended == nil })
	if held < 0 {
		return m{"case_ref": incidents[0].CaseRef, "ended": true, "detail": fmt.Sprintf(
			"Work goes on, signatures missing. Incidents open: %d. See Alerts.", lasting(incidents))}
	}
	return m{"case_ref": incidents[held].CaseRef, "detail": fmt.Sprintf("On hold since %s IST. Incidents open: %d. See Alerts.",
		incidents[held].Since.In(ist).Format("02 Jan 2006 15:04"), lasting(incidents))}
}

func (l *lists) dashboard(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	// "as" asks for the dashboard of the role acted in (FR-AUTH-06).
	role := sess.Role
	if as := auth.Role(r.URL.Query().Get("as")); as != "" {
		acted, err := l.cfg.actedIn(r.Context(), sess)
		if err == nil && as != acted {
			err = notAllowed
		}
		if err != nil {
			refuse(w, err)
			return
		}
		role = acted
	}
	alert := l.holdAlert(r.Context())
	// Alerts are oversight, which an acting officer does not get. That holds are not known is told to everybody.
	if sess.Role != auth.LabManager && alert["unknown"] != true {
		alert = nil
	}
	today := l.cfg.Now().In(ist).Format(time.DateOnly)
	of := func(ctx context.Context, tx *sql.Tx) (any, error) {
		switch role {
		case auth.IO:
			return ioDashboard(ctx, tx, sess.UserID, today)
		case auth.LabManager:
			return managerDashboard(ctx, tx, today)
		case auth.TeamLead:
			return leadDashboard(ctx, tx, sess.UserID, today)
		case auth.Analyst:
			return analystDashboard(ctx, tx, sess.UserID, today)
		}
		return nil, notAllowed
	}
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		out, err := of(ctx, tx)
		if err == nil && alert != nil {
			out.(m)["alert"] = alert
		}
		return out, err
	})
}

// optional puts value under key unless it is empty: the pages read an absent field, not "".
func optional(row m, key, value string) {
	if value != "" {
		row[key] = value
	}
}

func ioDashboard(ctx context.Context, tx *sql.Tx, userID, today string) (any, error) {
	list, err := readOwnCases(ctx, tx, auth.IO, userID)
	if err != nil {
		return nil, err
	}
	var rejected, released []string
	for _, c := range list {
		// A reopened case keeps its released report (FR-WF-16).
		if c.reopened != nil {
			released = append(released, c.ref)
		}
		switch workflow.CaseState(c.status) {
		case workflow.CaseRejected:
			rejected = append(rejected, c.ref)
		case workflow.CaseReleased, workflow.CaseResealed, workflow.CaseClosed:
			released = append(released, c.ref)
		}
	}
	rejections, err := lastOf(ctx, tx, rejected, actionRejected)
	if err != nil {
		return nil, err
	}
	releases, err := lastOf(ctx, tx, released, actionReleased)
	if err != nil {
		return nil, err
	}
	open, onHold := 0, 0
	rowsOut, collect, reports := []m{}, []m{}, []m{}
	for _, c := range list {
		if c.status != string(workflow.CaseClosed) && c.status != string(workflow.CaseErased) {
			open++
		}
		if c.onHold {
			onHold++
		}
		row := m{"case_ref": c.ref, "title": c.title, "priority": c.priority(), "status": c.status, "on_hold": c.onHold}
		c.putDue(row, today)
		if b, ok := rejections[c.ref]; ok {
			var d struct {
				Reason string `json:"reason"`
			}
			if err := json.Unmarshal(b.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.n, err)
			}
			optional(row, "note", d.Reason)
		}
		rowsOut = append(rowsOut, row)
		for _, i := range c.items {
			if i.status == string(workflow.ItemResealed) {
				item := m{"case_ref": c.ref, "mark": i.mark, "description": i.description,
					"note": "Re-sealed, seal no. " + i.sealNow() + ". Collect it from the laboratory."}
				c.putDue(item, today)
				collect = append(collect, item)
			}
		}
		if b, ok := releases[c.ref]; ok {
			if c.reopened != nil {
				row["reopened"] = true
			}
			reports = append(reports, m{"case_ref": c.ref, "kind": "report", "released_at": b.savedAt.UTC().Format(stamp)})
		}
	}
	return m{"open_cases": open, "on_hold": onHold, "returned_to_me": len(rejected), "items_to_collect": len(collect),
		"cases": rowsOut, "collect": collect, "reports": reports}, nil
}

// openItem reports whether an analyst still has work on the item.
func openItem(c *listedCase, i listedItem) bool {
	switch workflow.CaseState(c.status) {
	case workflow.CaseReleased, workflow.CaseResealed, workflow.CaseClosed:
		return false
	}
	switch workflow.ItemState(i.status) {
	case workflow.ItemResealed, workflow.ItemReturned, workflow.ItemKept, workflow.ItemNotExamined:
		return false
	}
	return i.analyst != "" && !c.released(i.mark)
}

// toBeResealed reports whether an item of a released case is a device that is not re-sealed yet. An uploaded file
// has no seal.
func toBeResealed(i listedItem) bool {
	s := workflow.ItemState(i.status)
	return i.kind != "digital_files" && (s == workflow.ItemReported || s == workflow.ItemNotExamined)
}

// analystRows are the active analysts with the number of items each has open.
func analystRows(list []*listedCase, all []person, active map[string]bool) []m {
	open := map[string]int{}
	for _, c := range list {
		for _, i := range c.items {
			if openItem(c, i) {
				open[i.analyst]++
			}
		}
	}
	out := []m{}
	for _, p := range all {
		if p.role == string(auth.Analyst) && active[p.id] {
			out = append(out, m{"user_id": p.id, "name": p.name, "open_items": open[p.id]})
		}
	}
	return out
}

func managerDashboard(ctx context.Context, tx *sql.Tx, today string) (m, error) {
	list, err := readCases(ctx, tx, `true`)
	if err != nil {
		return nil, err
	}
	all, names, active, err := people(ctx, tx)
	if err != nil {
		return nil, err
	}
	count := map[workflow.CaseState]int{}
	onHold := 0
	rowsOut := []m{}
	for _, c := range list {
		count[workflow.CaseState(c.status)]++
		if c.onHold {
			onHold++
		}
		analysts := []string{}
		for _, i := range c.items {
			if i.analyst != "" && !slices.Contains(analysts, names[i.analyst]) {
				analysts = append(analysts, names[i.analyst])
			}
		}
		row := m{"case_ref": c.ref, "title": c.title, "requested": c.requested, "analysts": analysts,
			"status": c.status, "on_hold": c.onHold}
		optional(row, "approved", c.approved)
		c.putDue(row, today)
		rowsOut = append(rowsOut, row)
	}
	return m{"awaiting_acceptance": count[workflow.CaseSubmitted], "awaiting_final_review": count[workflow.CaseFinalReview],
		"on_hold": onHold, "awaiting_return": count[workflow.CaseResealed], "cases": rowsOut,
		"analysts": analystRows(list, all, active)}, nil
}

// userID is who asks. An Analyst who acts as Team Lead is not offered as an analyst: he or she does the review.
func leadDashboard(ctx context.Context, tx *sql.Tx, userID, today string) (any, error) {
	list, err := readCases(ctx, tx, `true`)
	if err != nil {
		return nil, err
	}
	all, _, active, err := people(ctx, tx)
	if err != nil {
		return nil, err
	}
	delete(active, userID)
	returned, err := returnedForRework(ctx, tx, list)
	if err != nil {
		return nil, err
	}
	var accepted []string
	review, reassign, reseal := []m{}, []m{}, []m{}
	count := map[workflow.CaseState]int{}
	back := 0
	for _, c := range list {
		count[workflow.CaseState(c.status)]++
		if c.status == string(workflow.CaseAccepted) {
			accepted = append(accepted, c.ref)
		}
		if returned[c.ref] {
			back++
		}
		// Before review, a case whose items have an analyst may have that analyst changed (FR-WF-04).
		if (c.status == string(workflow.CaseAssigned) || c.status == string(workflow.CaseInExamination)) &&
			slices.ContainsFunc(c.items, func(i listedItem) bool { return i.analyst != "" }) {
			row := m{"case_ref": c.ref, "title": c.title, "on_hold": c.onHold}
			c.putDue(row, today)
			reassign = append(reassign, row)
		}
		// After release a device still in the laboratory is to be re-sealed (FR-WF-13, FR-WF-18).
		if c.status == string(workflow.CaseReleased) && slices.ContainsFunc(c.items, toBeResealed) {
			row := m{"case_ref": c.ref, "title": c.title, "on_hold": c.onHold}
			c.putDue(row, today)
			reseal = append(reseal, row)
		}
		if c.status == string(workflow.CaseTechReview) {
			row := m{"case_ref": c.ref, "title": c.title, "priority": c.priority(), "on_hold": c.onHold}
			c.putDue(row, today)
			review = append(review, row)
		}
	}
	acceptances, err := lastOf(ctx, tx, accepted, actionAccepted)
	if err != nil {
		return nil, err
	}
	assign := []m{}
	for _, c := range list {
		if c.status != string(workflow.CaseAccepted) {
			continue
		}
		items := []m{}
		for _, i := range c.items {
			if i.analyst == "" {
				items = append(items, m{"mark": i.mark, "type": i.kind, "description": i.description})
			}
		}
		row := m{"case_ref": c.ref, "title": c.title, "priority": c.priority(), "on_hold": c.onHold,
			"accepted_at": acceptances[c.ref].savedAt.UTC().Format(stamp), "items": items}
		c.putDue(row, today)
		assign = append(assign, row)
	}
	return m{"awaiting_assignment": count[workflow.CaseAccepted], "in_examination": count[workflow.CaseInExamination],
		"awaiting_review": count[workflow.CaseTechReview], "returned": back,
		"analysts": analystRows(list, all, active), "assign": assign, "review": review, "reassign": reassign, "reseal": reseal}, nil
}

func analystDashboard(ctx context.Context, tx *sql.Tx, userID, today string) (any, error) {
	list, err := readOwnCases(ctx, tx, auth.Analyst, userID)
	if err != nil {
		return nil, err
	}
	returned, err := returnedForRework(ctx, tx, list)
	if err != nil {
		return nil, err
	}
	shownNow, err := revealable(ctx, tx, list, userID)
	if err != nil {
		return nil, err
	}
	critical, onHold, back := 0, 0, 0
	items := []m{}
	var next, heldNext m
	for _, c := range list {
		for _, i := range c.items {
			// Re-sealing after a release is still the analyst's work.
			switch workflow.ItemState(i.status) {
			case workflow.ItemResealed, workflow.ItemReturned, workflow.ItemKept:
				continue
			}
			if i.analyst != userID || c.released(i.mark) {
				continue
			}
			if c.priority() == "critical" {
				critical++
			}
			if c.onHold {
				onHold++
			}
			if returned[c.ref] {
				back++
			}
			row := m{"case_ref": c.ref, "mark": i.mark, "description": i.description, "priority": c.priority(),
				"status": i.status, "on_hold": c.onHold}
			c.putDue(row, today)
			if shownNow[itemKey{c.ref, i.mark}] {
				row["reveal"] = true
			}
			items = append(items, row)
			if !analystCanWork(c, i) {
				continue
			}
			work := m{"case_ref": c.ref, "mark": i.mark, "lock_held": i.lockHeld, "steps": itemSteps(c, i)}
			if !c.onHold && next == nil {
				next = work
			} else if c.onHold && heldNext == nil {
				heldNext = work
			}
		}
	}
	out := m{"items_with_me": len(items), "critical": critical, "on_hold": onHold, "returned": back, "items": items}
	if next == nil {
		next = heldNext // every item with work is held: show the first
	}
	if next != nil {
		out["next"] = next
	}
	return out, nil
}

// accepts reports whether the workflow takes the action on this item now (workflow.Next, the one rule). A hold is
// judged apart, by onHold.
func accepts(c *listedCase, i listedItem, action string) bool {
	s := workflow.State{Case: workflow.CaseState(c.status), Items: map[string]workflow.ItemState{}}
	for _, o := range c.items {
		s.Items[o.mark] = workflow.ItemState(o.status)
	}
	if c.reopened != nil {
		s.Reopened = map[string]workflow.ItemState{}
		for _, mark := range c.reopened {
			s.Reopened[mark] = s.Items[mark]
		}
	}
	_, err := workflow.Next(s, workflow.Action{Name: action, Items: []string{i.mark}, Upload: i.kind == "digital_files"})
	return err == nil
}

// analystCanWork reports whether the analyst of the item has a step to take on it, were its case not held. An
// uploaded file has no seal, so nothing is re-sealed.
func analystCanWork(c *listedCase, i listedItem) bool {
	return accepts(c, i, "items.received") || accepts(c, i, "item.imaged") || accepts(c, i, actionReport) ||
		i.kind != "digital_files" && accepts(c, i, actionResealed)
}

type itemKey struct{ ref, mark string }

// revealable are the items of the analyst whose lock secret can be revealed now: the workflow takes the reveal
// (workflow.Next), the case is not held and a secret is stored under the latest registration (workflow.RevealSecret).
func revealable(ctx context.Context, tx *sql.Tx, list []*listedCase, userID string) (map[itemKey]bool, error) {
	out := map[itemKey]bool{}
	var refs []string
	for _, c := range list {
		for _, i := range c.items {
			if !c.onHold && i.analyst == userID && i.lockHeld && accepts(c, i, actionRevealed) {
				out[itemKey{c.ref, i.mark}] = true
				refs = append(refs, c.ref)
			}
		}
	}
	if len(refs) == 0 {
		return out, nil
	}
	latest, err := lastOf(ctx, tx, refs, actionRegistered)
	if err != nil {
		return nil, err
	}
	again, err := lastOf(ctx, tx, refs, actionResubmitted)
	if err != nil {
		return nil, err
	}
	maps.Copy(latest, again)
	stored := map[itemKey]bool{}
	err = rows(ctx, tx, func(r *sql.Rows) error {
		var k itemKey
		var registration int64
		if err := r.Scan(&k.ref, &k.mark, &registration); err != nil {
			return err
		}
		if registration == latest[k.ref].n {
			stored[k] = true
		}
		return nil
	}, `SELECT case_ref, mark, registration FROM item_secrets WHERE case_ref = ANY($1::text[])`, refs)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(out, func(k itemKey, _ bool) bool { return !stored[k] })
	return out, nil
}

// itemSteps are what is done and what is to come on one item, for its analyst.
func itemSteps(c *listedCase, i listedItem) []m {
	labels := []string{"Assigned to you", "Receive the item", "Image and check the fingerprint", "Sign the report", "Reviews and release", "Re-seal the item"}
	current := 1
	switch workflow.ItemState(i.status) {
	case workflow.ItemReceived, workflow.ItemMismatch, workflow.ItemSealBroken:
		current = 2
	case workflow.ItemVerified:
		current = 3
	case workflow.ItemReported, workflow.ItemNotExamined:
		current = 4
		if c.status == string(workflow.CaseReleased) {
			current = 5
		}
	}
	steps := make([]m, len(labels))
	for n, label := range labels {
		state := "todo"
		switch {
		case n < current:
			state = "done"
		case n == current:
			state = "current"
		}
		steps[n] = m{"label": label, "state": state}
	}
	if i.status == string(workflow.ItemMismatch) {
		steps[current]["hint"] = "The evidence did not match what was registered. Tell the Lab Manager."
	}
	return steps
}

// ---------- users ----------

var roleNames = map[auth.Role]string{auth.IO: "Investigating Officer", auth.LabManager: "Lab Manager",
	auth.TeamLead: "Team Lead", auth.Analyst: "Analyst", auth.Auditor: "Auditor", auth.SuperAdmin: "Super Admin"}

var resetWords = map[string]string{"password": "password", "authenticator": "authenticator",
	"both": "password and authenticator"}

// users lists the accounts and every change that waits for a second person. No case record is read.
func (l *lists) users(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		all, names, active, err := people(ctx, tx)
		if err != nil {
			return nil, err
		}
		noCase, err := noCaseBlocks(ctx, tx)
		if err != nil {
			return nil, err
		}
		pending, err := users.Pending(noCase)
		if err != nil {
			return nil, err
		}
		// The page of users tells of changes of accounts; appointments are on their own page.
		pending = slices.DeleteFunc(pending, func(p users.PendingChange) bool { return p.Acting != nil })
		current, err := users.Project(noCase)
		if err != nil {
			return nil, err
		}
		now := map[string]users.User{}
		for _, u := range current {
			now[u.UserID] = u
		}
		proposed, waiting := map[string]bool{}, []m{}
		for _, p := range pending {
			proposed[p.Record.UserID] = true
			change, newCertificate := userChange(now, p.Record)
			waiting = append(waiting, m{"user_id": p.Record.UserID, "name": p.Record.Name, "role": p.Record.Role, "change": change,
				"new_certificate": newCertificate, "proposed_by": names[p.Proposer], "confirmer": roleNames[p.Confirmer]})
		}
		list := []m{}
		for _, p := range all {
			// "change_proposed" says that a change of the account waits; "new_certificate" says of which kind.
			certificate := "registered"
			if proposed[p.id] {
				certificate = "change_proposed"
			}
			list = append(list, m{"user_id": p.id, "name": p.name, "role": p.role, "certificate": certificate, "active": active[p.id]})
		}
		out := m{"users": list, "waiting": waiting}
		if len(waiting) > 0 {
			out["pending"] = waiting[0] // the oldest
		}
		return out, nil
	})
}

// userChange says what a proposed record would change, and whether the certificate is part of it.
func userChange(now map[string]users.User, rec users.User) (string, bool) {
	cur, known := now[rec.UserID]
	if !known {
		return "New user", true
	}
	if rec.Reset != "" { // the record itself does not change
		return "Reset of " + resetWords[rec.Reset], false
	}
	var what []string
	if cur.Name != rec.Name {
		what = append(what, "New name")
	}
	if cur.Role != rec.Role {
		what = append(what, "New role: "+roleNames[rec.Role])
	}
	if cur.Active != rec.Active {
		what = append(what, map[bool]string{true: "Activate the account", false: "Deactivate the account"}[rec.Active])
	}
	certificate := cur.CertSHA256 != rec.CertSHA256
	if certificate || len(what) == 0 {
		what = append(what, "New certificate")
	}
	return strings.Join(what, ", "), certificate
}

// ---------- receiving and return ----------

// caseFor reads one case of the officer, after ownCase has said that it is his or hers.
func caseFor(ctx context.Context, tx *sql.Tx, sess *auth.Session, ref string) (*listedCase, []ledger.Block, error) {
	if !utf8NoNUL(ref) {
		return nil, nil, notFound
	}
	blocks, err := ownCase(ctx, tx, sess, ref)
	if err != nil {
		return nil, nil, err
	}
	list, err := readCases(ctx, tx, `case_ref = $1`, ref)
	if err != nil {
		return nil, nil, err
	}
	if len(list) == 0 {
		return nil, nil, fmt.Errorf("case %s has blocks and no row", ref)
	}
	return list[0], blocks, nil
}

// receive is the screen of step 6: the caller's items of a case that await receipt.
func (l *lists) receive(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		c, blocks, err := caseFor(ctx, tx, sess, r.URL.Query().Get("case"))
		if err != nil {
			return nil, err
		}
		from := ""
		prints := map[string]string{} // the registered fingerprint of each uploaded file, by item mark
		for _, b := range blocks {
			content, _, err := readContent(b)
			if err != nil {
				return nil, err
			}
			if content.Action == actionAccepted {
				a, err := workflow.ParseAcceptance(content.Data)
				if err != nil {
					return nil, fmt.Errorf("block %d: %w", b.N, err)
				}
				from = a.ReceivedBy.Name // the custodian who took the items in hands them on
			}
			if content.Action == actionRegistered || content.Action == actionResubmitted {
				var d struct {
					Documents []struct{ Kind, Mark, SHA256 string } `json:"documents"`
				}
				if err := json.Unmarshal(content.Data, &d); err != nil {
					return nil, fmt.Errorf("block %d: %w", b.N, err)
				}
				clear(prints) // the latest version counts
				for _, doc := range d.Documents {
					if doc.Kind == "other" && doc.Mark != "" {
						prints[doc.Mark] = doc.SHA256
					}
				}
			}
		}
		items := []m{}
		for _, i := range c.items {
			if i.analyst == sess.UserID && i.status == string(workflow.ItemAssigned) {
				item := m{"mark": i.mark, "description": i.description, "seal_no": i.sealNow()}
				if i.kind == "digital_files" {
					item["upload"] = true
					optional(item, "sha256", prints[i.mark])
				}
				items = append(items, item)
			}
		}
		return m{"case_ref": c.ref, "title": c.title, "priority": c.priority(), "handed_over_by": from, "items": items}, nil
	})
}

// giveBack is the screen of step 12: the re-sealed items of the IO's case.
func (l *lists) giveBack(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		c, blocks, err := caseFor(ctx, tx, sess, r.URL.Query().Get("case"))
		if err != nil {
			return nil, err
		}
		_, names, _, err := people(ctx, tx)
		if err != nil {
			return nil, err
		}
		released := ""
		resealedBy, examined := map[string]string{}, map[string]string{}
		for _, b := range blocks {
			content, _, err := readContent(b)
			if err != nil {
				return nil, err
			}
			var d struct {
				Items []json.RawMessage `json:"items"`
			}
			var note string
			switch content.Action {
			case actionReleased:
				released = content.savedAt.UTC().Format(stamp)
				continue
			case actionResealed, actionReport, actionNotExamined:
				if err := json.Unmarshal(content.Data, &d); err != nil {
					return nil, fmt.Errorf("block %d: %w", b.N, err)
				}
			}
			switch content.Action {
			case actionReport:
				note = "Examination report signed"
			case actionNotExamined:
				note = "Not examined"
			}
			for _, raw := range d.Items {
				var mark string
				if err := json.Unmarshal(raw, &mark); err != nil {
					return nil, fmt.Errorf("block %d: %w", b.N, err)
				}
				if content.Action == actionResealed {
					resealedBy[mark] = names[content.Actor]
				} else {
					examined[mark] = note
				}
			}
		}
		items := []m{}
		for _, i := range c.items {
			if i.status != string(workflow.ItemResealed) {
				continue
			}
			var cond struct {
				Power       string            `json:"power"`
				Isolation   string            `json:"isolation"`
				Damage      string            `json:"damage"`
				Photographs []json.RawMessage `json:"photographs"`
			}
			if err := json.Unmarshal(i.resealed, &cond); err != nil {
				return nil, fmt.Errorf("item %s of case %s: %w", i.mark, c.ref, err)
			}
			condition := "Power: " + words(cond.Power) + ". Isolation: " + words(cond.Isolation) + "."
			if cond.Damage != "" {
				condition += " Damage: " + cond.Damage
			}
			items = append(items, m{"mark": i.mark, "description": i.description, "seal_no": i.sealNow(),
				"resealed_by": resealedBy[i.mark], "condition": condition, "examination": examined[i.mark],
				"photographs": len(cond.Photographs)})
		}
		return m{"case_ref": c.ref, "title": c.title, "released_at": released, "items": items}, nil
	})
}

// words writes a stored value such as shielded_bag as text.
func words(v string) string { return strings.ReplaceAll(v, "_", " ") }
