package auditor

// The audit log on the Auditor's pages (FR-AUD-09, FR-LOG-01): both servers' entries, the newest first, with
// filters. It is read only.

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type entryView struct {
	Source string    `json:"source"` // main or auditor
	No     int64     `json:"no"`     // the Auditor's own count over both
	Time   time.Time `json:"time"`
	UserID string    `json:"user_id"`
	Role   string    `json:"role"`
	IP     string    `json:"ip"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Result string    `json:"result"`
}

// auditWhere turns the filters of the address into conditions. Every value goes in as an argument.
func auditWhere(r *http.Request) (string, []any, error) {
	query := r.URL.Query()
	where, args := []string{"true"}, []any{}
	add := func(condition string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(condition, len(args)))
	}
	if q := query.Get("before"); q != "" {
		n, err := strconv.ParseInt(q, 10, 64)
		if err != nil {
			return "", nil, badQuery
		}
		add("event_no < $%d", n)
	}
	if q := query.Get("role"); q != "" {
		if _, err := auth.ParseRole(q); err != nil {
			return "", nil, badQuery
		}
		add("role = $%d", q)
	}
	switch query.Get("result") {
	case "":
	case "ok":
		where = append(where, "result = 'ok'")
	case "refused":
		where = append(where, "starts_with(result, 'refused')")
	default:
		return "", nil, badQuery
	}
	// The days are days in IST; "to" counts in full.
	for _, day := range []struct {
		name, condition string
		add             int
	}{{"from", "time >= $%d", 0}, {"to", "time < $%d", 1}} {
		if q := query.Get(day.name); q != "" {
			at, err := time.ParseInLocation(time.DateOnly, q, india)
			if err != nil {
				return "", nil, badQuery
			}
			add(day.condition, at.AddDate(0, 0, day.add).UTC())
		}
	}
	return strings.Join(where, " AND "), args, nil
}

func (a *Auditor) pageAudit(r *http.Request) (any, error) {
	where, args, err := auditWhere(r)
	if err != nil {
		return nil, err
	}
	out := []entryView{}
	err = each(r.Context(), a.conn, func(rows *sql.Rows) error {
		var v entryView
		var own bool
		if err := rows.Scan(&v.No, &own, &v.Time, &v.UserID, &v.Role, &v.IP, &v.Action, &v.Target, &v.Result); err != nil {
			return err
		}
		v.Source, v.Time = "main", v.Time.UTC()
		if own {
			v.Source = "auditor"
		}
		out = append(out, v)
		return nil
	}, `SELECT event_no, main_no IS NULL, time, user_id, role, ip, action, target, result FROM public.audit_log
		WHERE `+where+` ORDER BY event_no DESC LIMIT `+strconv.Itoa(auditPage), args...)
	return map[string]any{"entries": out}, err
}
