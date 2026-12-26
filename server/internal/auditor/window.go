package auditor

// The maintenance window (FR-AUD-10, FR-ADM-06; SDS 7.5, ADR-041). The Auditor and then the Lab Manager sign a
// text made here, by the same steps as the release of a hold (incident.go). While the window is open the main
// database is not compared with this server's copy, and nothing else stops. It ends by a second text of both, or
// by itself at the planned end, and is closed only by a full check that matches after that. Every time here is
// this server's own.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	actionWindowOpened = "maintenance.opened"
	actionWindowClosed = "maintenance.closed"

	maxWindow     = 4 * time.Hour
	maxWindowText = 2000 // characters of each text of a window

	endedBySignature = "signature"
	endedByTime      = "time"
	endedByClock     = "clock"
	endedByHold      = "hold" // a hold stood when the start came
)

func isWindowAction(action string) bool {
	return action == actionWindowOpened || action == actionWindowClosed
}

// WindowPlan is what is announced: what the work is, who does it, the versions or migrations when it is an
// update (may be empty), and from when until when.
type WindowPlan struct {
	What, Workers, Versions string
	From, Until             time.Time
}

// Window is one maintenance window. Signers are those of its opening, in order; with fewer than two it is only a
// proposal. Ended is where the pause ended and EndedBy why; Matched is the full check that closed the window.
type Window struct {
	ID                      int64
	What, Workers, Versions string
	From, Until             time.Time
	Agreed, Ended, Matched  time.Time
	EndedBy                 string
	Signers                 []string
	Entries                 []WindowEntry
	// Commands are those of the emergency account that this window excused (expectedInWindow).
	Commands []WindowCommand
	// More is how many of them are not in Commands.
	More int

	recorded time.Time // when the end was noticed
}

// WindowCommand is one command of the emergency account inside a window.
type WindowCommand struct {
	LogLine
	// Migration is set when the command is, byte for byte, a migration of this release.
	Migration bool
	// Unreadable is set for a DO block that is not a migration's: what it does is not read.
	Unreadable bool
	// NotFull is set when the record does not show all that the command does (readInPart).
	NotFull bool
	// NotRecorded is set for a line kept before the marks were: it is not known what the command is.
	NotRecorded bool
	// Touches are the tables and accounts of the main database that the command names.
	Touches []string
}

// WindowEntry is something that was part of the announced work and raised no alert.
type WindowEntry struct {
	Time time.Time `json:"time"`
	What string    `json:"what"`
}

func (w Window) agreed() bool { return !w.Agreed.IsZero() }

// open tells whether the comparison pauses at now.
func (w Window) open(now time.Time) bool {
	return w.agreed() && w.Ended.IsZero() && !now.Before(w.From) && now.Before(w.Until)
}

// readWindows returns every proposal, the oldest first, without its signers and entries.
func readWindows(ctx context.Context, q querier) ([]Window, error) {
	var out []Window
	err := each(ctx, q, func(rows *sql.Rows) error {
		var w Window
		var agreed, ended, recorded, matchedAt sql.NullTime
		var by sql.NullString
		if err := rows.Scan(&w.ID, &w.What, &w.Workers, &w.Versions, &w.From, &w.Until, &agreed, &ended, &recorded,
			&by, &matchedAt); err != nil {
			return err
		}
		w.From, w.Until, w.EndedBy = w.From.UTC(), w.Until.UTC(), by.String
		for _, t := range []struct {
			from sql.NullTime
			to   *time.Time
		}{{agreed, &w.Agreed}, {ended, &w.Ended}, {recorded, &w.recorded}, {matchedAt, &w.Matched}} {
			if t.from.Valid {
				*t.to = t.from.Time.UTC()
			}
		}
		out = append(out, w)
		return nil
	}, `SELECT w.id, w.what, w.workers, w.versions, w.planned_from, w.planned_until,
			(SELECT s.time FROM public.prepared p JOIN public.prepared_signatures s ON s.prepared = p.id AND s.position = 2
				WHERE p.window_id = w.id AND p.action = '`+actionWindowOpened+`' LIMIT 1),
			e.time, e.recorded, e.ended_by,
			(SELECT min(time) FROM public.checks WHERE id > e.after_check AND kind = 'full' AND `+matched+`)
		FROM public.windows w LEFT JOIN public.window_ends e ON e.window_id = w.id ORDER BY w.id`)
	if err != nil {
		return nil, fmt.Errorf("auditor: read the maintenance windows: %w", err)
	}
	return out, nil
}

