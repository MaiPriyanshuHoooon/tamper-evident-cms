package feed

// The audit events on their way to the Auditor server (FR-LOG-01, SDS §11 POST /events). They leave audit_queue
// only when the Auditor has answered that it stored them.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
)

// eventBatch is how many events one request carries.
const eventBatch = 200

const (
	actionUnreadable = "audit.unreadable" // the Auditor raises an alert for it
	actionOverdue    = "audit.overdue"
)

type numberedEvent struct {
	No    int64           `json:"no"`
	Event json.RawMessage `json:"event"`
}

// SendEvents sends the waiting audit events, the lowest number first, and returns how many left the queue. It
// stops at the first failure. No database lock or transaction is held while the network is used.
func (s *Sender) SendEvents(ctx context.Context) (int, error) {
	sent := 0
	for {
		ids, events, err := s.waitingEvents(ctx)
		if err != nil || len(ids) == 0 {
			return sent, err
		}
		if err := s.postEvents(ctx, events); err != nil {
			return sent, fmt.Errorf("feed: send the audit events: %w", err)
		}
		if _, err := s.conn.ExecContext(ctx, `DELETE FROM audit_queue WHERE id = ANY($1::bigint[])`, ids); err != nil {
			return sent, fmt.Errorf("feed: remove the sent audit events: %w", err)
		}
		sent += len(ids)
		if len(ids) < eventBatch {
			return sent, nil
		}
	}
}

// waitingEvents reads the next batch. A row that is no event, which only a change by hand can make, is sent as an
// event that says so, under its number: it must not stop the rows after it.
func (s *Sender) waitingEvents(ctx context.Context) (ids []int64, events []numberedEvent, err error) {
	fail := func(err error) ([]int64, []numberedEvent, error) {
		return nil, nil, fmt.Errorf("feed: read the audit queue: %w", err)
	}
	rows, err := s.conn.QueryContext(ctx, `SELECT id, no, CASE WHEN octet_length(event) <= $1 THEN event END,
		encode(sha256(event), 'hex') FROM audit_queue ORDER BY no LIMIT $2`, auditlog.MaxBytes, eventBatch)
	if err != nil {
		return fail(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, no int64
		var raw []byte
		var sum string
		if err := rows.Scan(&id, &no, &raw, &sum); err != nil {
			return fail(err)
		}
		e, err := auditlog.Parse(raw)
		if err != nil {
			// No time is known. A fixed one, so that the same row sent again is the same event.
			e = auditlog.Event{Time: time.Unix(0, 0), Action: actionUnreadable, Target: "sha256:" + sum, Result: "alert"}
		}
		encoded, err := auditlog.Encode(e)
		if err != nil {
			return fail(err)
		}
		ids, events = append(ids, id), append(events, numberedEvent{no, encoded})
	}
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	return ids, events, nil
}

// postEvents succeeds only on 204 No Content, the Auditor's word that all are stored.
func (s *Sender) postEvents(ctx context.Context, events []numberedEvent) error {
	body, err := json.Marshal(map[string]any{"events": events})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base.JoinPath("events").String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 300))
	if err != nil {
		return fmt.Errorf("read the answer: %w", err)
	}
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("the Auditor answered %s: %q", res.Status, answer)
	}
	return nil
}

// AlertQueue raises one alert when the oldest audit event has waited more than 5 minutes, by the Sender's clock,
// and reports whether it raised one now. The alert is an event "audit.overdue"; while it waits in the queue, no
// second one is raised.
//
// limit: it reads every queued row to look for that event, so a queue that grows while the Auditor is away is
// read in full at each call. Upgrade path: keep in a column, or in the Sender, that the alert waits.
func (s *Sender) AlertQueue(ctx context.Context) (bool, error) {
	var raw []byte
	err := s.conn.QueryRowContext(ctx, `SELECT coalesce(CASE WHEN octet_length(event) <= $1 THEN event END, '') FROM audit_queue
		WHERE NOT EXISTS (SELECT 1 FROM audit_queue WHERE position($2::bytea IN event) > 0) ORDER BY no LIMIT 1`,
		auditlog.MaxBytes, []byte(`"action":"`+actionOverdue+`"`)).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("feed: read the oldest audit event: %w", err)
	}
	now := s.now()
	// A row that cannot be read has no time to wait from: it is alerted at once.
	if e, err := auditlog.Parse(raw); err == nil && now.Sub(e.Time) <= receiptWait {
		return false, nil
	}
	if err := auditlog.Queue(ctx, s.conn, auditlog.Event{Time: now, Action: actionOverdue, Result: "alert"}); err != nil {
		return false, fmt.Errorf("feed: alert for the audit queue: %w", err)
	}
	return true, nil
}
