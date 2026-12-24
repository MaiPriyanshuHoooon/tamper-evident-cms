package auditor

// The monthly comparison of the server clock with Indian Standard Time (FR-AUD-08, ADR-008, ADR-041). The network
// has no way out (NFR-OPS-01), so a person reads the time at a source and writes it down on the Auditor's pages.
// The record counts once that Auditor has signed it, and becomes a ledger block like the other texts made here.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	actionClockCompared = "clock.compared"
	maxClockSource      = 200 // characters
	// comparisonDays are the days of a month on which the pages only remind of the month before.
	comparisonDays = 7
	monthFormat    = "2006-01"
)

// ClockReading is one comparison: where the time was read, the time read there, and the time of the Auditor server
// at that moment.
type ClockReading struct {
	Source             string
	ReadAt, ServerTime time.Time
}

// ClockRecord is a signed comparison. Difference is the server's time minus the time read.
type ClockRecord struct {
	Month, Source, By        string
	ReadAt, ServerTime, Time time.Time
	Difference               time.Duration
}

// PrepareClockRecord stores what the Auditor by read and returns the text to sign.
func (a *Auditor) PrepareClockRecord(ctx context.Context, r ClockReading, by string) ([]byte, error) {
	u, err := a.officer(ctx, a.conn, by, auth.Auditor)
	if err != nil {
		return nil, err
	}
	r.Source = strings.TrimSpace(r.Source)
	r.ReadAt, r.ServerTime = r.ReadAt.UTC().Truncate(time.Second), r.ServerTime.UTC().Truncate(time.Second)
	now := a.now().UTC()
	switch {
	case r.Source == "" || len([]rune(r.Source)) > maxClockSource || clean(r.Source, maxClockSource) != r.Source:
		return nil, refusedf("say where the time was read, in at most %d characters", maxClockSource)
	case r.ReadAt.IsZero() || r.ServerTime.IsZero():
		return nil, refusedf("give the time read and the time of the server at that moment")
	case r.ServerTime.After(now) || now.Sub(r.ServerTime) > time.Hour:
		return nil, refusedf("the time of the server must be of the last hour")
	}
	// In the first week a record makes up for the month before; later it is of its own month.
	month, err := a.MissingComparison(ctx)
	if err != nil {
		return nil, err
	}
	if month == "" {
		month = now.In(india).Format(monthFormat)
	}
	difference := r.ServerTime.Sub(r.ReadAt)
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("auditor: prepare a clock record: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO public.clock_records
			(month, source, read_at, server_time, difference_ms, written_by, time)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		month, r.Source, r.ReadAt, r.ServerTime, difference.Milliseconds(), by, now).Scan(&id); err != nil {
		return nil, fmt.Errorf("auditor: prepare a clock record: %w", err)
	}
	_, content, err := a.prepare(ctx, tx, subject{clock: id}, actionClockCompared, string(u.UserID), string(u.Role),
		map[string]any{"month": month, "source": r.Source, "read_at": r.ReadAt.Format(time.RFC3339),
			"server_time": r.ServerTime.Format(time.RFC3339), "difference_seconds": int64(difference / time.Second)})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("auditor: prepare a clock record: %w", err)
	}
	return content, nil
}

// signClockRecord is Sign for a comparison: the Auditor alone, within an hour of the writing. A difference above
// the limit raises the alert of the clock with the signature.
func (a *Auditor) signClockRecord(ctx context.Context, p prepared, s ledger.Signature) error {
	var ms int64
	var source, month string
	var written time.Time
	if err := a.conn.QueryRowContext(ctx, `SELECT difference_ms, source, month, time FROM public.clock_records WHERE id = $1`,
		p.clock).Scan(&ms, &source, &month, &written); err != nil {
		return fmt.Errorf("auditor: sign a clock record: %w", err)
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auditor: sign a clock record: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	// One signature at a time, so that of two records of one month before only one counts.
	if err := lock(ctx, tx, lockClock); err != nil {
		return err
	}
	may := func() error {
		now := a.now()
		if now.Sub(written) > time.Hour {
			return refusedf("this text was written more than an hour ago; write the comparison again")
		}
		// The month of now may be compared as often as wanted; a month before is made up for once.
		if month == now.In(india).Format(monthFormat) {
			return nil
		}
		var there bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.clock_records r WHERE r.month = $1 AND `+
			signedComparison+`)`, month).Scan(&there); err != nil {
			return fmt.Errorf("auditor: read the clock records: %w", err)
		}
		if there {
			return refusedf("the month %s already has its record; write the comparison again", month)
		}
		return nil
	}
	if err := a.takeSignature(ctx, tx, p, p, s, may); err != nil {
		return err
	}
	reason := ""
	if d := (time.Duration(ms) * time.Millisecond).Abs(); d > clockLimit {
		reason = fmt.Sprintf("the clock of the Auditor server differed by %d seconds from %s (more than %s)",
			int64(d/time.Second), source, clockLimit)
		if _, err := a.raise(ctx, tx, AlertClock, nil, reason); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: sign a clock record: %w", err)
	}
	if reason != "" {
		log.Printf("cms-auditor: alert: %s", reason)
		a.askFullCheck()
	}
	return nil
}

// signedComparison is true for the records r that have their signature.
const signedComparison = `EXISTS (SELECT 1 FROM public.prepared p JOIN public.prepared_signatures s ON s.prepared = p.id
	WHERE p.clock_record = r.id)`

// firstOfMonth is the start of the month of t in India.
func firstOfMonth(t time.Time) time.Time {
	t = t.In(india)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, india)
}

// MissingComparison is the month before, from the 1st to the 7th, when this server held records before this month
// began and no signed comparison counts for the month before; "" otherwise. It is the reminder of the pages.
func (a *Auditor) MissingComparison(ctx context.Context) (string, error) {
	now := a.now().In(india)
	if now.Day() > comparisonDays {
		return "", nil
	}
	first := firstOfMonth(now)
	month := first.AddDate(0, -1, 0).Format(monthFormat)
	var missing bool
	if err := a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.blocks WHERE received_at < $1)
			AND NOT EXISTS (SELECT 1 FROM public.clock_records r WHERE r.month = $2 AND `+signedComparison+`)`,
		first, month).Scan(&missing); err != nil {
		return "", fmt.Errorf("auditor: read the clock records: %w", err)
	}
	if !missing {
		month = ""
	}
	return month, nil
}

