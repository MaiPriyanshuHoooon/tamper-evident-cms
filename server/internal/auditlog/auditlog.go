// Package auditlog queues audit events for the ledger (FR-LOG-01).
package auditlog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Event is one audit record (SDS §2.5). It never holds a secret.
type Event struct {
	Time   time.Time
	UserID string
	Role   string
	IP     string
	Action string
	Target string
	Result string
}

// Execer is satisfied by *sql.DB and *sql.Tx, so an event can join a transaction.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Queue stores e as canonical JSON (RFC 8785) in audit_queue. The time is
// written in UTC, cut to whole seconds. Action and result are required.
func Queue(ctx context.Context, x Execer, e Event) error {
	if e.Action == "" || e.Result == "" {
		return errors.New("auditlog: action and result are required")
	}
	raw, err := json.Marshal(map[string]string{
		"time":    e.Time.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z"),
		"user_id": e.UserID, "role": e.Role, "ip": e.IP,
		"action": e.Action, "target": e.Target, "result": e.Result,
	})
	if err != nil {
		return fmt.Errorf("auditlog: encode: %w", err)
	}
	canon, err := ledger.Canonical(raw)
	if err != nil {
		return fmt.Errorf("auditlog: canonical: %w", err)
	}
	if _, err := x.ExecContext(ctx, `INSERT INTO audit_queue (event) VALUES ($1)`, canon); err != nil {
		return fmt.Errorf("auditlog: queue: %w", err)
	}
	return nil
}
