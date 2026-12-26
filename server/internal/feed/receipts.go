package feed

// Which blocks have the Auditor's receipt. A row in receipts counts only after its signature is checked with the
// Auditor's key: anyone who can write to the main database can add a row.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// receiptWait is how long a block may wait for its receipt before the alert (FR-AUD-06).
const receiptWait = 5 * time.Minute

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
	var keys ledger.Keys
	if s.auditorKey != nil {
		var err error
		if keys, err = s.keysIn(ctx, q); err != nil {
			return fail(err)
		}
	}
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
			if len(code) != len(b.Code) || len(receiptCode) != len(r.Code) || checkReceipt(keys, r, b) != nil {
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

// ReceiptTime is the time that the Auditor signed into its receipt of block b, as stored here. A block without
// the Auditor's receipt is an error.
func (s *Sender) ReceiptTime(ctx context.Context, b ledger.Block) (time.Time, error) {
	r, err := s.heldFor(ctx, b)
	if err == nil && (r == nil || r.Code != b.Code) {
		err = errors.New("feed: no receipt of the Auditor for the block")
	}
	if err != nil {
		return time.Time{}, err
	}
	return r.Time, nil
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

// AlertWaiting raises one alert for each block that has waited more than 5 minutes, by the Sender's clock, for the
// Auditor's receipt, and returns the numbers of the blocks alerted now. An alert is an audit event "receipt.overdue";
// receipt_alerts remembers it, because the event leaves audit_queue once it is in a block. No network is used: the
// Auditor cannot know of a block it never got.
//
// limit: every receipt is verified at the first call after a start, and then only the new ones; a row changed
// later is found when its case is opened.
func (s *Sender) AlertWaiting(ctx context.Context) ([]int64, error) {
	after := s.judged.Load()
	var waiting []int64
	last := after
	err := s.receipts(ctx, s.conn, `(r.n IS NULL OR b.n > $1)
		AND NOT EXISTS (SELECT 1 FROM receipt_alerts a WHERE a.n = b.n) ORDER BY b.n`, []any{after},
		func(n int64, state receiptState) {
			if state != receiptGood {
				waiting = append(waiting, n)
			}
			last = max(last, n)
		})
	if err != nil {
		return nil, err
	}
	// Every block up to here is receipted or alerted, and need not be judged again.
	if len(waiting) > 0 {
		last = max(after, waiting[0]-1)
	}
	s.judged.Store(last)

	overdue, err := s.overdue(ctx, waiting)
	if err != nil {
		return nil, err
	}
	var raised []int64
	for _, n := range overdue {
		stored, err := s.alert(ctx, n)
		if err != nil {
			return raised, fmt.Errorf("feed: alert for block %d: %w", n, err)
		}
		if stored {
			raised = append(raised, n)
		}
	}
	return raised, nil
}

// overdue returns those of the waiting blocks that were saved more than receiptWait ago.
func (s *Sender) overdue(ctx context.Context, waiting []int64) (out []int64, err error) {
	if len(waiting) == 0 {
		return nil, nil
	}
	rows, err := s.conn.QueryContext(ctx, `SELECT n, envelope FROM ledger_blocks WHERE n = ANY($1::bigint[]) ORDER BY n`, waiting)
	if err != nil {
		return nil, fmt.Errorf("feed: read the waiting blocks: %w", err)
	}
	defer rows.Close()
	now := s.now()
	for rows.Next() {
		var n int64
		var envelope []byte
		if err := rows.Scan(&n, &envelope); err != nil {
			return nil, fmt.Errorf("feed: read the waiting blocks: %w", err)
		}
		// A block that cannot be read has no age to wait for: it is alerted at once.
		var saved struct {
			At time.Time `json:"saved_at"`
		}
		if err := json.Unmarshal(envelope, &saved); errors.Is(err, nil) && now.Sub(saved.At) <= receiptWait {
			continue
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("feed: read the waiting blocks: %w", err)
	}
	return out, nil
}

// alert records the alert of block n once; stored is false when another call had recorded it.
func (s *Sender) alert(ctx context.Context, n int64) (stored bool, err error) {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() // no effect after Commit
	now := s.now()
	res, err := tx.ExecContext(ctx, `INSERT INTO receipt_alerts (n, alerted_at) VALUES ($1, $2) ON CONFLICT (n) DO NOTHING`, n, now.UTC())
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	if err != nil || rows == 0 {
		return false, err
	}
	if err := auditlog.Queue(ctx, tx, auditlog.Event{Time: now, Action: "receipt.overdue", Target: fmt.Sprintf("block %d", n), Result: "alert"}); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