// notCompared begins the reason of the alert of months without a comparison; their names follow.
const notCompared = "the server clock was not compared with Indian Standard Time for "

// CheckMonthly raises an alert for the months without a comparison, from the month of the first record on. A
// month before counts from the 8th. One alert names every such month that no earlier alert names.
func (a *Auditor) CheckMonthly(ctx context.Context) error {
	var received time.Time
	err := a.conn.QueryRowContext(ctx, `SELECT received_at FROM public.blocks ORDER BY n LIMIT 1`).Scan(&received)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("auditor: check the monthly comparison: %w", err)
	}
	now := a.now().In(india)
	end := firstOfMonth(now) // the months before end are due
	if now.Day() <= comparisonDays {
		end = end.AddDate(0, -1, 0)
	}
	from := firstOfMonth(received)
	if !from.Before(end) {
		return nil
	}
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: check the monthly comparison: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockClock); err != nil {
		return err
	}
	// The months that have their record, and the reasons of the alerts that already name months.
	var done []string
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var v string
		err := rows.Scan(&v)
		done = append(done, v)
		return err
	}, `SELECT r.month FROM public.clock_records r WHERE `+signedComparison+`
		UNION ALL SELECT reason FROM public.alerts WHERE kind = $1 AND starts_with(reason, $2)`,
		AlertClock, notCompared); err != nil {
		return fmt.Errorf("auditor: check the monthly comparison: %w", err)
	}
	said := strings.Join(done, "\n")
	var missing []string
	for m := from; m.Before(end); m = m.AddDate(0, 1, 0) {
		name := m.Format("January 2006")
		if !strings.Contains(said, m.Format(monthFormat)) && !strings.Contains(said, name) {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	reason := notCompared + strings.Join(missing, ", ")
	if _, err := a.raise(ctx, tx, AlertClock, nil, reason); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: check the monthly comparison: %w", err)
	}
	log.Printf("cms-auditor: alert: %s", reason)
	a.askFullCheck()
	return nil
}

// ClockRecords returns the signed comparisons, the newest first.
func (a *Auditor) ClockRecords(ctx context.Context) ([]ClockRecord, error) {
	out := []ClockRecord{}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var v ClockRecord
		var ms int64
		if err := rows.Scan(&v.Month, &v.Source, &v.ReadAt, &v.ServerTime, &ms, &v.By, &v.Time); err != nil {
			return err
		}
		v.ReadAt, v.ServerTime, v.Time = v.ReadAt.UTC(), v.ServerTime.UTC(), v.Time.UTC()
		v.Difference = time.Duration(ms) * time.Millisecond
		out = append(out, v)
		return nil
	}, `SELECT r.month, r.source, r.read_at, r.server_time, r.difference_ms, r.written_by, r.time
		FROM public.clock_records r WHERE `+signedComparison+` ORDER BY r.id DESC LIMIT $1`, listed)
	if err != nil {
		return nil, fmt.Errorf("auditor: read the clock records: %w", err)
	}
	return out, nil
}

// ---- the pages

type clockRecordView struct {
	Month        string    `json:"month"`
	Source       string    `json:"source"`
	ReadAt       time.Time `json:"read_at"`
	ServerTime   time.Time `json:"server_time"`
	DifferenceMS int64     `json:"difference_ms"`
	By           string    `json:"by"`
	Time         time.Time `json:"time"`
}

func (a *Auditor) pageClockRecords(r *http.Request) (any, error) {
	missing, err := a.MissingComparison(r.Context())
	if err != nil {
		return nil, err
	}
	records, err := a.ClockRecords(r.Context())
	if err != nil {
		return nil, err
	}
	out := make([]clockRecordView, len(records))
	for i, v := range records {
		out[i] = clockRecordView{v.Month, v.Source, v.ReadAt, v.ServerTime, v.Difference.Milliseconds(), v.By, v.Time}
	}
	// now is what the page puts down as the time of the server at the moment of reading.
	return map[string]any{"missing": missing, "records": out, "now": a.now().UTC().Truncate(time.Second)}, nil
}

func (a *Auditor) postClockRecord(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		Source     string    `json:"source"`
		ReadAt     time.Time `json:"read_at"`
		ServerTime time.Time `json:"server_time"`
	}
	if !readBody(w, r, &f) {
		return
	}
	content, err := a.PrepareClockRecord(r.Context(), ClockReading{f.Source, f.ReadAt, f.ServerTime}, sess.UserID)
	if err != nil {
		answerError(w, err)
		return
	}
	answer(w, map[string]any{"content": content})
}

func (a *Auditor) signClockPage(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	a.signPrepared(w, r, sess, func(p prepared) error {
		if p.action != actionClockCompared {
			return refusedf("this content is not of a clock comparison")
		}
		return nil
	})
}
