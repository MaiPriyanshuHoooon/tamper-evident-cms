package auditor

// The live alert from the database's command log (FR-ALR-02, SDS §6): the records sent by
// "cms-server dblog", the Auditor's own probe, and the watch on a log that stops.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/dblog"
)

const (
	// AlertCommand is a sign-in or command that is not expected. One for each database session.
	AlertCommand = "command"
	// AlertLog is a log that stopped, lost records or could not be read.
	AlertLog = "log"

	maxLogBytes = 32 << 20 // one request; the forwarder sends about 4 MiB
	maxCommand  = 2000     // characters kept of one command
	maxLines    = 1000     // lines shown with one alert

	// A probe sent with one comparison is missing before the second comparison after it. No record at all
	// for longer than silentAfter is a stopped log: with one look a second, the alert is raised within 60
	// seconds of the last record (FR-ALR-02).
	probeDue    = 45 * time.Second
	silentAfter = 59 * time.Second
)

var probeValue = regexp.MustCompile(`cms-probe:[0-9a-f]{32}`)

// LogLine is one kept record of the main database's log.
type LogLine struct {
	Time     time.Time
	Account  string
	Address  string
	Program  string
	SQLState string
	Command  string // the statement, with every literal, quoted text and comment taken out
}

// clean makes a text from the main server fit for the database.
func clean(s string, max int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "?"), "\x00", "?")
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}

// logged is one record of the log as it arrived.
type logged struct {
	LogLine
	session, severity string
	number            int64
	tx                string // the virtual transaction number: "backend/transaction", transaction 0 for none
	statement         string
	run               bool // the record says that the statement was run
	named             bool // the statement is that of a prepared statement, after its name
	ended             bool // the record says that the session ended
}

// logRecord reads the columns of one csvlog record that are used.
func logRecord(f []string) (l logged, err error) {
	if len(f) != dblog.Columns && (len(f) != dblog.Columns+1 || f[dblog.Columns] != dblog.CutMark) {
		return l, errors.New("not a log record")
	}
	stamp, zone, _ := strings.Cut(f[0], " UTC")
	offset := time.Duration(0)
	if before, ok := strings.CutSuffix(f[0], " IST"); ok {
		stamp, offset = before, 5*time.Hour+30*time.Minute
	} else if zone != "" || stamp == f[0] {
		return l, errors.New("the log time is not in UTC")
	}
	at, err := time.Parse("2006-01-02 15:04:05.000", stamp)
	if err != nil {
		return l, errors.New("the log time cannot be read")
	}
	if l.number, err = strconv.ParseInt(f[6], 10, 64); err != nil {
		return l, errors.New("the line number cannot be read")
	}
	l.LogLine = LogLine{
		Time: at.Add(-offset).UTC(), Account: clean(f[1], 200), Address: clean(f[4], 200),
		Program: clean(f[22], 200), SQLState: clean(f[12], 5),
	}
	l.session, l.tx, l.severity = clean(f[5], 100), clean(f[9], 100), f[11]
	// log_statement writes "statement: ..." or "execute <name>: ..." (lc_messages must be English); a
	// refused command is in the query column.
	message := f[13]
	l.statement = f[19]
	l.ended = strings.HasPrefix(message, "disconnection: ")
	if after, ok := strings.CutPrefix(message, "statement: "); ok {
		l.statement, l.run = after, true
	} else if _, after, ok := strings.Cut(message, ": "); ok && strings.HasPrefix(message, "execute ") {
		l.statement, l.run, l.named = after, true, true
	}
	return l, nil
}

