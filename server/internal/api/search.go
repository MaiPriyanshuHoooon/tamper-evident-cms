package api

// GET /api/cases/search (F5.15): the cases the officer may see, searched and filtered, in pages. Every word typed
// must be found, anywhere in the case reference, the FIR number, the police station, the mark, make and model,
// serial number or IMEI of an item, or the name or user ID of its IO or of an analyst of it. Letter case does not
// matter. Lock PINs, comments and reports are not searched. Everything counted is within what the officer may see.
//
// limit: a word of one or two characters holds no group of three, so it is compared with every case.
// limit: the matching cases are sorted before a page is cut, so a page costs as much as the matches.

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	searchPage    = 50
	searchLongest = 100       // characters of the words searched for
	searchLast    = 1_000_000 // the highest page that is asked for
)

// The texts that are searched, written exactly as in the indexes of migration 0399: PostgreSQL uses an index only
// for the same expression.
const (
	caseText = `lower(c.case_ref || ' ' || coalesce(c.fir_no, '') || ' ' || c.police_station)`
	itemText = `lower(i.mark || ' ' || coalesce(i.make, '') || ' ' || coalesce(i.model, '') || ' ' ||
		coalesce(i.serial_no, '') || ' ' || coalesce(i.imei, ''))`
)

// searchFor picks the cases in whose texts every word of the parameters is found (pattern makes the parameter of a
// word). A word holds no space, so none is found across two fields. An item that a resubmission left out is not
// part of its case. The limit to what the officer may see (casesSeenBy) stands beside it in the same query.
func searchFor(params []string) string {
	each := make([]string, len(params))
	for i, p := range params {
		has := " LIKE lower(" + p + "::text)"
		people := `(SELECT user_id FROM users WHERE lower(name || ' ' || user_id)` + has + ")"
		each[i] = `case_ref IN (SELECT c.case_ref FROM cases c WHERE ` + caseText + has + `
			UNION ALL SELECT c.case_ref FROM cases c WHERE c.io IN ` + people + `
			UNION ALL SELECT i.case_ref FROM items i WHERE i.status <> 'removed' AND ` + itemText + has + `
			UNION ALL SELECT i.case_ref FROM items i WHERE i.status <> 'removed' AND i.analyst IN ` + people + ")"
	}
	return strings.Join(each, " AND ")
}

var plainLike = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

// pattern finds the word anywhere, with every character as itself, % and _ too.
func pattern(word string) string { return "%" + plainLike.Replace(word) + "%" }

type searchQuery struct {
	words, status string
	hold, overdue bool
	page          int
}

func readSearch(r *http.Request) (s searchQuery, ok bool) {
	q := r.URL.Query()
	s = searchQuery{words: strings.TrimSpace(q.Get("q")), status: q.Get("status"), hold: q.Get("hold") == "1",
		overdue: q.Get("overdue") == "1", page: 1}
	if !utf8NoNUL(s.words) || utf8.RuneCountInString(s.words) > searchLongest {
		return s, false
	}
	for _, flag := range []string{q.Get("hold"), q.Get("overdue")} {
		if flag != "" && flag != "1" {
			return s, false
		}
	}
	if s.status != "" && !slices.Contains([]workflow.CaseState{workflow.CaseSubmitted, workflow.CaseRejected,
		workflow.CaseAccepted, workflow.CaseAssigned, workflow.CaseInExamination, workflow.CaseTechReview,
		workflow.CaseFinalReview, workflow.CaseReleased, workflow.CaseResealed, workflow.CaseClosed,
		workflow.CaseErased}, workflow.CaseState(s.status)) {
		return s, false
	}
	if page := q.Get("page"); page != "" {
		n, err := strconv.Atoi(page)
		if err != nil || n < 1 || n > searchLast {
			return s, false
		}
		s.page = n
	}
	return s, true
}

