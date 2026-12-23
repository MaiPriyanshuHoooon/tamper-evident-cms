package auditor

// The main server notes that a record waits more than 5 minutes for its receipt and can tell nobody but its own
// log. The entry reaches this server with the audit log, and here it is an alert (FR-AUD-06).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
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
	var last int64
	err = tx.QueryRowContext(ctx, `SELECT (detail::jsonb -> 0 ->> 'block')::bigint FROM public.alerts WHERE kind = $1
		ORDER BY alert_no DESC LIMIT 1`, AlertReceiptOverdue).Scan(&last)
	first := errors.Is(err, sql.ErrNoRows)
	if err != nil && !first {
		return "", fmt.Errorf("read the last overdue alert: %w", err)
	}
	var quiet bool
	// The times of the block itself: when the main server saved it and when it arrived here.
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.held_blocks WHERE n = $2)
		OR NOT $3 AND NOT EXISTS (SELECT 1 FROM public.blocks WHERE n > $1 AND n < $2
			AND received_at - (convert_from(envelope, 'UTF8')::jsonb ->> 'saved_at')::timestamptz <= interval '5 minutes')`,
		last, n, first).Scan(&quiet); err != nil {
		return "", fmt.Errorf("read the records since that alert: %w", err)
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
