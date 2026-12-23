package auditor

// A change of case or user data needs a ledger record in the same transaction (FR-ALR-02, SDS §6, D-50).
// cms_app's records are followed by database session and virtual transaction number. A change is expected
// only if its transaction also ran the one statement that writes a block (ledger.InsertBlockSQL), or was
// rolled back, or the change went into the private tables of the check on opening a case. Where the log does
// not say for certain, it is alerted.
//
// A search_path given as an option of the sign-in is not in the log. So the private tables cover a change only
// after the server's own statement (workflow.PrivatePathSQL) ran in the same transaction, before they were
// made, and while nothing has changed the path since.
//
// limit: reading by hand is not a change; nor is a change of the tables that the server writes without a
// ledger record, user_secrets among them.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// writeDue is how long a transaction may stay open after a change without a ledger record before it is
// alerted. With the sending and one look a second, the alert is raised within 60 seconds of the change.
const writeDue = 50 * time.Second

var (
	// recordedTables may be changed only by a ledger action.
	recordedTables = []string{"cases", "case_files", "items", "users", "item_secrets"}
	// privateTables have a temporary table of the same name in appTables, in the same order.
	privateTables = []string{"cases", "case_files", "items"}

	transactionWords = []string{"begin", "start", "commit", "end", "rollback", "abort", "savepoint", "release"}

	// pathWords name what can change a setting other than SET and RESET: set_config, an UPDATE of pg_settings,
	// and the functions that run a text as SQL, in which set_config cannot be seen.
	pathWords = []string{"set_config", "pg_settings", "query_to_xml", "query_to_xmlschema", "query_to_xml_and_xmlschema",
		"ts_stat", "ts_rewrite"}

	words = regexp.MustCompile(`[\p{L}\p{N}_$?]+|[^\s]`)
)

// openTx is what is known of the current transaction of one database session.
type openTx struct {
	Tx      string    // virtual transaction number; empty until a record of the transaction is seen
	Block   bool      // opened by BEGIN: it lasts until it is ended
	Covered bool      // a block was inserted
	Aborted bool      // a command failed: nothing can be committed
	Private uint8     // the privateTables that have a temporary table, one bit each
	Write   int64     // line of the first change that needs a block; 0 none
	At      time.Time // the Auditor's clock at that change
	Path    bool      // the server's own statement has put pg_temp first, and nothing has changed the path since
}

// end closes the transaction as committed. It returns the line to alert, or 0.
func (t *openTx) end() (line int64) {
	if !t.Covered && !t.Aborted {
		line = t.Write
	}
	t.discard()
	return line
}

// discard forgets the transaction.
func (t *openTx) discard() { *t = openTx{} }

// waiting is the time of a change that will be alerted if nothing more arrives.
func (t *openTx) waiting() sql.NullTime {
	return sql.NullTime{Time: t.At, Valid: t.Write != 0 && !t.Covered && !t.Aborted}
}

type openSession struct {
	openTx
	stored bool // it has a row in open_writes
}

type lineAlert struct {
	session string
	line    int64
}

// openWrites follows the transactions through the records of one request.
type openWrites struct {
	tx       *sql.Tx
	now      time.Time
	sessions map[string]*openSession
	order    []string
	alerts   []lineAlert
}

// alert notes a line to alert. A session has one alert, from its first such line.
func (o *openWrites) alert(session string, line int64) {
	if line == 0 {
		return
	}
	i := slices.IndexFunc(o.alerts, func(a lineAlert) bool { return a.session == session })
	if i < 0 {
		o.alerts = append(o.alerts, lineAlert{session, line})
		return
	}
	o.alerts[i].line = min(o.alerts[i].line, line)
}

func (o *openWrites) session(ctx context.Context, id string) (*openSession, error) {
	if s := o.sessions[id]; s != nil {
		return s, nil
	}
	s := &openSession{}
	var state string
	err := o.tx.QueryRowContext(ctx, `SELECT state FROM public.open_writes WHERE session = $1`, id).Scan(&state)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, fmt.Errorf("auditor: read an open transaction: %w", err)
	default:
		if err := json.Unmarshal([]byte(state), &s.openTx); err != nil {
			return nil, fmt.Errorf("auditor: read an open transaction: %w", err)
		}
		s.stored = true
	}
	o.sessions[id] = s
	o.order = append(o.order, id)
	return s, nil
}

