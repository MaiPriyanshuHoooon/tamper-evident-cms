package ledger

import (
	"context"
	"database/sql"
	"fmt"
)

// CaseBlocks reads the blocks of one case in case order. Call it inside AppendChecked's
// transaction so the ledger lock holds while the blocks are read.
func CaseBlocks(ctx context.Context, tx *sql.Tx, caseRef string) ([]Block, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT n, case_ref, case_seq, action_id, alg, code, envelope FROM ledger_blocks WHERE case_ref = $1 ORDER BY case_seq`, caseRef)
	if err != nil {
		return nil, fmt.Errorf("ledger: read case %s: %w", caseRef, err)
	}
	defer rows.Close()
	var blocks []Block
	for rows.Next() {
		var b Block
		var code []byte
		if err := rows.Scan(&b.N, &b.CaseRef, &b.CaseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			return nil, fmt.Errorf("ledger: read case %s: %w", caseRef, err)
		}
		copy(b.Code[:], code)
		blocks = append(blocks, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledger: read case %s: %w", caseRef, err)
	}
	return blocks, nil
}
