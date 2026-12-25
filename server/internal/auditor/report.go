package auditor

// The report of a chosen period (F6.20). Every figure is counted from what this server stores; nothing is worked
// out anew about the records themselves. The report is not signed.
//
// limit: a period is at most maxReportDays, and each part is read with its own queries, so the figures are not of
// one instant. A year of comparisons is about a million rows, read twice. Upgrade path: an index on (kind, time)
// of checks.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	maxReportDays = 366
	// limit: the report lists at most this many gaps of a kind and this many holds; the counts are of all.
	reportListed = 200
	// reportLimit is within the time the pages have to answer.
	reportLimit = 25 * time.Second
	// fileWindow is the period within which every file is read (FR-AUD-07).
	fileWindow = 30 * 24 * time.Hour
)

type reportGap struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

type reportChecks struct {
	Kind       string      `json:"kind"`
	Run        int         `json:"run"`
	Matched    int         `json:"matched"`
	Mismatched int         `json:"mismatched"`
	First      *time.Time  `json:"first"`
	Last       *time.Time  `json:"last"`
	GapOver    int         `json:"gap_over_seconds"` // a longer time without a check is a gap
	GapCount   int         `json:"gap_count"`
	Gaps       []reportGap `json:"gaps"`
}

type reportCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type reportHold struct {
	Alert    int64      `json:"alert"`
	CaseRef  string     `json:"case_ref"` // "" is the whole ledger
	Since    time.Time  `json:"since"`
	Released *time.Time `json:"released"`
	// Ended is when the hold ended by itself (D-74); it is no release, and Released stays nil until both signed.
	Ended   *time.Time `json:"ended,omitempty"`
	Signers []string   `json:"signers"` // of the release
}

type reportIncident struct {
	Alert       int64  `json:"alert"`
	Cause       string `json:"cause"` // "" when no record is written
	Restoration string `json:"restoration"`
}

type reportMonth struct {
	Month   string            `json:"month"`
	Ended   bool              `json:"ended"` // the month is over
	Records []clockRecordView `json:"records"`
}

type reportFileResult struct {
	Second bool   `json:"second"`
	Result string `json:"result"`
	Count  int    `json:"count"`
}

type reportFiles struct {
	RunsFinished int                `json:"runs_finished"`
	RunsCut      int                `json:"runs_cut"`
	StoreUnread  int                `json:"store_unread"` // times a store could not be read
	Results      []reportFileResult `json:"results"`
	// The coverage of the 30 days up to Until: of the Named files, Read were read. Erased are not looked for.
	Until  time.Time `json:"until"`
	Named  int       `json:"named"`
	Read   int       `json:"read"`
	Erased int       `json:"erased"`
	// Unknown is set when the records could not say which files there are.
	Unknown bool `json:"unknown"`
}

type reportCheckpoint struct {
	No   int64     `json:"no"`
	Size int64     `json:"size"`
	Root string    `json:"root"`
	Time time.Time `json:"time"`
}

type report struct {
	From        string           `json:"from"`
	To          string           `json:"to"`
	Made        time.Time        `json:"made"`
	By          reportOfficer    `json:"by"`
	Version     string           `json:"version"`
	Checks      []reportChecks   `json:"checks"`
	CaseChecks  int              `json:"case_checks"`
	Alerts      []reportCount    `json:"alerts"`
	HoldCount   int              `json:"hold_count"`
	Holds       []reportHold     `json:"holds"`
	Incidents   []reportIncident `json:"incidents"`
	Clock       []reportMonth    `json:"clock"`
	Windows     []windowRecord   `json:"windows"`
	Files       reportFiles      `json:"files"`
	Checkpoints struct {
		Count int               `json:"count"`
		Last  *reportCheckpoint `json:"last"`
	} `json:"checkpoints"`
}

type reportOfficer struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
}