// unfinished is the agreed window that no full check has closed yet. There is at most one.
func unfinished(ws []Window) (Window, bool) {
	for _, w := range ws {
		if w.agreed() && w.Matched.IsZero() {
			return w, true
		}
	}
	return Window{}, false
}

// windowSteps counts the openings and ends of windows up to now. Two counts that differ mean that a window opened
// or ended in between.
func (a *Auditor) windowSteps(ctx context.Context, q querier) (steps int, err error) {
	ws, err := readWindows(ctx, q)
	if err != nil {
		return 0, err
	}
	now := a.now()
	for _, w := range ws {
		if w.agreed() && !now.Before(w.From) {
			steps++
		}
		if !w.Ended.IsZero() {
			steps++
		}
	}
	return steps, nil
}

// clockWentBack tells whether this server's clock now shows a time well before a time that it has shown since the
// window was agreed: the clock was put back, and a window judged by it would last longer. The latest time seen is
// kept in memory; after a restart it starts from the largest time stored.
func (a *Auditor) clockWentBack(ctx context.Context, w Window, now time.Time) (bool, error) {
	a.mu.Lock()
	first := a.seenWindow != w.ID
	a.mu.Unlock()
	// The newest rows each time, and once for a window the largest times of all: a clock that was put back gives
	// newer rows earlier times. greatest passes over what is not there. Times after the planned end are left out
	// of the largest: inside the window there are none, and a clock that was once far ahead must not end every
	// window after it.
	query, args := `SELECT greatest(
			(SELECT received_at FROM public.db_log ORDER BY id DESC LIMIT 1),
			(SELECT received_at FROM public.blocks ORDER BY n DESC LIMIT 1),
			(SELECT time FROM public.clock_checks ORDER BY id DESC LIMIT 1))`, []any{}
	if first {
		query, args = `SELECT greatest(
			(SELECT max(received_at) FROM public.db_log WHERE received_at <= $1),
			(SELECT max(received_at) FROM public.blocks WHERE received_at <= $1),
			(SELECT max(time) FROM public.clock_checks WHERE time <= $1),
			(SELECT max(time) FROM public.checkpoints WHERE time <= $1),
			(SELECT max(time) FROM public.checks WHERE time <= $1))`, []any{w.Until}
	}
	var stored sql.NullTime
	if err := a.conn.QueryRowContext(ctx, query, args...).Scan(&stored); err != nil {
		return false, fmt.Errorf("auditor: read the newest time: %w", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.seenWindow != w.ID {
		a.seenWindow, a.seenAt = w.ID, w.Agreed
	}
	for _, t := range []time.Time{stored.Time, now} {
		if t.After(a.seenAt) {
			a.seenAt = t
		}
	}
	return a.seenAt.Sub(now) > clockLimit, nil
}

// heldAtStart tells whether the planned start of w has come and a hold stood then. The window does not start; a
// hold placed later does not end it.
func (a *Auditor) heldAtStart(ctx context.Context, w Window, now time.Time) (bool, error) {
	if now.Before(w.From) {
		return false, nil
	}
	holds, err := readHolds(ctx, a.conn)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(holds, func(h Hold) bool {
		return !h.Since.After(w.From) && (h.lifted().IsZero() || h.lifted().After(w.From))
	}), nil
}

// openWindow returns the window in which the comparison pauses now.
//
// limit: a clock put back by less than 60 seconds is not told from an honest correction. One put back while the
// program is stopped is found only if a time after the new one was stored before.
func (a *Auditor) openWindow(ctx context.Context) (Window, bool, error) {
	ws, err := readWindows(ctx, a.conn)
	if err != nil {
		return Window{}, false, err
	}
	w, ok := unfinished(ws)
	now := a.now()
	if !ok || !w.open(now) {
		return Window{}, false, nil
	}
	held, err := a.heldAtStart(ctx, w, now)
	if err != nil || held {
		return Window{}, false, err
	}
	back, err := a.clockWentBack(ctx, w, now)
	if err != nil || back {
		return Window{}, false, err
	}
	return w, true, nil
}

// endWindow stores the end of the pause of a window; tx holds lockRows.
func (a *Auditor) endWindow(ctx context.Context, tx *sql.Tx, id int64, at time.Time, by string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.window_ends (window_id, time, recorded, ended_by, after_check)
		VALUES ($1, $2, $3, $4, (SELECT coalesce(max(id), 0) FROM public.checks))`, id, at, a.now().UTC(), by); err != nil {
		return fmt.Errorf("auditor: end the maintenance window: %w", err)
	}
	return nil
}

// EndWindows records that the window has passed its planned end, that the clock was put back inside it, or that a
// hold stood when its start came, and asks for a full check at once. An ended window stays ended, whatever the
// clock shows later.
func (a *Auditor) EndWindows(ctx context.Context) error {
	ws, err := readWindows(ctx, a.conn)
	if err != nil {
		return err
	}
	w, ok := unfinished(ws)
	if !ok || !w.Ended.IsZero() {
		return nil
	}
	now := a.now().UTC()
	at, by := w.Until, endedByTime
	held, err := a.heldAtStart(ctx, w, now)
	switch {
	case err != nil:
		return err
	case held:
		at, by = w.From, endedByHold
	case now.Before(w.Until):
		back, err := a.clockWentBack(ctx, w, now)
		if err != nil || !back {
			return err
		}
		at, by = now, endedByClock
	}
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: end the maintenance window: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	var there bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.window_ends WHERE window_id = $1)`, w.ID).
		Scan(&there); err != nil || there {
		return err
	}
	if err := a.endWindow(ctx, tx, w.ID, at, by); err != nil {
		return err
	}
	reason := ""
	if by == endedByClock {
		reason = fmt.Sprintf("the clock of the Auditor server was put back inside maintenance window %d, which was ended", w.ID)
		if _, err := a.raise(ctx, tx, AlertClock, nil, reason); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: end the maintenance window: %w", err)
	}
	if reason != "" {
		log.Printf("cms-auditor: alert: %s", reason)
	}
	log.Printf("cms-auditor: maintenance window %d has ended; a full check follows", w.ID)
	a.askFullCheck()
	return nil
}

// mayOpen refuses a window while a hold stands or an earlier window is not closed.
func mayOpen(ctx context.Context, q querier, ws []Window) error {
	held, err := heldScopes(ctx, q)
	if err != nil {
		return err
	}
	if len(held) > 0 {
		return refusedf("no maintenance window can be opened while a hold stands")
	}
	if w, ok := unfinished(ws); ok {
		return refusedf("maintenance window %d is not closed: it needs its end and a full check that matches", w.ID)
	}
	return nil
}

// PrepareWindow makes the text "maintenance.opened" for the plan, to be signed. by is the Auditor who signs
// first. Each call is a new proposal and only the newest can be signed.
func (a *Auditor) PrepareWindow(ctx context.Context, p WindowPlan, by string) ([]byte, error) {
	u, err := a.officer(ctx, a.conn, by, auth.Auditor)
	if err != nil {
		return nil, err
	}
	p.What, p.Workers, p.Versions = strings.TrimSpace(p.What), strings.TrimSpace(p.Workers), strings.TrimSpace(p.Versions)
	p.From, p.Until = p.From.UTC().Truncate(time.Second), p.Until.UTC().Truncate(time.Second)
	switch {
	case p.What == "" || p.Workers == "":
		return nil, refusedf("say what the work is for and who does it")
	case slices.ContainsFunc([]string{p.What, p.Workers, p.Versions}, func(s string) bool {
		return len([]rune(s)) > maxWindowText || clean(s, maxWindowText) != s
	}):
		return nil, refusedf("each text of a window is at most %d characters", maxWindowText)
	case p.From.Before(a.now().UTC().Truncate(time.Second)):
		return nil, refusedf("a window is not opened after the fact: its start must not be in the past")
	case !p.Until.After(p.From):
		return nil, refusedf("the window must end after it starts")
	case p.Until.Sub(p.From) > maxWindow:
		return nil, refusedf("a window is at most 4 hours long")
	}
	ws, err := readWindows(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	if err := mayOpen(ctx, a.conn, ws); err != nil {
		return nil, err
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("auditor: prepare a maintenance window: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO public.windows
			(what, workers, versions, planned_from, planned_until, prepared_by, time)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		p.What, p.Workers, p.Versions, p.From, p.Until, by, a.now().UTC()).Scan(&id); err != nil {
		return nil, fmt.Errorf("auditor: prepare a maintenance window: %w", err)
	}
	_, content, err := a.prepare(ctx, tx, subject{window: id}, actionWindowOpened, string(u.UserID), string(u.Role),
		map[string]any{"window": id, "what": p.What, "workers": p.Workers, "versions": p.Versions,
			"planned_start": p.From.Format(time.RFC3339), "planned_end": p.Until.Format(time.RFC3339)})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("auditor: prepare a maintenance window: %w", err)
	}
	return content, nil
}

// PrepareWindowEnd makes the text "maintenance.closed" for the window that has not ended, to be signed.
func (a *Auditor) PrepareWindowEnd(ctx context.Context, by string) ([]byte, error) {
	u, err := a.officer(ctx, a.conn, by, auth.Auditor)
	if err != nil {
		return nil, err
	}
	if err := a.EndWindows(ctx); err != nil {
		return nil, err
	}
	ws, err := readWindows(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	w, ok := unfinished(ws)
	if !ok || !w.Ended.IsZero() {
		return nil, refusedf("no maintenance window is open or agreed")
	}
	_, content, err := a.prepare(ctx, a.conn, subject{window: w.ID}, actionWindowClosed, string(u.UserID), string(u.Role),
		map[string]any{"window": w.ID, "planned_start": w.From.Format(time.RFC3339), "planned_end": w.Until.Format(time.RFC3339)})
	return content, err
}

// signWindow is Sign for the two texts of a window: the same order, officers and certificate checks as a release.
// One signature is taken at a time, so that of two windows only one can be agreed.
func (a *Auditor) signWindow(ctx context.Context, p prepared, s ledger.Signature) error {
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: sign a maintenance window: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	ws, err := readWindows(ctx, tx)
	if err != nil {
		return err
	}
	newest, _, err := a.readPrepared(ctx, tx, `window_id = $1 AND action = $2`, p.window, p.action)
	if err != nil {
		return err
	}
	var last int64
	may := func() error {
		i := slices.IndexFunc(ws, func(w Window) bool { return w.ID == p.window })
		if i < 0 {
			return errors.New("auditor: a text of no maintenance window")
		}
		w := ws[i]
		if p.action == actionWindowClosed {
			if !w.agreed() || !w.Ended.IsZero() || !a.now().Before(w.Until) {
				return refusedf("maintenance window %d has ended or was never opened", w.ID)
			}
			return nil
		}
		if p.window != ws[len(ws)-1].ID {
			return refusedf("a newer window was proposed; sign that one")
		}
		if a.now().After(w.From) {
			return refusedf("the planned start has passed and a window is not opened after the fact; propose it again")
		}
		return mayOpen(ctx, tx, ws)
	}
	if err := a.takeSignature(ctx, tx, p, newest, s, may); err != nil {
		return err
	}
	if len(p.signatures) == 1 && p.action == actionWindowClosed {
		if err := a.endWindow(ctx, tx, p.window, a.now().UTC(), endedBySignature); err != nil {
			return err
		}
		last = p.window
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: sign a maintenance window: %w", err)
	}
	if last != 0 {
		log.Printf("cms-auditor: maintenance window %d was closed by both; a full check follows", last)
		a.askFullCheck()
	}
	return nil
}

// Windows returns the agreed windows, the oldest first, and after them the newest proposal that waits for the Lab
// Manager's signature.
func (a *Auditor) Windows(ctx context.Context) ([]Window, error) {
	all, err := readWindows(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	out := []Window{}
	for i, w := range all {
		if !w.agreed() && (i != len(all)-1 || a.now().After(w.From)) {
			continue
		}
		p, known, err := a.readPrepared(ctx, a.conn, `window_id = $1 AND action = $2`, w.ID, actionWindowOpened)
		if err != nil {
			return nil, err
		}
		if !known || len(p.signatures) == 0 {
			continue
		}
		for _, s := range p.signatures {
			w.Signers = append(w.Signers, s.By)
		}
		w.Entries = []WindowEntry{}
		if err := each(ctx, a.conn, func(rows *sql.Rows) error {
			var e WindowEntry
			if err := rows.Scan(&e.Time, &e.What); err != nil {
				return err
			}
			e.Time = e.Time.UTC()
			w.Entries = append(w.Entries, e)
			return nil
		}, `SELECT time, what FROM public.window_entries WHERE window_id = $1 ORDER BY id`, w.ID); err != nil {
			return nil, fmt.Errorf("auditor: read a maintenance window: %w", err)
		}
		if w.agreed() {
			if w.Commands, w.More, err = a.windowCommands(ctx, w); err != nil {
				return nil, err
			}
		}
		out = append(out, w)
	}
	return out, nil
}

// inWindowOf selects the commands of the emergency account that were received while a window was open and written
// after its start: those kept as notices and not alerted. $1 is its start and $2 its end.
const inWindowOf = `FROM public.db_log
	WHERE notice AND account = 'cms_emergency' AND time >= $1 AND received_at >= $1 AND received_at < $2`

// windowCommands reads those commands. A command that is not a migration of this release comes first, and of those
// one that names something, cannot be read or is not fully readable. When some are left out, those not fully
// readable are kept before the others. more is how many are left out.
//
// limit: at most maxLines of one window are returned; all are in db_log. Upgrade path: pages.
func (a *Auditor) windowCommands(ctx context.Context, w Window) (out []WindowCommand, more int, err error) {
	end := w.Until
	if !w.Ended.IsZero() {
		end = w.Ended
	}
	out = []WindowCommand{}
	total := 0
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var c WindowCommand
		var block bool
		var touches string
		if err := rows.Scan(&c.Time, &c.Account, &c.Address, &c.Program, &c.SQLState, &c.Command, &c.Migration,
			&touches, &block, &c.NotFull, &c.NotRecorded, &total); err != nil {
			return err
		}
		c.Time = c.Time.UTC()
		c.Unreadable = block && !c.Migration
		c.Touches = strings.Fields(touches)
		out = append(out, c)
		return nil
	}, `SELECT time, account, address, program, result, command, migration, touches, unreadable, not_full, judged IS NULL, total
		FROM (SELECT *, count(*) OVER () AS total `+inWindowOf+`
			ORDER BY migration, NOT not_full, (touches = '' AND NOT unreadable), time, id LIMIT `+strconv.Itoa(maxLines)+`) l
		ORDER BY migration, (touches = '' AND NOT unreadable AND NOT not_full), time, id`,
		w.From, end); err != nil {
		return nil, 0, fmt.Errorf("auditor: read the commands of a maintenance window: %w", err)
	}
	return out, total - len(out), nil
}

// windowOverflows raises the alert, once for a window, when it has more commands than a page shows. It returns what
// the alert says, or "" when it raised none. tx has the new lines.
func (a *Auditor) windowOverflows(ctx context.Context, tx *sql.Tx, w Window) (string, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) `+inWindowOf, w.From, w.Until).Scan(&n); err != nil {
		return "", fmt.Errorf("auditor: count the commands of a maintenance window: %w", err)
	}
	if n <= maxLines {
		return "", nil
	}
	reason := fmt.Sprintf("maintenance window %d has more than %d commands of the emergency account: the page does not "+
		"show all of them", w.ID, maxLines)
	fresh, err := a.logAlert(ctx, tx, reason)
	if !fresh {
		reason = ""
	}
	return reason, err
}

// windowEntry keeps, once, what would have been an alert outside the window.
func (a *Auditor) windowEntry(ctx context.Context, w Window, what string) error {
	if _, err := a.conn.ExecContext(ctx, `INSERT INTO public.window_entries (window_id, time, what)
		SELECT $1::bigint, $2::timestamptz, $3::text
		WHERE NOT EXISTS (SELECT 1 FROM public.window_entries WHERE window_id = $1::bigint AND what = $3::text)`,
		w.ID, a.now().UTC(), what); err != nil {
		return fmt.Errorf("auditor: store an entry of the maintenance window: %w", err)
	}
	return nil
}

// lastWindowEnd is when the newest ended window was noticed to have ended; the zero time when none has. A silence
// of the main server is counted from there.
func (a *Auditor) lastWindowEnd(ctx context.Context) (time.Time, error) {
	var at sql.NullTime
	if err := a.conn.QueryRowContext(ctx, `SELECT max(recorded) FROM public.window_ends`).Scan(&at); err != nil {
		return time.Time{}, fmt.Errorf("auditor: read the maintenance windows: %w", err)
	}
	return at.Time, nil
}

// expectedInWindow tells whether a record of the command log is work of the update inside the window: the
// emergency account, from Server 1 itself, not refused, and written from the start of the window on.
func expectedInWindow(w Window, l LogLine) bool {
	return l.Account == "cms_emergency" && l.Address == local && l.SQLState != "42501" &&
		!strings.HasPrefix(l.SQLState, "28") && !l.Time.Before(w.From)
}
