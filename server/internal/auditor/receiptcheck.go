package auditor

// The receipts that the main server keeps (D-52). The main server cannot remove one, so a receipt written by
// hand stays and stops its case from opening until the comparison reports it and it is taken out.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const tableReceipts = "receipts"

// readReceipts reads the receipts of the main database. unread names each that has no number, algorithm, time or
// lateness, or a time that is none: it counts as changed.
func readReceipts(ctx context.Context, tx *sql.Tx) (out []ledger.Receipt, unread []Difference, err error) {
	err = each(ctx, tx, func(rows *sql.Rows) error {
		var n sql.NullInt64
		var alg sql.NullString
		var at sql.NullTime
		var late sql.NullBool
		var code, sig []byte
		if err := rows.Scan(&n, &alg, &code, &at, &late, &sig); err != nil {
			return err
		}
		if !n.Valid || !alg.Valid || !at.Valid || !late.Valid {
			unread = append(unread, Difference{Table: tableReceipts, Block: n.Int64, What: whatChanged, Field: fieldRecord})
			return nil
		}
		r := ledger.Receipt{N: n.Int64, Alg: alg.String, Time: at.Time.UTC(), Late: late.Bool, Sig: sig}
		copy(r.Code[:], code)
		out = append(out, r)
		return nil
	}, `SELECT n, alg, code, CASE WHEN isfinite(received_at) THEN received_at END, late, sig
		FROM public.receipts ORDER BY n`)
	if err != nil {
		return nil, nil, fmt.Errorf("main database: read receipts: %w", err)
	}
	return out, unread, nil
}

// sameReceipt tells whether r says what the stored receipt s of its number says.
func sameReceipt(s, r ledger.Receipt) bool {
	return len(s.Sig) > 0 && s.Alg == r.Alg && s.Time.Equal(r.Time) && s.Late == r.Late && slices.Equal(s.Sig, r.Sig)
}

// receiptDiffs names the main server's receipts that are not this server's signature over its block of that
// number (or the block still waiting on the main server). A receipt that is missing is no difference.
//
// limit: a receipt that is not the one stored here (one given before this server was restored) has its signature
// verified at every comparison.
func (a *Auditor) receiptDiffs(ctx context.Context, own []head, v *mainView) ([]Difference, error) {
	stored := map[int64]ledger.Receipt{}
	if len(v.receipts) > 0 {
		if err := each(ctx, a.conn, func(rows *sql.Rows) error {
			var r ledger.Receipt
			err := rows.Scan(&r.N, &r.Alg, &r.Time, &r.Late, &r.Sig)
			stored[r.N] = r
			return err
		}, `SELECT n, alg, received_at, late, sig FROM public.receipts`); err != nil {
			return nil, fmt.Errorf("read own receipts: %w", err)
		}
	}
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	waiting := map[int64]*mainBlock{}
	for _, b := range v.waiting {
		waiting[b.n] = b
	}
	var diffs []Difference
	for _, r := range v.receipts {
		var h head
		var code []byte // of the block, worked out from its bytes
		switch {
		case r.N >= 1 && r.N <= int64(len(own)):
			h, code = own[r.N-1], own[r.N-1].code
		case waiting[r.N] != nil:
			h, code = waiting[r.N].head, waiting[r.N].sum
		}
		r.CaseRef, r.CaseSeq = h.caseRef.String, h.caseSeq.Int64
		// Our own receipt for a block above our last one: we had it (quick looks twice before it acts).
		if r.N > int64(len(own)) && r.Verify(keys.At(r.N)) == nil {
			v.beyond = max(v.beyond, r.N)
		}
		if slices.Equal(r.Code[:], code) && (sameReceipt(stored[r.N], r) || r.Verify(keys.At(r.N)) == nil) {
			continue
		}
		diffs = append(diffs, Difference{Table: tableReceipts, Block: r.N, Case: h.caseRef.String, What: whatAdded,
			Found: hex.EncodeToString(r.Code[:])})
	}
	return diffs, nil
}