// programVersion is the revision the program was built from, as the Go build records it.
func programVersion() string {
	info, ok := debug.ReadBuildInfo()
	if ok {
		revision, changed := "", ""
		for _, s := range info.Settings {
			switch {
			case s.Key == "vcs.revision":
				revision = s.Value
			case s.Key == "vcs.modified" && s.Value == "true":
				changed = " with local changes"
			}
		}
		if revision != "" {
			return revision + changed
		}
	}
	return "not recorded in this build"
}

// reportPeriod reads the two days of the address: from the start of the first to the end of the last, in India,
// and never past now.
func reportPeriod(r *http.Request, now time.Time) (from, to string, start, end time.Time, err error) {
	bad := func(words string) (string, string, time.Time, time.Time, error) {
		return "", "", time.Time{}, time.Time{}, pageError{http.StatusBadRequest, "period", words}
	}
	from, to = r.URL.Query().Get("from"), r.URL.Query().Get("to")
	start, errFrom := time.ParseInLocation(time.DateOnly, from, india)
	last, errTo := time.ParseInLocation(time.DateOnly, to, india)
	if errFrom != nil || errTo != nil {
		return bad("Choose the first and the last day of the period.")
	}
	end = last.AddDate(0, 0, 1)
	switch {
	case last.Before(start):
		return bad("The last day is before the first day.")
	case end.After(start.AddDate(0, 0, maxReportDays)):
		return bad("A report is of at most one year. Choose a shorter period.")
	case !start.Before(now):
		return bad("The period has not begun.")
	}
	if end.After(now) {
		end = now.Add(time.Microsecond) // what is stored at this moment counts
	}
	return from, to, start.UTC(), end.UTC(), nil
}

func (a *Auditor) getReport(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ctx, cancel := context.WithTimeout(r.Context(), reportLimit)
	defer cancel()
	now := a.now().UTC().Truncate(time.Second)
	from, to, start, end, err := reportPeriod(r, a.now())
	if err != nil {
		answerError(w, err)
		return
	}
	auditlog.About(r.Context(), "from "+from+" to "+to)
	out := report{From: from, To: to, Made: now, By: reportOfficer{UserID: sess.UserID}, Version: programVersion()}
	if err := a.fill(ctx, &out, start, end); err != nil {
		answerError(w, err)
		return
	}
	answer(w, out)
}

func (a *Auditor) fill(ctx context.Context, out *report, start, end time.Time) error {
	u, _, err := a.userNow(ctx, a.conn, out.By.UserID)
	if err != nil {
		return err
	}
	out.By.Name = u.Name
	// The same limits as the alerts of a missing check.
	for _, k := range []struct {
		kind string
		over time.Duration
	}{{kindFull, fullOverdueAfter}, {kindQuick, overdueAfter}} {
		c, err := a.reportChecks(ctx, k.kind, k.over, start, end)
		if err != nil {
			return err
		}
		out.Checks = append(out.Checks, c)
	}
	if err := a.conn.QueryRowContext(ctx, `SELECT count(*) FROM public.audit_log
		WHERE main_no IS NULL AND starts_with(action, 'case.verified') AND time >= $1 AND time < $2`, start, end).
		Scan(&out.CaseChecks); err != nil {
		return err
	}
	out.Alerts = []reportCount{}
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var c reportCount
		err := rows.Scan(&c.Kind, &c.Count)
		out.Alerts = append(out.Alerts, c)
		return err
	}, `SELECT kind, count(*) FROM public.alerts WHERE time >= $1 AND time < $2 GROUP BY kind ORDER BY kind`,
		start, end); err != nil {
		return err
	}
	if err := a.reportHolds(ctx, out, start, end); err != nil {
		return err
	}
	if out.Clock, err = a.reportClock(ctx, start, end); err != nil {
		return err
	}
	if out.Windows, err = a.reportWindows(ctx, start, end); err != nil {
		return err
	}
	if out.Files, err = a.reportFiles(ctx, start, end); err != nil {
		return err
	}
	return a.reportCheckpoints(ctx, out, start, end)
}