func (l *lists) search(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	s, ok := readSearch(r)
	if !ok {
		refuse(w, badRequest)
		return
	}
	// An acting officer finds the cases that he or she may open.
	as, err := l.cfg.reader(r.Context(), sess)
	if err != nil {
		refuse(w, err)
		return
	}
	if as.Role != sess.Role {
		auditlog.About(r.Context(), "acting as "+string(as.Role)) // FR-LOG-01: the role acted in
	}
	alert := l.holdAlert(r.Context()) // before the database is read, as on the dashboards
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		out, err := searchCases(ctx, tx, as, s, l.cfg.Now())
		if err == nil && alert["unknown"] == true {
			out["alert"] = alert
		}
		return out, err
	})
}

// searchCases reads one page with a fixed number of queries.
func searchCases(ctx context.Context, tx *sql.Tx, sess *auth.Session, s searchQuery, now time.Time) (m, error) {
	where, err := casesSeenBy(sess.Role)
	if err != nil {
		return nil, err
	}
	held, err := workflow.Held(ctx, tx)
	if err != nil {
		return nil, err
	}
	// $1 is the officer. The other parameters are numbered as they are added.
	args := []any{sess.UserID}
	param := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if words := strings.Fields(s.words); len(words) > 0 {
		for i, word := range words {
			words[i] = param(pattern(word))
		}
		where += " AND " + searchFor(words)
	}
	switch s.status {
	case "":
	case string(workflow.CaseSubmitted): // stored as "registered" too (D-18)
		where += " AND status IN ('submitted', 'registered')"
	default:
		where += " AND status = " + param(s.status)
	}
	if s.hold && !held[""] { // "" holds the whole ledger
		refs := []string{}
		for ref, on := range held {
			if on {
				refs = append(refs, ref)
			}
		}
		where += " AND case_ref = ANY(" + param(refs) + "::text[])"
	}
	// Overdue: the legal due date is before today in IST and no report has been released. A case reopened for an
	// amendment had its report.
	found := `SELECT case_ref, offence, fir_no, police_station, priority_requested, priority_approved, due_date,
		registered_on, status, (SELECT name FROM users WHERE user_id = cases.io) AS officer,
		COALESCE(due_date < ` + param(now.In(ist).Format(time.DateOnly)) + `::date
			AND status NOT IN ('released', 'resealed', 'closed', 'erased')
			AND NOT EXISTS (SELECT 1 FROM ledger_blocks b WHERE b.case_ref = cases.case_ref
				AND position(` + param([]byte(`"content":{"action":"`+actionReopened+`",`)) + `::bytea in b.envelope) > 0),
			false) AS overdue
		FROM cases WHERE ` + where
	found = "FROM (" + found + ") f WHERE overdue OR NOT " + param(s.overdue) + "::boolean"

	var total int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) "+found, args...).Scan(&total); err != nil {
		return nil, err
	}
	list := []m{}
	err = rows(ctx, tx, func(r *sql.Rows) error {
		var ref, title, station, requested, status string
		var fir, approved, officer sql.NullString
		var due sql.NullTime
		var overdue bool
		if err := r.Scan(&ref, &title, &fir, &station, &requested, &approved, &due, &status, &officer, &overdue); err != nil {
			return err
		}
		priority := requested
		if approved.Valid {
			priority = approved.String
		}
		row := m{"case_ref": ref, "title": title, "police_station": station, "officer": officer.String,
			"priority": priority, "status": shown(status), "on_hold": held[ref] || held[""], "overdue": overdue}
		optional(row, "fir_no", fir.String)
		if due.Valid {
			row["due_date"] = due.Time.Format(time.DateOnly)
		}
		list = append(list, row)
		return nil
	}, `SELECT case_ref, offence, fir_no, police_station, priority_requested, priority_approved, due_date, status,
		officer, overdue `+found+" ORDER BY "+cases.QueueOrder+
		" LIMIT "+strconv.Itoa(searchPage)+" OFFSET "+strconv.Itoa((s.page-1)*searchPage), args...)
	if err != nil {
		return nil, err
	}
	return m{"total": total, "page": s.page, "page_size": searchPage, "cases": list}, nil
}
