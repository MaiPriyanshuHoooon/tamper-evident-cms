package auditor

// The hold that ends by itself (FR-ALR-04, D-74, ADR-045). It is one that this server placed because records are
// missing at the end of the main ledger, as after a restore from a backup. The cause is judged here, from what the
// checks saw and stored; nothing that the main server says about it counts.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/rowcheck"
)

// lossAtEnd returns n, the newest block of this server, when the differences say only that the main database lacks
// its newest records: every block that is there is this server's, and the case, item and user rows are those that
// these blocks give. Otherwise it returns 0. schema is the working place of the check that calls, in tx.
func (a *Auditor) lossAtEnd(ctx context.Context, tx *sql.Tx, schema string, n int64, v *mainView, diffs []Difference) (int64, error) {
	if !v.read || len(v.shape) > 0 || len(v.extra) > 0 || len(v.waiting) > 0 {
		return 0, nil
	}
	k := int64(len(v.blocks))
	for k > 0 && v.blocks[k-1] == nil {
		k--
	}
	if k == n || slices.Contains(v.blocks[:k], nil) {
		return 0, nil
	}
	for _, d := range diffs {
		switch {
		case forGood(d):
		case d.Table == tableBlocks && d.What == whatMissing && d.Block > k:
		case slices.ContainsFunc(rowcheck.Tables, func(t rowcheck.Table) bool { return t.Name == d.Table }):
			// Judged below, against the rows of the blocks that are there.
		default:
			return 0, nil
		}
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT loss`); err != nil {
		return 0, err
	}
	if err := clearRows(ctx, tx, schema); err != nil {
		return 0, err
	}
	if _, err := a.writeRows(ctx, tx, schema, 0, k, nil); err != nil {
		return 0, err
	}
	if err := rowcheck.FixSettings(ctx, tx); err != nil {
		return 0, err
	}
	same := true
	for _, t := range rowcheck.Tables {
		want, err := rowcheck.ReadRows(ctx, tx, schema, t.Name, t.CaseColumn, t.KeyColumn)
		if err != nil {
			return 0, err
		}
		same = same && v.rows[t.Name] != nil && len(rowcheck.CompareRows(t.Name, want, v.rows[t.Name])) == 0
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT loss`); err != nil {
		return 0, err
	}
	if !same {
		return 0, nil
	}
	return n, nil
}

// lastingLosses are the holds placed for a loss that still refuse work and that no other difference has spoiled:
// for each, the newest block that has to come back.
const lastingLosses = `SELECT l.alert_no, l.case_ref, max(l.blocks) AS blocks FROM public.hold_losses l
	WHERE NOT EXISTS (SELECT 1 FROM public.releases r WHERE r.alert_no = l.alert_no AND r.case_ref = l.case_ref)
	AND NOT EXISTS (SELECT 1 FROM public.hold_ends e WHERE e.alert_no = l.alert_no AND e.case_ref = l.case_ref)
	GROUP BY l.alert_no, l.case_ref HAVING NOT bool_or(l.spoiled)`

