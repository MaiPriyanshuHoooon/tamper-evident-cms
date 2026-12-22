package workflow

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// WriteRows writes into cases, case_files and items the rows that stored blocks give, without judging them: the
// Auditor's expected rows (SDS §5.3). It is for blocks whose checks were already made when they were stored;
// Rebuild and Apply judge a block, and both write with the same functions as this does.
//
// blocks holds every block of each case it names, up to the newest wanted, the blocks of one case in case order.
// Rows are written only for blocks numbered above from; the earlier ones only move the state of their case on.
// Each block is read once. Blocks of no case are ignored. tx decides which tables are written: the names are not
// qualified.
func WriteRows(ctx context.Context, tx *sql.Tx, blocks []ledger.Block, from int64) error {
	states := map[string]State{}
	history := map[string][]ledger.Block{}
	for _, b := range blocks {
		if b.CaseRef == "" {
			continue
		}
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		c, err := parseContent(e.Content)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		cur, prior := states[b.CaseRef], history[b.CaseRef]
		after, held := holdStep(cur, c, e)
		if !held {
			a, err := c.action()
			if err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
			if after, err = Next(cur, a); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
			switch {
			case b.N <= from:
			case c.Action == actionRegistered:
				err = cases.WriteRegistration(ctx, tx, b)
			default:
				err = writeDecision(ctx, tx, c, e.SavedAt, b.N, prior, after)
			}
			if err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
		}
		states[b.CaseRef] = after
		history[b.CaseRef] = append(prior, b)
	}
	return nil
}
