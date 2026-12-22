package cases

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// QueueRow is one case in the work queue (FR-CASE-05). The due date and its
// reason are only what the officer entered; the system never calculates them.
type QueueRow struct {
	CaseRef, Status                     string
	PriorityRequested, PriorityApproved string
	DueDate                             *time.Time
	DueReason                           string
	RegisteredOn                        time.Time
}

// queueQuery sorts by the approved priority (else the requested one), then the
// nearest due date (none last), then oldest registration, then case reference.
// limit: no index backs this sort; it reads every case in the given statuses.
// Add an expression index on COALESCE(priority_approved, priority_requested)
// if the queue grows beyond what a scan can serve.
const queueQuery = `SELECT case_ref, status, priority_requested, priority_approved, due_date, due_reason, registered_on
FROM cases
WHERE status = ANY($1::text[])
ORDER BY ` + QueueOrder

// QueueOrder is the order of the work queue, for a query of the cases table.
const QueueOrder = `CASE COALESCE(priority_approved, priority_requested)
		WHEN 'critical' THEN 0 WHEN 'urgent' THEN 1 ELSE 2 END,
	due_date ASC NULLS LAST, registered_on, case_ref`

// Queue lists the cases in the given statuses in queue order. An empty list is
// refused rather than meaning "all cases".
func Queue(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, statuses []string) ([]QueueRow, error) {
	if len(statuses) == 0 {
		return nil, errors.New("cases: queue needs at least one status")
	}
	rows, err := q.QueryContext(ctx, queueQuery, statuses)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QueueRow
	for rows.Next() {
		var r QueueRow
		var approved, reason sql.NullString
		var due sql.NullTime
		if err := rows.Scan(&r.CaseRef, &r.Status, &r.PriorityRequested, &approved, &due, &reason, &r.RegisteredOn); err != nil {
			return nil, err
		}
		r.PriorityApproved = approved.String
		r.DueReason = reason.String
		if due.Valid {
			d := due.Time
			r.DueDate = &d
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
