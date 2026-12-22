package feed

// Which blocks have the Auditor's receipt. A row in receipts counts only after its signature is checked with the
// Auditor's key: anyone who can write to the main database can add a row.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type receiptState int

const (
	receiptNone  receiptState = iota // no row
	receiptGood                      // the Auditor's receipt of the block
	receiptFalse                     // a row that is not
)

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// receipts reads the blocks that where selects, each with its row in receipts, and tells f what each row is.
func (s *Sender) receipts(ctx context.Context, q querier, where string, args []any, f func(n int64, state receiptState)) error {
	fail := func(err error) error { return fmt.Errorf("feed: read the receipts: %w", err) }
	rows, err := q.QueryContext(ctx, `SELECT b.n, b.case_ref, b.case_seq, b.code, r.n IS NOT NULL, r.alg, r.code,
		r.received_at, r.sig, r.late FROM ledger_blocks b LEFT JOIN receipts r ON r.n = b.n WHERE `+where, args...)
	if err != nil {
		return fail(err)
	}
	defer rows.Close()
	for rows.Next() {
		var b ledger.Block
		var caseRef, alg sql.NullString
		var caseSeq sql.NullInt64
		var code, receiptCode, sig []byte
		var present bool
		var at sql.NullTime
		var late sql.NullBool
		if err := rows.Scan(&b.N, &caseRef, &caseSeq, &code, &present, &alg, &receiptCode, &at, &sig, &late); err != nil {
			return fail(err)
		}
		state := receiptNone
		if present {
			if s.auditorKey == nil {
				return fail(errors.New("no Auditor key is configured"))
			}
			b.CaseRef, b.CaseSeq = caseRef.String, caseSeq.Int64
			copy(b.Code[:], code)
			r := ledger.Receipt{N: b.N, Alg: alg.String, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq,
				Time: at.Time.UTC(), Late: late.Bool, Sig: sig}
			copy(r.Code[:], receiptCode)
			state = receiptGood
			if len(code) != len(b.Code) || len(receiptCode) != len(r.Code) || s.checkReceipt(r, b) != nil {
				state = receiptFalse
			}
		}
		f(b.N, state)
	}
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	return nil
}

// CaseReceipts returns the blocks of the case that wait for a receipt, and those whose row in receipts is not the
// Auditor's receipt of them. q is the transaction that read the blocks.
func (s *Sender) CaseReceipts(ctx context.Context, q querier, caseRef string) (awaiting, bad []int64, err error) {
	err = s.receipts(ctx, q, `b.case_ref = $1 ORDER BY b.case_seq`, []any{caseRef}, func(n int64, state receiptState) {
		switch state {
		case receiptNone:
			awaiting = append(awaiting, n)
		case receiptFalse:
			bad = append(bad, n)
		}
	})
	return awaiting, bad, err
}
