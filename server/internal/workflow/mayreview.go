package workflow

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// MayReview returns, of the cases in a review state that are given with it, those whose next review userID may take
// by the rule of checkSelfReview (FR-WF-11): the technical review, or the release after the final review. One query
// reads the blocks of them all. It decides what is shown, not what is allowed. A case with a block that cannot be
// read is left out and logged: no action on it is taken either.
func MayReview(ctx context.Context, tx *sql.Tx, userID string, states map[string]CaseState) (map[string]bool, error) {
	may := map[string]bool{}
	if len(states) == 0 {
		return may, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT n, case_ref, envelope FROM ledger_blocks
		WHERE case_ref = ANY($1::text[]) ORDER BY case_ref, case_seq`, slices.Collect(maps.Keys(states)))
	if err != nil {
		return nil, fmt.Errorf("workflow: blocks of the cases under review: %w", err)
	}
	defer rows.Close()
	logs, bad := map[string]*cases.Log{}, map[string]bool{}
	for rows.Next() {
		var raw ledger.Block
		if err := rows.Scan(&raw.N, &raw.CaseRef, &raw.Envelope); err != nil {
			return nil, fmt.Errorf("workflow: blocks of the cases under review: %w", err)
		}
		if logs[raw.CaseRef] == nil {
			logs[raw.CaseRef] = &cases.Log{}
		}
		b, err := cases.ReadBlock(raw)
		if err != nil {
			slog.Error("workflow: a block of a case under review cannot be read", "block", raw.N, "err", err)
			bad[raw.CaseRef] = true
			continue
		}
		logs[raw.CaseRef].Add(b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("workflow: blocks of the cases under review: %w", err)
	}
	for ref, log := range logs {
		c := cases.Content{Action: actionReviewApproved, Actor: userID, Case: ref}
		if states[ref] == CaseFinalReview {
			c.Action = actionReleased
		}
		err := checkSelfReview(c, log)
		switch {
		case err == nil:
			may[ref] = !bad[ref]
		case !errors.Is(err, ErrSelfReview):
			slog.Error("workflow: who may review a case cannot be told", "case", ref, "err", err)
		}
	}
	return may, nil
}