// spoilLosses notes that a difference other than a loss at the end was found: no hold that stands now ends by
// itself. tx holds lockRows.
func (a *Auditor) spoilLosses(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.hold_losses (alert_no, case_ref, blocks, spoiled, time)
		SELECT alert_no, case_ref, blocks, true, $1 FROM (`+lastingLosses+`) x`, a.now().UTC()); err != nil {
		return fmt.Errorf("auditor: note the difference for the holds: %w", err)
	}
	return nil
}

// noteLosses marks the holds placed since before for the loss of the records up to block n, and raises what the
// lasting ones wait for. tx holds lockRows.
func (a *Auditor) noteLosses(ctx context.Context, tx *sql.Tx, before []Hold, n int64) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.hold_losses (alert_no, case_ref, blocks, spoiled, time)
		SELECT alert_no, case_ref, $1::bigint, false, $2 FROM (`+lastingLosses+`) x WHERE blocks < $1`, n, a.now().UTC()); err != nil {
		return fmt.Errorf("auditor: note the loss for the holds: %w", err)
	}
	now, err := readHolds(ctx, tx)
	if err != nil {
		return err
	}
	for _, h := range now {
		if slices.ContainsFunc(before, func(b Hold) bool { return b.Alert == h.Alert && b.CaseRef == h.CaseRef }) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.hold_losses (alert_no, case_ref, blocks, spoiled, time)
			VALUES ($1, $2, $3, false, $4)`, h.Alert, h.CaseRef, n, a.now().UTC()); err != nil {
			return fmt.Errorf("auditor: note the loss for a hold: %w", err)
		}
	}
	return nil
}

// noteWhole stores, for the full check just written, up to which block the main database holds the receipts that
// this server gave, when a hold waits for that. The check found no difference. tx holds lockRows.
func (a *Auditor) noteWhole(ctx context.Context, tx *sql.Tx, n int64, v *mainView) error {
	var waits bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (`+lastingLosses+`)`).Scan(&waits); err != nil {
		return fmt.Errorf("auditor: read the holds: %w", err)
	}
	if !waits {
		return nil
	}
	held := map[int64]ledger.Receipt{}
	for _, r := range v.receipts {
		held[r.N] = r
	}
	upTo := n
	err := each(ctx, tx, func(rows *sql.Rows) error {
		var r ledger.Receipt
		var code []byte
		if err := rows.Scan(&r.N, &r.Alg, &code, &r.Time, &r.Late, &r.Sig); err != nil {
			return err
		}
		if h := held[r.N]; !slices.Equal(h.Code[:], code) || !sameReceipt(r, h) {
			upTo = min(upTo, r.N-1)
		}
		return nil
	}, `SELECT n, alg, code, received_at, late, sig FROM public.receipts WHERE n <= $1`, n)
	if err != nil {
		return fmt.Errorf("auditor: compare the receipts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.whole_checks (check_id, blocks)
		SELECT max(id), $1::bigint FROM public.checks`, upTo); err != nil {
		return fmt.Errorf("auditor: store the check: %w", err)
	}
	return nil
}

// waitsForCheck tells whether a hold for a loss has no full check yet that found the records back.
//
// limit: while blocks are back without their receipts, a full check follows every comparison (30 s). put-back
// brings both in one transaction.
func (a *Auditor) waitsForCheck(ctx context.Context) (yes bool, err error) {
	err = a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (`+lastingLosses+`) l
		JOIN public.holds h ON h.alert_no = l.alert_no AND h.case_ref = l.case_ref
		WHERE NOT EXISTS (SELECT 1 FROM public.checks c JOIN public.whole_checks w ON w.check_id = c.id
			WHERE c.id > h.after_check AND w.blocks >= l.blocks))`).Scan(&yes)
	if err != nil {
		return false, fmt.Errorf("auditor: read the holds: %w", err)
	}
	return yes, nil
}

// mayEnd tells whether the hold h ends by itself now. It was placed for a loss at the end and no other difference
// was found since; no alert since then names a record or a file, and no hold of another cause stood beside it; the
// newest full check since it found no difference, with every lost record and its first receipt back.
func (a *Auditor) mayEnd(ctx context.Context, q reader, h Hold) (bool, error) {
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (`+lastingLosses+`) l
		JOIN public.holds h ON h.alert_no = l.alert_no AND h.case_ref = l.case_ref
		WHERE h.alert_no = $1 AND h.case_ref = $2
		AND NOT EXISTS (SELECT 1 FROM public.alerts al WHERE al.alert_no > h.alert_no AND al.kind = ANY($3::text[]))
		AND NOT EXISTS (SELECT 1 FROM public.holds o
			LEFT JOIN public.releases r ON r.alert_no = o.alert_no AND r.case_ref = o.case_ref
			WHERE (r.time IS NULL OR r.time >= h.since) AND NOT EXISTS (SELECT 1 FROM public.hold_losses x
				WHERE x.alert_no = o.alert_no AND x.case_ref = o.case_ref GROUP BY x.alert_no HAVING NOT bool_or(x.spoiled)))
		AND l.blocks <= (SELECT w.blocks FROM public.checks c LEFT JOIN public.whole_checks w ON w.check_id = c.id
			WHERE c.kind = $4 AND c.id > h.after_check ORDER BY c.id DESC LIMIT 1))`,
		h.Alert, h.CaseRef, []string{alertRestored, alertHeldBlock, alertRefused, AlertLate, AlertFile, AlertReportMismatch,
			AlertCaseCheck}, kindFull).Scan(&yes)
	if err != nil {
		return false, fmt.Errorf("auditor: may the hold end: %w", err)
	}
	if !yes {
		return false, nil
	}
	err = a.restored(ctx, q, h)
	if errors.Is(err, ErrRefused) {
		return false, nil
	}
	return err == nil, err
}
