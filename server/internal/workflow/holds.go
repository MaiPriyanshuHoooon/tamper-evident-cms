package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Held returns the cases that are on hold, for the lists: from the hold blocks, read by the rule of StateOf
// (holdStep), and from the Auditor's last answer that was stored, as the blocks come only after the restore. The
// key "" is the whole ledger. It decides what is shown, not what is allowed: the Guard does that.
func Held(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[string]bool, error) {
	// The predicate is that of the index ledger_blocks_holds.
	rows, err := q.QueryContext(ctx, `SELECT case_ref, envelope FROM ledger_blocks
		WHERE position('"content":{"action":"hold.'::bytea in envelope) > 0 ORDER BY case_ref, case_seq`)
	if err != nil {
		return nil, fmt.Errorf("workflow: holds: %w", err)
	}
	defer rows.Close()
	held := map[string]bool{}
	for rows.Next() {
		var ref sql.NullString
		var envelope []byte
		if err := rows.Scan(&ref, &envelope); err != nil {
			return nil, fmt.Errorf("workflow: holds: %w", err)
		}
		e, err := ledger.ParseEnvelope(envelope)
		if err != nil {
			return nil, fmt.Errorf("workflow: holds: case %s: %w", ref.String, err)
		}
		c, err := cases.ReadContent(e.Content)
		if err != nil {
			return nil, fmt.Errorf("workflow: holds: case %s: %w", ref.String, err)
		}
		if s, hold := holdStep(State{Held: held[ref.String]}, c, e); hold {
			held[ref.String] = s.Held
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("workflow: holds: %w", err)
	}
	return held, addListed(ctx, q, held)
}

// addListed adds to held the cases that the newest stored answer of the Auditor lists.
func addListed(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, held map[string]bool) error {
	rows, err := q.QueryContext(ctx, `SELECT answer FROM hold_lists ORDER BY time DESC, id DESC LIMIT 1`)
	if err != nil {
		return fmt.Errorf("workflow: stored holds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var answer []byte
		var count ledger.CaseCount
		if err := rows.Scan(&answer); err != nil {
			return fmt.Errorf("workflow: stored holds: %w", err)
		}
		if err := json.Unmarshal(answer, &count); err != nil {
			return fmt.Errorf("workflow: stored holds: %w", err)
		}
		for _, ref := range count.Holds {
			held[ref] = true
		}
	}
	return rows.Err()
}
