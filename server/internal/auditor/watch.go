package auditor

// The alerts of the checks, the watch on a missing comparison (FR-AUD-10) and the loop of cms-auditor.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"
)

const (
	// AlertMismatch is a difference found by a check.
	AlertMismatch = "mismatch"
	// AlertNoComparison is no finished comparison for 60 seconds.
	AlertNoComparison = "no_comparison"
	// AlertNoFullCheck is no finished full check for three hours.
	AlertNoFullCheck = "no_full_check"

	compareEvery = 30 * time.Second
	overdueAfter = 60 * time.Second
	fullEvery    = time.Hour
	// Three hours: two hourly runs in a row have not finished, each given up after fullLimit.
	fullOverdueAfter = 3 * time.Hour

	// A run that hangs, on a locked table for example, is given up so that the next can start.
	compareLimit = 5 * time.Minute
	fullLimit    = 30 * time.Minute
)

// Alert is one stored alert.
type Alert struct {
	No          int64
	Time        time.Time
	Kind        string
	Differences []Difference
	Lines       []LogLine // kind command: the lines of its database session
	Reason      string    // kind log: what is wrong
}

// Alerts returns the alerts, the oldest first.
func (a *Auditor) Alerts(ctx context.Context) ([]Alert, error) {
	return a.readAlerts(ctx, `ORDER BY alert_no`)
}

// readAlerts reads the alerts that tail selects, in the order it gives.
func (a *Auditor) readAlerts(ctx context.Context, tail string, args ...any) ([]Alert, error) {
	var out []Alert
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var v Alert
		var detail string
		var reason sql.NullString
		if err := rows.Scan(&v.No, &v.Time, &v.Kind, &detail, &reason); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(detail), &v.Differences); err != nil {
			return err
		}
		v.Time, v.Reason = v.Time.UTC(), reason.String
		out = append(out, v)
		return nil
	}, `SELECT alert_no, time, kind, detail, reason FROM public.alerts `+tail, args...)
	if err == nil {
		err = a.alertLines(ctx, out)
	}
	if err != nil {
		return nil, fmt.Errorf("auditor: read alerts: %w", err)
	}
	return out, nil
}

// quickSees tells whether the quick comparison would find these differences again. It does not look at the
// Auditor's own copy, nor at signatures, nor at the list of erased files.
func quickSees(diffs []Difference) bool {
	return !slices.ContainsFunc(diffs, func(d Difference) bool {
		return d.Table == tableCopy || d.Table == tableAuditLog || d.Table == tableAlerts || d.Table == tableErased || d.Field == fieldSignature
	})
}

