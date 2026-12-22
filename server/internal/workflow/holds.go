package workflow

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Held returns the cases that are on hold, from the hold blocks of all cases, with one query for any number of
// cases. It reads them by the rule of StateOf (holdStep).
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
	return held, rows.Err()
}