// record takes one record of cms_app, in the order of its session.
func (o *openWrites) record(ctx context.Context, l logged) error {
	s, err := o.session(ctx, l.session)
	if err != nil {
		return err
	}
	if l.ended {
		if !s.Block { // a single statement was committed when it ran; an open block is rolled back
			o.alert(l.session, s.end())
		}
		s.openTx = openTx{}
		return nil
	}
	// After a failed command PostgreSQL writes no transaction number: the record is of the same one.
	numbered := l.tx != "" && !strings.HasSuffix(l.tx, "/0")
	if numbered && l.tx != s.Tx {
		if s.Tx != "" { // the one before ended without a word: a single statement
			o.alert(l.session, s.end())
		}
		s.Tx = l.tx
	}
	switch {
	case l.severity == "ERROR" || l.severity == "FATAL" || l.severity == "PANIC":
		// An idle session's last words carry no number and undo nothing.
		s.Aborted = s.Aborted || numbered
	case l.run:
		o.statement(s, l)
	}
	return nil
}

// statement takes the text of one record: one statement, or several sent as one.
func (o *openWrites) statement(s *openSession, l logged) {
	if l.statement == ledger.InsertBlockSQL {
		s.Covered = true
		return
	}
	if l.statement == workflow.PrivatePathSQL {
		s.Path = true
		return
	}
	o.text(s, l, l.statement, true)
	// The name of a prepared statement stands before the text and may itself hold ": ". Each later colon
	// of such a record is read as a possible start of the text.
	for rest, found := l.statement, l.named; found; {
		if _, rest, found = strings.Cut(rest, ": "); found {
			o.text(s, l, rest, false)
		}
	}
}

// text applies a statement text to the session. all is false for a text that is only possibly the one run:
// then only a change is looked for, and what takes cover away.
func (o *openWrites) text(s *openSession, l logged, raw string, all bool) {
	text, certain := scan(raw, true)
	if !certain && all {
		o.alert(l.session, l.number)
		return
	}
	var statements [][]string
	for part := range strings.SplitSeq(text, ";") {
		if w := words.FindAllString(strings.ToLower(part), -1); len(w) > 0 {
			statements = append(statements, w)
		}
	}
	control := slices.ContainsFunc(statements, func(w []string) bool { return slices.Contains(transactionWords, w[0]) })
	changed := false
	for _, w := range statements {
		s.weaken(w)
		if all {
			o.effect(s, l.session, w)
		}
		if s.changes(w) {
			changed = true
			if s.Write == 0 {
				s.Write, s.At = l.number, o.now
			}
		}
	}
	// Several statements that change data and also begin or end a transaction: which change belongs to
	// which transaction is not certain.
	if changed && control && len(statements) > 1 {
		o.alert(l.session, l.number)
	}
}

// weaken takes away the cover that a statement, run or only possibly run, can undo.
func (t *openTx) weaken(w []string) {
	rest := w[1:]
	switch w[0] {
	case "rollback", "abort":
		if slices.Contains(rest, "to") { // to a savepoint: what came after it is gone
			t.Covered, t.Aborted, t.Private, t.Path = false, false, 0, false
		}
	case "set":
		for len(rest) > 0 && (rest[0] == "session" || rest[0] == "local") {
			rest = rest[1:]
		}
		if len(rest) > 0 && slices.Contains([]string{"search_path", "schema", "?"}, rest[0]) {
			t.Path = false
		}
	case "reset":
		t.Path = false
	}
	if slices.ContainsFunc(w, func(word string) bool { return slices.Contains(pathWords, word) }) {
		t.Path = false
	}
}

// effect applies what one statement does to the transaction.
func (o *openWrites) effect(s *openSession, session string, w []string) {
	rest := w[1:]
	switch w[0] {
	case "begin", "start":
		s.Block = true
	case "commit", "end", "rollback", "abort":
		if slices.Contains(rest, "to") {
			return // weaken has done it
		}
		if w[0] == "commit" || w[0] == "end" {
			o.alert(session, s.end())
		} else {
			s.discard()
		}
		s.Block = slices.Contains(rest, "chain") && !slices.Contains(rest, "no")
	case "create":
		i := slices.IndexFunc(appTables, func(t string) bool { return slices.Equal(w, words.FindAllString(t, -1)) })
		if i >= 0 && s.Path {
			s.Private |= 1 << i
		}
	}
}