// takeLog stores the rows of one request and their alerts in one transaction: a row counts as taken
// only with its alert.
func (a *Auditor) takeLog(ctx context.Context, rows [][]string) error {
	window, inWindow, err := a.openWindow(ctx)
	if err != nil {
		return fmt.Errorf("auditor: take the log: %w", err)
	}
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: take the log: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockLog); err != nil {
		return fmt.Errorf("auditor: take the log: %w", err)
	}
	var returned, said []string
	now := a.now().UTC()
	open := openWrites{tx: tx, now: now, sessions: map[string]*openSession{}}
	excused := false // a command of the window that is kept and not alerted
	for _, f := range rows {
		var reason string
		if len(f) == 2 && f[0] == dblog.ReportMark {
			reason = "the main server reports: " + clean(f[1], 500)
		}
		l, err := logRecord(f)
		if reason == "" && err != nil {
			// Named by a mark of its bytes, never by its text.
			sum := sha256.Sum256([]byte(strings.Join(f, "\x00")))
			reason = fmt.Sprintf("a log record cannot be read: %v (mark %x)", err, sum[:8])
		}
		if reason != "" {
			fresh, err := a.logAlert(ctx, tx, reason)
			if err != nil {
				return err
			}
			if fresh {
				said = append(said, reason)
			}
			continue
		}
		if l.Account == "" {
			continue // the server's own processes, and what is written before a sign-in
		}
		command := shape(l.statement)
		l.Command = clean(command, maxCommand)
		cutMark := len(f) > dblog.Columns
		alert, notice := a.LogRules.judge(l.LogLine, l.statement, command, cutMark)
		notFull, cutShort := readInPart(l.statement, command, cutMark)
		// The update inside an announced window is kept as a notice, not alerted. A command of it whose text was
		// cut is kept with the window and alerted as well.
		if alert && inWindow && expectedInWindow(window, l.LogLine) {
			alert, notice, excused = cutShort, true, true
		}
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO public.db_log
			(received_at, time, account, address, session, line, program, result, command, notice, migration, touches,
				unreadable, not_full)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) ON CONFLICT (session, line, time) DO NOTHING RETURNING id`,
			now, l.Time, l.Account, l.Address, l.session, l.number, l.Program, l.SQLState, l.Command, notice,
			db.IsMigration(l.statement), strings.Join(touched(l.statement), " "), hasBlock(command), notFull).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) { // sent again: it must be what is kept, as with a recording (takePart)
			var same bool
			if err := tx.QueryRowContext(ctx, `SELECT account = $4 AND address = $5 AND program = $6 AND result = $7
					AND command = $8 AND migration = $9 AND touches = $10 AND unreadable = $11
					AND not_full = $12
				FROM public.db_log WHERE session = $1 AND line = $2 AND time = $3`,
				l.session, l.number, l.Time, l.Account, l.Address, l.Program, l.SQLState, l.Command,
				db.IsMigration(l.statement), strings.Join(touched(l.statement), " "), hasBlock(command), notFull).Scan(&same); err != nil {
				return fmt.Errorf("auditor: compare a log line: %w", err)
			}
			if same {
				continue
			}
			reason = fmt.Sprintf("the database log: line %d of session %s arrived again with other content, so one of the two "+
				"was not written by the database; the first is kept. The other: account %s, %s",
				l.number, l.session, l.Account, clean(l.Command, 200))
			fresh, err := a.logAlert(ctx, tx, reason)
			if err != nil {
				return err
			}
			if fresh {
				said = append(said, reason)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("auditor: store a log line: %w", err)
		}
		// The probe counts only as the Auditor's own command from its own server, and only when its
		// line is read as a statement: a log in another language would not be judged.
		if l.Account == "cms_auditor_ro" && !alert {
			if v := probeValue.FindString(l.statement); v != "" {
				returned = append(returned, v)
			}
		}
		if alert {
			open.alert(l.session, l.number)
		}
		if l.Account == "cms_app" {
			if err := open.record(ctx, l); err != nil {
				return err
			}
		}
	}
	if err := open.finish(ctx); err != nil {
		return err
	}
	if excused {
		reason, err := a.windowOverflows(ctx, tx, window)
		if err != nil {
			return err
		}
		if reason != "" {
			said = append(said, reason)
		}
	}
	for _, v := range open.alerts {
		no, err := a.commandAlert(ctx, tx, v.session, v.line)
		if err != nil {
			return err
		}
		if no != 0 {
			said = append(said, fmt.Sprintf("number %d, a database sign-in, command or change that is not expected", no))
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: take the log: %w", err)
	}
	a.alerted(said)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, v := range returned {
		sent, ok := a.probes[v]
		if !ok {
			continue
		}
		delete(a.probes, v)
		if a.probeMissed { // the earlier probes belong to the outage already alerted
			maps.DeleteFunc(a.probes, func(_ string, earlier time.Time) bool { return earlier.Before(sent) })
			a.probeMissed = false
		}
	}
	return nil
}

// alerted prints new command, log and case alerts and asks Watch for a full check (FR-AUD-04). Call it only
// once they are stored.
func (a *Auditor) alerted(said []string) {
	for _, s := range said {
		log.Printf("cms-auditor: alert: %s", s)
	}
	if len(said) > 0 {
		a.askFullCheck()
	}
}

// commandAlert stores the alert of a database session, from the given line, unless the session has one.
// no is 0 then.
func (a *Auditor) commandAlert(ctx context.Context, tx *sql.Tx, session string, line int64) (no int64, err error) {
	// Not ON CONFLICT: that would use up an alert number, and a gap looks like a removed alert.
	err = tx.QueryRowContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check, session, from_line)
		SELECT $1::timestamptz, $2::text, '[]', (SELECT coalesce(max(id), 0) FROM public.checks), $3::text, $4::bigint
		WHERE NOT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $2::text AND session = $3::text) RETURNING alert_no`,
		a.now().UTC(), AlertCommand, session, line).Scan(&no)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("auditor: store the alert: %w", err)
	}
	return no, nil
}

