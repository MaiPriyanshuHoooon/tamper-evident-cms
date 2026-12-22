package auditor

// The alert for a late block (SDS §3.6, table of results): the block is kept, and somebody has to look at it.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// AlertLate is a block that was stored and marked late.
const AlertLate = "late"

const whatLate = "late"

// lateAlert stores the alert of block b in the transaction that stores the block, so that no late block is
// without one. A block that is sent again gets its stored receipt and no second alert.
func (a *Auditor) lateAlert(ctx context.Context, tx *sql.Tx, b ledger.Block) error {
	detail, err := json.Marshal([]Difference{{Table: tableBlocks, Block: b.N, Case: b.CaseRef, What: whatLate}})
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
		VALUES ($1, $2, $3, (SELECT coalesce(max(id), 0) FROM public.checks))`,
		a.now().UTC(), AlertLate, string(detail)); err != nil {
		return fmt.Errorf("store the alert: %w", err)
	}
	return nil
}
