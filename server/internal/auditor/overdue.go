package auditor

// The main server notes that a record waits more than 5 minutes for its receipt and can tell nobody but its own
// log. The entry reaches this server with the audit log, and here it is an alert (FR-AUD-06).

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// AlertReceiptOverdue is the kind of the alert for records that waited too long for their receipts.
const AlertReceiptOverdue = "receipt_overdue"

// overdueAlert raises the alert for the entry of record n, one alert for one outage: none while no record after
// the one last alerted, and before this one, has arrived within the time. A record kept during a hold waits for
// the release, and has its own alert. It gives the reason of the alert it raised, or "".
func (a *Auditor) overdueAlert(ctx context.Context, tx *sql.Tx, target string) (string, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(target, "block "), 10, 64)
	if err != nil {
		return "", nil // not of the form that the main server writes; the entry is in the audit log
	}
	var newest int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM public.blocks`).Scan(&newest); err != nil {
		return "", err
	}
	if n > newest+maxAhead {
		// Taken as the last one alerted, such a number would keep every later alert back (M6 A8).
		return a.farAhead(ctx, tx)
	}
	last, first, err := lastOverdue(ctx, tx)
	if err != nil {
		return "", err
	}
	var quiet bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.held_blocks WHERE n = $1)`, n).Scan(&quiet); err != nil {
		return "", fmt.Errorf("read the held records: %w", err)
	}
	if !quiet && !first {
		ended, err := arrivedInTime(ctx, tx, last, n)
		if err != nil {
			return "", fmt.Errorf("read the records since that alert: %w", err)
		}
		quiet = !ended
	}
	if quiet {
		return "", nil
	}
	reason := fmt.Sprintf("record %d of the main server waited more than 5 minutes for the Auditor's receipt; "+
		"the records that follow may have waited too", n)
	_, err = a.raise(ctx, tx, AlertReceiptOverdue, []Difference{{Table: tableBlocks, Block: n, What: whatMissing,
		Field: "receipt"}}, reason)
	return reason, err
}

// maxAhead is how far above the newest record here the number of a late record may be: the records that the main
// server saved while the Auditor did not receive them.
//
// limit: after an outage in which more records than this were saved, they raise the alert of a false number
// instead.
const maxAhead = 10_000

// farAhead raises the alert of a number that is no record's, once.
func (a *Auditor) farAhead(ctx context.Context, tx *sql.Tx) (string, error) {
	const reason = "an entry of the audit log names a record far above the newest record of the Auditor as late: " +
		"the number is not believed, see the audit log"
	var raised bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $1 AND reason = $2)`,
		AlertAuditLog, reason).Scan(&raised); err != nil || raised {
		return "", err
	}
	_, err := a.raise(ctx, tx, AlertAuditLog, nil, reason)
	return reason, err
}

// lastOverdue gives the record of the newest alert about a late record; first is true when there is none. The
// detail is read here, not as jsonb: the database cannot read every text that an alert can hold.
func lastOverdue(ctx context.Context, tx *sql.Tx) (block int64, first bool, err error) {
	var detail string
	err = tx.QueryRowContext(ctx, `SELECT detail FROM public.alerts WHERE kind = $1 ORDER BY alert_no DESC LIMIT 1`,
		AlertReceiptOverdue).Scan(&detail)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, true, nil
	}
	var diffs []Difference
	if err == nil {
		err = json.Unmarshal([]byte(detail), &diffs)
	}
	if err != nil || len(diffs) == 0 {
		return 0, false, fmt.Errorf("read the last overdue alert: %w", cmp.Or(err, errors.New("it names no record")))
	}
	return diffs[0].Block, false, nil
}

var errFound = errors.New("found")

// arrivedInTime tells whether a record above after and below before arrived within 5 minutes of its saving, by the
// times of the record itself: when the main server saved it and when it arrived here. The record is read here: a
// text in it need not be one that the database can read.
func arrivedInTime(ctx context.Context, tx *sql.Tx, after, before int64) (bool, error) {
	err := each(ctx, tx, func(rows *sql.Rows) error {
		var envelope []byte
		var received time.Time
		if err := rows.Scan(&envelope, &received); err != nil {
			return err
		}
		e, err := ledger.ParseEnvelope(envelope)
		if err != nil {
			log.Printf("cms-auditor: a stored record cannot be read: %v", err)
			return nil
		}
		if received.Sub(e.SavedAt) <= 5*time.Minute {
			return errFound
		}
		return nil
	}, `SELECT envelope, received_at FROM public.blocks WHERE n > $1 AND n < $2 ORDER BY n DESC`, after, before)
	if errors.Is(err, errFound) {
		return true, nil
	}
	return false, err
}