// logAlert stores an alert of kind log unless the same one is stored. fresh is true when it did.
func (a *Auditor) logAlert(ctx context.Context, q interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, reason string) (fresh bool, err error) {
	res, err := q.ExecContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check, reason)
		SELECT $1::timestamptz, $2::text, '[]', (SELECT coalesce(max(id), 0) FROM public.checks), $3::text
		WHERE NOT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $2::text AND reason = $3::text)`,
		a.now().UTC(), AlertLog, reason)
	if err != nil {
		return false, fmt.Errorf("auditor: store the alert: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("auditor: store the alert: %w", err)
	}
	return n > 0, nil
}

func (a *Auditor) postLog(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "a client certificate is required", http.StatusForbidden)
		return
	}
	reader := csv.NewReader(http.MaxBytesReader(w, r.Body, maxLogBytes))
	reader.FieldsPerRecord = -1
	var rows [][]string
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			// The error names a line and a column, never the text.
			log.Printf("auditor: read log records: %v", err)
			http.Error(w, "the log records could not be read", http.StatusBadRequest)
			return
		}
		rows = append(rows, row)
	}
	if err := a.takeLog(r.Context(), rows); err != nil {
		log.Print(err)
		http.Error(w, "the log records could not be stored", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Probe runs one statement on the main database (as cms_auditor_ro) with a new random value in its
// text. The value must come back through the log (CheckLog).
func (a *Auditor) Probe(ctx context.Context, main *sql.DB) error {
	var b [16]byte
	rand.Read(b[:]) // never fails
	v := "cms-probe:" + hex.EncodeToString(b[:])
	// Expected before it runs: the line may arrive before Exec returns.
	a.mu.Lock()
	if a.probes == nil {
		a.probes = map[string]time.Time{}
	}
	a.probes[v] = a.now()
	a.mu.Unlock()
	if _, err := main.ExecContext(ctx, `SELECT '`+v+`'`); err != nil {
		a.mu.Lock()
		delete(a.probes, v)
		a.mu.Unlock()
		return fmt.Errorf("auditor: probe the main database: %w", err)
	}
	return nil
}

// CheckLog alerts, by the Auditor's clock, when a probe has not come back, when no record of the
// log has arrived for 60 seconds, or when a change without a ledger record has waited too long for the end
// of its transaction. One silence and one run of missing probes have one alert each.
//
// limit: the probes waited for are in memory; a restart of the Auditor forgets them.
func (a *Auditor) CheckLog(ctx context.Context) (err error) {
	now := a.now()
	defer func() { err = errors.Join(err, a.overdueWrites(ctx, now)) }()
	var last int64
	var received time.Time
	err = a.conn.QueryRowContext(ctx, `SELECT id, received_at FROM public.db_log ORDER BY id DESC LIMIT 1`).Scan(&last, &received)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("auditor: read the last log line: %w", err)
	}
	if received.Before(a.started) { // time to send after a restart
		received = a.started
	}
	ended, err := a.lastWindowEnd(ctx)
	if err != nil {
		return err
	}
	if ended.After(received) { // and after a maintenance window
		received = ended
	}
	window, inWindow, err := a.openWindow(ctx)
	if err != nil {
		return err
	}
	say := func(reason string) error {
		// The announced restart of the main server stops its log: kept with the window.
		if inWindow {
			return a.windowEntry(ctx, window, reason)
		}
		fresh, err := a.logAlert(ctx, a.conn, reason)
		if fresh {
			a.alerted([]string{reason})
		}
		return err
	}
	if now.Sub(received) > silentAfter {
		if err := say(fmt.Sprintf("the log stopped: no record has arrived for one minute (after record %d)", last)); err != nil {
			return err
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for v, sent := range a.probes {
		if now.Sub(sent) <= probeDue {
			continue
		}
		switch {
		case inWindow:
			// One entry for the window, whichever probe it was. No alert was raised, so the next missing probe
			// after the window still is one.
			if err := say("the Auditor's probe did not come back through the log"); err != nil {
				return err
			}
		case !a.probeMissed:
			if err := say("the Auditor's probe sent at " + sent.UTC().Format(time.RFC3339) + " did not come back through the log"); err != nil {
				return err
			}
			a.probeMissed = true
		}
		delete(a.probes, v)
	}
	return nil
}

// Notices returns the Super Admins' ordinary sign-ins and health queries, the oldest first.
//
// limit: all of them are read; the screen (F6.14) will need pages.
func (a *Auditor) Notices(ctx context.Context) ([]LogLine, error) {
	var out []LogLine
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var l LogLine
		if err := rows.Scan(&l.Time, &l.Account, &l.Address, &l.Program, &l.SQLState, &l.Command); err != nil {
			return err
		}
		l.Time = l.Time.UTC()
		out = append(out, l)
		return nil
	}, `SELECT time, account, address, program, result, command FROM public.db_log WHERE notice ORDER BY time, id`)
	if err != nil {
		return nil, fmt.Errorf("auditor: read notices: %w", err)
	}
	return out, nil
}

// alertLines adds to each command alert the lines of its session, from the first that was not expected.
//
// limit: at most maxLines of one session are returned; all are in db_log.
func (a *Auditor) alertLines(ctx context.Context, alerts []Alert) error {
	at := map[int64]*Alert{}
	var lowest, highest int64
	for i := range alerts {
		no := alerts[i].No
		at[no] = &alerts[i]
		if lowest == 0 || no < lowest {
			lowest = no
		}
		highest = max(highest, no)
	}
	return each(ctx, a.conn, func(rows *sql.Rows) error {
		var no int64
		var l LogLine
		if err := rows.Scan(&no, &l.Time, &l.Account, &l.Address, &l.Program, &l.SQLState, &l.Command); err != nil {
			return err
		}
		l.Time = l.Time.UTC()
		if v := at[no]; v != nil {
			v.Lines = append(v.Lines, l)
		}
		return nil
	}, `SELECT a.alert_no, l.time, l.account, l.address, l.program, l.result, l.command
		FROM public.alerts a CROSS JOIN LATERAL (SELECT * FROM public.db_log d
			WHERE d.session = a.session AND d.line >= a.from_line ORDER BY d.line, d.id LIMIT `+strconv.Itoa(maxLines)+`) l
		WHERE a.kind = 'command' AND a.alert_no BETWEEN $1 AND $2 ORDER BY a.alert_no, l.line, l.id`, lowest, highest)
}