// changes tells whether a statement, in small letters and split into words, writes a table that only a
// ledger action may change. A name that cannot be read counts as one.
func (t *openTx) changes(w []string) bool {
	at := func(i int) string {
		if i < len(w) {
			return w[i]
		}
		return ""
	}
	for i := range w {
		var next string
		switch w[i] {
		case "insert", "merge":
			next = "into"
		case "delete":
			next = "from"
		case "update":
			// FOR UPDATE, FOR NO KEY UPDATE and ON CONFLICT DO UPDATE name no table.
			if i > 0 && (w[i-1] == "for" || w[i-1] == "key" || w[i-1] == "do") {
				continue
			}
		default:
			continue
		}
		j := i + 1
		if next != "" {
			if at(j) != next {
				continue
			}
			j++
		}
		for at(j) == "only" || at(j) == "(" {
			j++
		}
		schema, name := "", at(j)
		for at(j+1) == "." {
			j += 2
			schema, name = name, at(j)
		}
		if name != "?" && !slices.Contains(recordedTables, name) {
			continue
		}
		private := slices.Index(privateTables, name)
		isPrivate := private >= 0 && t.Private&(1<<private) != 0 &&
			(schema == "" && t.Path || strings.HasPrefix(schema, "pg_temp") && !strings.ContainsFunc(schema[len("pg_temp"):], unicode.IsLetter))
		if !isPrivate {
			return true
		}
	}
	return false
}

// finish judges the single statements, which are committed once they have run, and keeps what is still open.
func (o *openWrites) finish(ctx context.Context) error {
	for _, id := range o.order {
		s := o.sessions[id]
		if !s.Block && s.Write != 0 {
			o.alert(id, s.end())
		}
		if !s.Block { // nothing that a later record could not do without
			if !s.stored {
				continue
			}
			if _, err := o.tx.ExecContext(ctx, `DELETE FROM public.open_writes WHERE session = $1`, id); err != nil {
				return fmt.Errorf("auditor: remove an open transaction: %w", err)
			}
			continue
		}
		if err := keepOpen(ctx, o.tx, id, &s.openTx); err != nil {
			return err
		}
	}
	return nil
}

func keepOpen(ctx context.Context, tx *sql.Tx, session string, t *openTx) error {
	state, err := json.Marshal(t)
	if err != nil {
		return fmt.Errorf("auditor: keep an open transaction: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.open_writes (session, state, write_time) VALUES ($1, $2, $3)
		ON CONFLICT (session) DO UPDATE SET state = EXCLUDED.state, write_time = EXCLUDED.write_time`,
		session, string(state), t.waiting()); err != nil {
		return fmt.Errorf("auditor: keep an open transaction: %w", err)
	}
	return nil
}

// overdueWrites alerts, by the Auditor's clock, each change whose transaction has neither ended nor inserted
// a block within writeDue.
func (a *Auditor) overdueWrites(ctx context.Context, now time.Time) error {
	// Looked at without the lock first, so that the watch does not wait while a large part of the log is taken.
	var due bool
	if err := a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.open_writes WHERE write_time <= $1)`,
		now.Add(-writeDue).UTC()).Scan(&due); err != nil {
		return fmt.Errorf("auditor: open transactions: %w", err)
	}
	if !due {
		return nil
	}
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: open transactions: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockLog); err != nil {
		return fmt.Errorf("auditor: open transactions: %w", err)
	}
	open := map[string]openTx{}
	err = each(ctx, tx, func(rows *sql.Rows) error {
		var session, state string
		var t openTx
		if err := rows.Scan(&session, &state); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(state), &t); err != nil {
			return err
		}
		open[session] = t
		return nil
	}, `SELECT session, state FROM public.open_writes WHERE write_time <= $1`, now.Add(-writeDue).UTC())
	if err != nil {
		return fmt.Errorf("auditor: open transactions: %w", err)
	}
	var said []string
	for session, t := range open {
		no, err := a.commandAlert(ctx, tx, session, t.Write)
		if err != nil {
			return err
		}
		if no != 0 {
			said = append(said, fmt.Sprintf("number %d, a change without a ledger record in a transaction that is still open", no))
		}
		t.Write = 0 // judged
		if err := keepOpen(ctx, tx, session, &t); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: open transactions: %w", err)
	}
	a.alerted(said)
	return nil
}