// record stores a finished check and, for a difference not yet alerted, its alert. fresh is true when it raised
// one. tx holds lockRows. An overtaken check raises its alerts and holds but is not written down as made: rows are
// read by their number as "made since", and this one read the main server before what was found meanwhile.
//
// One incident has one alert: the same differences raise no second one until a check that could have seen them
// has matched. A changed list of differences is a new one.
func (a *Auditor) record(ctx context.Context, tx *sql.Tx, kind string, blocks, newest int64, rootMain, rootAuditor []byte,
	diffs []Difference, overtaken bool, loss int64) (fresh bool, err error) {
	result := "match"
	var alert sql.NullInt64
	if len(diffs) > 0 {
		result = "mismatch"
	}
	// What can never be put right has alerts of its own, one for each record (lasting). Only one of a record that
	// cannot be worked out holds anything: the whole ledger, once (D-62, M6 A1).
	var restOf []Difference
	for _, what := range []string{whatWithdrawn, whatUnworkable} {
		var those []Difference
		for _, d := range diffs {
			if d.What == what {
				those = append(those, d)
			}
		}
		if len(those) == 0 {
			continue
		}
		no, stored, err := a.recordLasting(ctx, tx, what, those)
		if err != nil {
			return false, fmt.Errorf("store the alert: %w", err)
		}
		alert, fresh = no, fresh || stored
		if stored && what == whatUnworkable {
			if err := a.place(ctx, tx, those, no.Int64, newest); err != nil {
				return false, err
			}
		}
	}
	for _, d := range diffs {
		if !forGood(d) {
			restOf = append(restOf, d)
		}
	}
	diffs = restOf
	if len(diffs) > 0 {
		// Before the holds of this finding are placed: they are of what it says (lossend.go).
		if loss == 0 {
			if err := a.spoilLosses(ctx, tx); err != nil {
				return false, err
			}
		}
		before, err := readHolds(ctx, tx)
		if err != nil {
			return false, err
		}
		detail, err := json.Marshal(diffs)
		if err != nil {
			return false, err
		}
		err = tx.QueryRowContext(ctx, `SELECT alert_no FROM public.alerts WHERE kind = $1 AND detail = $2 AND after_check >=
			(SELECT coalesce(max(id), 0) FROM public.checks WHERE `+matched+` AND (kind = 'full' OR $3))
			ORDER BY alert_no DESC LIMIT 1`, AlertMismatch, string(detail), quickSees(diffs)).Scan(&alert)
		if errors.Is(err, sql.ErrNoRows) {
			fresh = true
			err = tx.QueryRowContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
				VALUES ($1, $2, $3, (SELECT coalesce(max(id), 0) FROM public.checks)) RETURNING alert_no`,
				a.now().UTC(), AlertMismatch, string(detail)).Scan(&alert)
		}
		if err != nil {
			return false, fmt.Errorf("store the alert: %w", err)
		}
		// The hold is part of the finding: it stands when the check returns (FR-ALR-01).
		if err := a.place(ctx, tx, diffs, alert.Int64, newest); err != nil {
			return false, err
		}
		if loss > 0 {
			if err := a.noteLosses(ctx, tx, before, loss); err != nil {
				return false, err
			}
		}
	}
	if overtaken {
		return fresh, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.checks (time, kind, blocks, alg, root_main, root_auditor, result, alert_no)
		VALUES ($1, $2, $3, 'SHA-256', $4, $5, $6, $7)`, a.now().UTC(), kind, blocks, rootMain, rootAuditor, result, alert); err != nil {
		return false, fmt.Errorf("store the check: %w", err)
	}
	return fresh, nil
}

// forGood tells whether a difference is one that can never be put right: it stops no release.
func forGood(d Difference) bool { return d.What == whatWithdrawn || d.What == whatUnworkable }

// matched is the condition on a row of checks that found nothing to put right: a match, or a mismatch of nothing
// but what can never match again (forGood).
//
// Such an alert is told by its text, not by reading it as jsonb, which fails on a text with a NUL. The quotes
// inside a value are escaped in the stored JSON, so only a field "what" can read like this.
const matched = `(result = 'match' OR alert_no IN (SELECT alert_no FROM public.alerts
	WHERE kind = 'mismatch' AND (position('"what":"` + whatWithdrawn + `"' IN detail) > 0
		OR position('"what":"` + whatUnworkable + `"' IN detail) > 0)))`

// recordLasting stores the alert that names the records of this sort (what) that no earlier alert names, and gives
// its number; when there is no such record, the number of the last alert of this sort.
func (a *Auditor) recordLasting(ctx context.Context, tx *sql.Tx, what string, diffs []Difference) (alert sql.NullInt64,
	fresh bool, err error) {
	named := map[int64]bool{}
	err = each(ctx, tx, func(rows *sql.Rows) error {
		var detail string
		var earlier []Difference
		if err := rows.Scan(&alert, &detail); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(detail), &earlier); err != nil {
			return err
		}
		for _, d := range earlier {
			named[d.Block] = true
		}
		return nil
	}, `SELECT alert_no, detail FROM public.alerts WHERE kind = $1 AND position($2 IN detail) > 0 ORDER BY alert_no`,
		AlertMismatch, `"what":"`+what+`"`)
	if err != nil {
		return alert, false, err
	}
	diffs = slices.DeleteFunc(diffs, func(d Difference) bool { return named[d.Block] })
	if len(diffs) == 0 {
		return alert, false, nil
	}
	detail, err := json.Marshal(diffs)
	if err != nil {
		return alert, false, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
		VALUES ($1, $2, $3, (SELECT coalesce(max(id), 0) FROM public.checks)) RETURNING alert_no`,
		a.now().UTC(), AlertMismatch, string(detail)).Scan(&alert)
	return alert, err == nil, err
}

// CheckOverdue raises the alert when no comparison has finished for more than 60 seconds. It waits for no check.
func (a *Auditor) CheckOverdue(ctx context.Context) error {
	_, err := a.overdue(ctx)
	return err
}

// overdue is CheckOverdue; raised is true when it stored a new alert.
func (a *Auditor) overdue(ctx context.Context) (raised bool, err error) {
	if err := a.EndWindows(ctx); err != nil {
		return false, err
	}
	if _, open, err := a.openWindow(ctx); err != nil || open {
		return false, err
	}
	var id int64
	since := a.started
	err = a.conn.QueryRowContext(ctx, `SELECT id, time FROM public.checks WHERE kind = 'quick' ORDER BY id DESC LIMIT 1`).Scan(&id, &since)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("auditor: read the last comparison: %w", err)
	}
	ended, err := a.lastWindowEnd(ctx)
	if err != nil {
		return false, err
	}
	if ended.After(since) {
		since = ended
	}
	now := a.now()
	if now.Sub(since) <= overdueAfter {
		return false, nil
	}
	// One alert for one silence: none yet since the last comparison, nor since the end of the last window. The alert names that comparison, not the
	// newest check now stored: one that has finished since it was read would hide the next silence.
	res, err := a.conn.ExecContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
		SELECT $1::timestamptz, $2::text, '[]', $3::bigint
		WHERE NOT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $2::text AND after_check >= $3::bigint
			AND time >= $4::timestamptz)`,
		now.UTC(), AlertNoComparison, id, ended)
	if err != nil {
		return false, fmt.Errorf("auditor: store the alert: %w", err)
	}
	stored, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("auditor: store the alert: %w", err)
	}
	if stored > 0 {
		log.Printf("cms-auditor: alert: no comparison with the main server has finished for more than %s", overdueAfter)
	}
	return stored > 0, nil
}

