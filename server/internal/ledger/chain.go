package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrChain means the blocks do not form a sound chain.
var ErrChain = errors.New("ledger: broken chain")

// CheckChain checks every block against its own envelope and its place in the chain: the envelope is the
// canonical form of a valid envelope, n runs 1, 2, 3 with no gap and equals the n column, prev is the
// previous block's code (all zeros for the first, as Append leaves it), alg and code are those of the
// envelope bytes, and the action_id, case_ref and case_seq columns are those of the envelope and its
// content. blocks must be ALL blocks in order. It is pure; a refusal wraps ErrChain.
//
// limit: the whole ledger is read and hashed on each call, so the cost grows with it. Upgrade path:
// check from a trusted checkpoint block.
func CheckChain(blocks []Block) error {
	var prev [32]byte // the previous code; zeros before the first block
	for i, b := range blocks {
		if err := checkLink(b, int64(i+1), &prev); err != nil {
			return err
		}
	}
	return nil
}

// CheckStored is CheckChain on the stored ledger, with one block in memory at a time.
func CheckStored(ctx context.Context, conn *sql.DB) error {
	return CheckTable(ctx, conn, "ledger_blocks")
}

// CheckTable is CheckStored on a table of blocks with the columns of ledger_blocks, as the Auditor's table blocks
// has them; conn is a database or a transaction.
// table is a name from the program, never from input.
func CheckTable(ctx context.Context, conn interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, table string) error {
	rows, err := conn.QueryContext(ctx,
		`SELECT n, case_ref, case_seq, action_id, alg, code, envelope FROM `+table+` ORDER BY n`)
	if err != nil {
		return fmt.Errorf("ledger: read: %w", err)
	}
	defer rows.Close()
	var prev [32]byte
	for want := int64(1); rows.Next(); want++ {
		var b Block
		var caseRef sql.NullString
		var caseSeq sql.NullInt64
		var code []byte
		if err := rows.Scan(&b.N, &caseRef, &caseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			return fmt.Errorf("ledger: read: %w", err)
		}
		b.CaseRef, b.CaseSeq = caseRef.String, caseSeq.Int64
		copy(b.Code[:], code)
		if err := checkLink(b, want, &prev); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("ledger: read: %w", err)
	}
	return nil
}

// checkLink checks the block at position want, whose predecessor has the code
// *prev, and leaves this block's code in *prev.
func checkLink(b Block, want int64, prev *[32]byte) error {
	e, err := ParseEnvelope(b.Envelope)
	if err != nil {
		return fmt.Errorf("%w: block %d: %w", ErrChain, b.N, err)
	}
	if b.N != want || e.N != want {
		return fmt.Errorf("%w: block %d: position %d needs n column and envelope n to be %d (envelope n %d)", ErrChain, b.N, want, want, e.N)
	}
	if e.Prev != *prev {
		return fmt.Errorf("%w: block %d: prev is not the previous block's code", ErrChain, b.N)
	}
	d, err := NewBlock(e) // the columns the envelope implies
	if err != nil {
		return fmt.Errorf("%w: block %d: %w", ErrChain, b.N, err)
	}
	if b.Alg != d.Alg || b.Code != d.Code {
		return fmt.Errorf("%w: block %d: alg or code is not that of the envelope", ErrChain, b.N)
	}
	if b.ActionID != d.ActionID {
		return fmt.Errorf("%w: block %d: action_id is not the content id", ErrChain, b.N)
	}
	if b.CaseRef != d.CaseRef || b.CaseSeq != d.CaseSeq {
		return fmt.Errorf("%w: block %d: case_ref and case_seq differ from the envelope", ErrChain, b.N)
	}
	*prev = d.Code
	return nil
}