// reportChecks counts the checks of one kind and finds the times longer than over without one, the start and the
// end of the period included.
func (a *Auditor) reportChecks(ctx context.Context, kind string, over time.Duration, start, end time.Time) (reportChecks, error) {
	c := reportChecks{Kind: kind, GapOver: int(over.Seconds()), Gaps: []reportGap{}}
	var first, last sql.NullTime
	if err := a.conn.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE result = 'match'), min(time), max(time)
		FROM public.checks WHERE kind = $1 AND time >= $2 AND time < $3`, kind, start, end).
		Scan(&c.Run, &c.Matched, &first, &last); err != nil {
		return c, err
	}
	c.Mismatched, c.First, c.Last = c.Run-c.Matched, nullTime(first), nullTime(last)
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var g reportGap
		err := rows.Scan(&g.From, &g.To, &c.GapCount)
		g.From, g.To = g.From.UTC(), g.To.UTC()
		c.Gaps = append(c.Gaps, g)
		return err
	}, `SELECT before, time, count(*) OVER () FROM (
			SELECT lag(time) OVER (ORDER BY time) AS before, time FROM (
				SELECT time FROM public.checks WHERE kind = $1 AND time >= $2 AND time < $3
				UNION ALL VALUES ($2::timestamptz), ($3::timestamptz)) t) g
		WHERE time - before > $4 * interval '1 second' ORDER BY before LIMIT $5`,
		kind, start, end, c.GapOver, reportListed)
	return c, err
}

// reportHolds lists the holds that stood at any time of the period, who signed each release, and the incident
// record of each.
func (a *Auditor) reportHolds(ctx context.Context, out *report, start, end time.Time) error {
	out.Holds, out.Incidents = []reportHold{}, []reportIncident{}
	var alerts []int64
	seen := map[int64]bool{}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		h := reportHold{Signers: []string{}}
		var released, ended sql.NullTime
		var envelope []byte
		if err := rows.Scan(&h.Alert, &h.CaseRef, &h.Since, &released, &ended, &envelope, &out.HoldCount); err != nil {
			return err
		}
		h.Since = h.Since.UTC()
		if ended.Valid && ended.Time.Before(end) {
			h.Ended = nullTime(ended)
		}
		// A release after the period had not happened within it.
		if released.Valid && released.Time.Before(end) {
			h.Released = nullTime(released)
			e, err := ledger.ParseEnvelope(envelope)
			if err != nil {
				return err
			}
			for _, s := range e.Signatures {
				h.Signers = append(h.Signers, s.By)
			}
		}
		out.Holds = append(out.Holds, h)
		if !seen[h.Alert] {
			seen[h.Alert] = true
			alerts = append(alerts, h.Alert)
		}
		return nil
	}, `SELECT h.alert_no, h.case_ref, h.since, r.time, d.time, b.envelope, count(*) OVER () FROM public.holds h
		LEFT JOIN public.releases r ON r.alert_no = h.alert_no AND r.case_ref = h.case_ref
		LEFT JOIN public.blocks b ON b.n = r.block
		LEFT JOIN public.hold_ends d ON d.alert_no = h.alert_no AND d.case_ref = h.case_ref
		WHERE h.since < $2 AND (r.time IS NULL OR r.time >= $1) ORDER BY h.alert_no, h.case_ref LIMIT $3`,
		start, end, reportListed)
	if err != nil {
		return err
	}
	for _, no := range alerts {
		record, _, err := a.newestRecord(ctx, a.conn, no)
		if err != nil {
			return err
		}
		out.Incidents = append(out.Incidents, reportIncident{no, record.Cause, record.Restoration})
	}
	return nil
}

// reportClock gives, for every month of the period, the signed comparisons that count for it.
func (a *Auditor) reportClock(ctx context.Context, start, end time.Time) ([]reportMonth, error) {
	months := []reportMonth{}
	at := map[string]int{}
	for m := firstOfMonth(start); m.Before(end); m = m.AddDate(0, 1, 0) {
		name := m.Format(monthFormat)
		at[name] = len(months)
		months = append(months, reportMonth{Month: name, Ended: !m.AddDate(0, 1, 0).After(a.now()), Records: []clockRecordView{}})
	}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var v clockRecordView
		if err := rows.Scan(&v.Month, &v.Source, &v.ReadAt, &v.ServerTime, &v.DifferenceMS, &v.By, &v.Time); err != nil {
			return err
		}
		v.ReadAt, v.ServerTime, v.Time = v.ReadAt.UTC(), v.ServerTime.UTC(), v.Time.UTC()
		if i, ok := at[v.Month]; ok {
			months[i].Records = append(months[i].Records, v)
		}
		return nil
	}, `SELECT r.month, r.source, r.read_at, r.server_time, r.difference_ms, r.written_by, r.time
		FROM public.clock_records r WHERE r.month >= $1 AND `+signedComparison+` ORDER BY r.id`,
		start.In(india).Format(monthFormat))
	return months, err
}

// reportWindows lists the agreed maintenance windows that fall in the period.
func (a *Auditor) reportWindows(ctx context.Context, start, end time.Time) ([]windowRecord, error) {
	all, err := a.Windows(ctx)
	if err != nil {
		return nil, err
	}
	out := []windowRecord{}
	for _, w := range all {
		if w.agreed() && w.From.Before(end) && w.Until.After(start) {
			out = append(out, recordOf(w))
		}
	}
	return out, nil
}

func (a *Auditor) reportFiles(ctx context.Context, start, end time.Time) (reportFiles, error) {
	f := reportFiles{Results: []reportFileResult{}, Until: end}
	if err := a.conn.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE state = $3), count(*) FILTER (WHERE state = $4)
		FROM public.file_runs WHERE time >= $1 AND time < $2`, start, end, runFinished, runCut).
		Scan(&f.RunsFinished, &f.RunsCut); err != nil {
		return f, err
	}
	if err := a.conn.QueryRowContext(ctx, `SELECT count(*) FROM public.file_checks
		WHERE sha256 IS NULL AND result <> $3 AND time >= $1 AND time < $2`, start, end, resultOK).
		Scan(&f.StoreUnread); err != nil {
		return f, err
	}
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var v reportFileResult
		err := rows.Scan(&v.Second, &v.Result, &v.Count)
		f.Results = append(f.Results, v)
		return err
	}, `SELECT second, result, count(*) FROM public.file_checks WHERE sha256 IS NOT NULL AND time >= $1 AND time < $2
		GROUP BY second, result ORDER BY second, result`, start, end); err != nil {
		return f, err
	}

	named, unread := a.namedFiles(ctx)
	if named == nil {
		return f, unread
	}
	f.Unknown = unread != nil
	// A file is read when its bytes were: a missing or unreadable one was not.
	read := map[string]bool{}
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var sha []byte
		err := rows.Scan(&sha)
		read[hex.EncodeToString(sha)] = true
		return err
	}, `SELECT DISTINCT sha256 FROM public.file_checks WHERE sha256 IS NOT NULL AND NOT second
		AND result IN ('ok', 'changed') AND time > $1 AND time <= $2`, end.Add(-fileWindow), end); err != nil {
		return f, err
	}
	for sha, file := range named {
		switch {
		case !file.since.Before(end):
		case file.erased:
			f.Erased++
		default:
			f.Named++
			if read[sha] {
				f.Read++
			}
		}
	}
	return f, nil
}

func (a *Auditor) reportCheckpoints(ctx context.Context, out *report, start, end time.Time) error {
	if err := a.conn.QueryRowContext(ctx, `SELECT count(*) FROM public.checkpoints WHERE time >= $1 AND time < $2`,
		start, end).Scan(&out.Checkpoints.Count); err != nil {
		return err
	}
	var last reportCheckpoint
	var root []byte
	err := a.conn.QueryRowContext(ctx, `SELECT id, size, root, time FROM public.checkpoints WHERE time >= $1 AND time < $2
		ORDER BY id DESC LIMIT 1`, start, end).Scan(&last.No, &last.Size, &root, &last.Time)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	last.Root, last.Time = hex.EncodeToString(root), last.Time.UTC()
	out.Checkpoints.Last = &last
	return err
}