// fullOverdue raises the alert when no full check has finished for three hours. A log or a ledger made so large
// that the check is always given up would otherwise stop it without a word.
//
// limit: the three hours count from the start of cms-auditor when that is later, so that a start does not alert. A
// server that is restarted more often than that is not caught here.
//
// Inside a maintenance window no full check is written down, and the three hours count from its end.
func (a *Auditor) fullOverdue(ctx context.Context) error {
	if _, open, err := a.openWindow(ctx); err != nil || open {
		return err
	}
	var id int64
	since := a.started
	var last time.Time
	err := a.conn.QueryRowContext(ctx, `SELECT id, time FROM public.checks WHERE kind = 'full' ORDER BY id DESC LIMIT 1`).Scan(&id, &last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("auditor: read the last full check: %w", err)
	}
	ended, err := a.lastWindowEnd(ctx)
	if err != nil {
		return err
	}
	for _, t := range []time.Time{last, ended} {
		if t.After(since) {
			since = t
		}
	}
	now := a.now()
	if now.Sub(since) <= fullOverdueAfter {
		return nil
	}
	// One alert for one silence, as for a comparison.
	res, err := a.conn.ExecContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
		SELECT $1::timestamptz, $2::text, '[]', $3::bigint
		WHERE NOT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $2::text AND after_check >= $3::bigint
			AND time >= $4::timestamptz)`,
		now.UTC(), AlertNoFullCheck, id, ended)
	if err != nil {
		return fmt.Errorf("auditor: store the alert: %w", err)
	}
	stored, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("auditor: store the alert: %w", err)
	}
	if stored > 0 {
		log.Printf("cms-auditor: alert: no full check has finished for more than %s", fullOverdueAfter)
	}
	return nil
}

// askFullCheck makes Watch run a full check as soon as none is running.
func (a *Auditor) askFullCheck() {
	select {
	case a.fullAsked <- struct{}{}:
	default: // one is already asked for and not yet started
	}
}

// Watch runs the checks until ctx ends. On each tick, by the Auditor's clock: a comparison starts when 30 seconds
// have passed since the last start and none is running; the full check starts at the first tick, then each hour,
// when an alert is raised, and when one is asked for; a wish that comes while it runs gets one more run after
// it. The watch on a missing comparison runs every time, also while a run hangs.
// With LogRules set, a probe of the command log goes with every comparison, and the log is watched every time.
func (a *Auditor) Watch(ctx context.Context, main *sql.DB, tick <-chan time.Time) {
	var (
		lastStart, lastFull            time.Time
		comparing, checking, fullAsked bool
		lastProbe                      time.Time
		probing                        bool
		probed                         = make(chan struct{}, 1)
		lastFiles                      time.Time
		filing                         bool
		filed                          = make(chan struct{}, 1)
		compared                       = make(chan bool, 1) // true: a new difference
		checked                        = make(chan struct{}, 1)
		verifying                      sync.WaitGroup // the check of one case that the pages asked for
	)
	// The runs end with ctx; wait for them.
	defer func() {
		verifying.Wait()
		if comparing {
			<-compared
		}
		if checking {
			<-checked
		}
		if probing {
			<-probed
		}
		if filing {
			<-filed
		}
	}()
	// A restart does not start a second run of the same night.
	if a.FilesDir != "" {
		var last sql.NullTime
		if err := a.conn.QueryRowContext(ctx, `SELECT max(time) FROM public.file_runs`).Scan(&last); err != nil && ctx.Err() == nil {
			log.Printf("cms-auditor: the last check of the stored files is not known: %v", err)
		}
		lastFiles = last.Time
	}
	startFull := func(now time.Time) {
		checking, fullAsked, lastFull = true, false, now
		go func() {
			defer func() { checked <- struct{}{} }()
			run, cancel := context.WithTimeout(ctx, fullLimit)
			defer cancel()
			res, err := a.Check(run, main)
			switch {
			case ctx.Err() != nil:
			case err != nil:
				log.Printf("cms-auditor: the full check did not finish: %v", err)
			case len(res.Differences) > 0:
				log.Printf("cms-auditor: the full check found %d differences; see the alerts", len(res.Differences))
			}
		}()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case fresh := <-compared:
			comparing, fullAsked = false, fullAsked || fresh
		case <-checked:
			checking = false
		case <-probed:
			probing = false
		case <-a.fullAsked:
			fullAsked = true
		case <-a.verifyAsked:
			verifying.Go(func() { a.runVerification(ctx, main) })
		case <-filed:
			filing = false
		case <-tick:
			now := a.now()
			if !comparing && now.Sub(lastStart) >= compareEvery {
				comparing, lastStart = true, now
				go func() {
					fresh := false
					defer func() { compared <- fresh }()
					run, cancel := context.WithTimeout(ctx, compareLimit)
					defer cancel()
					var err error
					if _, fresh, err = a.quick(run, main); err != nil && ctx.Err() == nil {
						log.Printf("cms-auditor: the comparison did not finish: %v", err)
					} else if fresh {
						log.Print("cms-auditor: alert: the main server differs from the Auditor's copy")
					}
				}()
			}
			if err := a.CheckMonthly(ctx); err != nil && ctx.Err() == nil {
				log.Printf("cms-auditor: %v", err)
			}
			if err := a.CheckUnsaved(ctx); err != nil && ctx.Err() == nil {
				log.Printf("cms-auditor: %v", err)
			}
			raised, err := a.overdue(ctx)
			if err != nil && ctx.Err() == nil {
				log.Printf("cms-auditor: %v", err)
			}
			fullAsked = fullAsked || raised
			if err := a.fullOverdue(ctx); err != nil && ctx.Err() == nil {
				log.Printf("cms-auditor: %v", err)
			}
			if a.LogRules.AuditorAddress != "" {
				if !probing && now.Sub(lastProbe) >= compareEvery {
					probing, lastProbe = true, now
					go func() {
						defer func() { probed <- struct{}{} }()
						run, cancel := context.WithTimeout(ctx, compareEvery)
						defer cancel()
						if err := a.Probe(run, main); err != nil && ctx.Err() == nil {
							log.Printf("cms-auditor: %v", err)
						}
					}()
				}
				if err := a.CheckLog(ctx); err != nil && ctx.Err() == nil {
					log.Printf("cms-auditor: %v", err)
				}
			}
			if a.ExpectGateway {
				if err := a.CheckGateway(ctx); err != nil && ctx.Err() == nil {
					log.Printf("cms-auditor: %v", err)
				}
			}
			if a.FilesDir != "" {
				if err := a.filesOverdue(ctx); err != nil && ctx.Err() == nil {
					log.Printf("cms-auditor: %v", err)
				}
			}
			if a.FilesDir != "" && !filing && fileRunDue(now, lastFiles) {
				filing, lastFiles = true, now
				go func() {
					defer func() { filed <- struct{}{} }()
					err := within(ctx, fileRunLimit, hungGrace, func(run context.Context) error {
						_, err := a.CheckFiles(run, a.FilesDir)
						return err
					})
					if err != nil && ctx.Err() == nil {
						log.Printf("cms-auditor: %v", err)
					}
				}()
			}
			if now.Sub(lastFull) >= fullEvery {
				fullAsked = true
			}
		}
		if fullAsked && !checking {
			startFull(a.now())
		}
	}
}
