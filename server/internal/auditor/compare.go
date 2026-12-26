package auditor

// The quick comparison of SDS §5.3 (FR-AUD-10): the block codes and working tables of the main database against
// what the Auditor's own blocks say they should be. The full check (fullcheck.go) uses the same comparison.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// tableErased is the main server's list of the files that an erasure has set out to remove (migration 0160).
const tableErased = "erased_files"

// Difference is one thing that is not as the Auditor's blocks say (FR-AUD-03).
type Difference struct {
	Table string `json:"table"` // ledger_blocks, cases, case_files, items, users, files, erased_files or auditor_copy
	Case  string `json:"case"`  // the case it belongs to; empty for a user row or a block of no case
	Key   string `json:"key"`   // items: the mark; case_files and files: the fingerprint; users: the user ID
	Field string `json:"field"` // the column; "envelope" for the stored bytes of a block
	What  string `json:"what"`  // changed, missing, added or unworkable; files: changed, missing or unreadable
	Right string `json:"right"` // the value the Auditor's blocks give
	Found string `json:"found"` // the value found
	Block int64  `json:"block"` // 0 for a working row
}

// errPaused means that a maintenance window is open: the main database is not read (window.go).
var errPaused = errors.New("auditor: a maintenance window is open")

// Result is what a finished check found.
type Result struct {
	Blocks      int64 // the Auditor's own last block number
	Waiting     int64 // the main server's blocks above it
	Differences []Difference
}

const (
	tableBlocks = "ledger_blocks"
	tableCopy   = "auditor_copy"

	whatChanged = "changed"
	whatMissing = "missing"
	whatAdded   = "added"
	// whatUnworkable is a record in the Auditor's own copy whose rows cannot be worked out or stored. It was taken
	// and nothing can restore it, so it is alerted and holds the whole ledger once (recordLasting).
	whatUnworkable = "unworkable"
	// fieldRecord marks a difference of a record whose rows cannot be worked out: it holds the whole ledger.
	fieldRecord = "record"

	noValue  = "(no value)"
	noColumn = "(no column)"

	kindQuick = "quick"
	kindFull  = "full"

	// The two working places in the Auditor's database (migration 0004).
	kept    = "expected"
	rebuilt = "rebuilt"
)

// Advisory locks of the Auditor's database. Each has its own number.
const (
	lockReceive = iota + 1 // one block is received at a time; no check takes it
	lockRows               // the kept rows and the alerts
	lockLog                // the lines of the command log and the open transactions
	lockFull               // one full check at a time
	lockEvents             // one batch of audit events at a time
	lockClock              // one clock report at a time
	lockFiles              // one result of the file check at a time
)

// workingTables are the tables of the main database that are built from its blocks.
// ledgerColumns are the columns of the two ledger tables of the main server (db/migrations 0001 and 0014). Their
// rows are read only when the columns are these: a change of the structure is a difference in itself, and values of
// another type cannot be read.
var ledgerColumns = map[string]map[string]string{
	tableBlocks: {"n": "bigint", "case_ref": "text", "case_seq": "integer", "action_id": "text", "alg": "text",
		"code": "bytea", "envelope": "bytea"},
	tableReceipts: {"n": "bigint", "alg": "text", "code": "bytea", "received_at": "timestamp with time zone",
		"sig": "bytea", "late": "boolean"},
}

var workingTables = []struct{ name, caseColumn, keyColumn string }{
	{"cases", "case_ref", ""},
	{"case_files", "case_ref", "sha256"},
	{"items", "case_ref", "mark"},
	{"users", "", "user_id"},
}

// Compare compares the main database with the Auditor's blocks once. main is signed in as cms_auditor_ro. An
// error means that the comparison could not finish. A difference is no error: it is in the result, and its alert
// is stored before Compare returns. A new difference also runs the full check.
func (a *Auditor) Compare(ctx context.Context, main *sql.DB) (Result, error) {
	res, fresh, err := a.quick(ctx, main)
	if err != nil || !fresh {
		return res, err
	}
	if _, err := a.Check(ctx, main); err != nil {
		return res, fmt.Errorf("auditor: full check after a difference: %w", err)
	}
	return res, nil
}

// quick is Compare without the full check. fresh is true when it raised a new alert.
//
// limit: every block number, block code and working row is read each time, and the blocks of no case are read
// again when one is added. Upgrade path (SDS §5.3): read only the rows whose xmin changed.
func (a *Auditor) quick(ctx context.Context, main *sql.DB) (res Result, fresh bool, err error) {
	fail := func(err error) (Result, bool, error) {
		return Result{}, false, fmt.Errorf("auditor: comparison: %w", err)
	}
	if err := a.EndWindows(ctx); err != nil {
		return fail(err)
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return fail(err)
	}
	// Read before the main database: a block that arrives meanwhile is waiting there, not a false alarm.
	n, err := a.lastBlock(ctx)
	if err != nil {
		return fail(err)
	}
	own, err := a.ownHeads(ctx, n)
	if err != nil {
		return fail(err)
	}
	view, err := a.readMain(ctx, main, n, false)
	if errors.Is(err, errPaused) {
		return Result{}, false, nil // nothing is compared and nothing is written down as compared
	}
	if err != nil {
		return fail(err)
	}

	// The kept rows are brought up to block n.
	var built int64
	if err := tx.QueryRowContext(ctx, `SELECT n FROM expected.built`).Scan(&built); err != nil {
		return fail(err)
	}
	if built > n { // the Auditor's copy has lost blocks: build again from what it holds
		if err := clearRows(ctx, tx, kept); err != nil {
			return fail(err)
		}
		built = 0
	}
	unworked, err := a.writeRows(ctx, tx, kept, built, n, nil)
	if err != nil {
		return fail(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE expected.built SET n = $1`, n); err != nil {
		return fail(err)
	}

	diffs, err := a.against(ctx, tx, kept, own, view)
	if err != nil {
		return fail(err)
	}
	diffs = append(diffs, unworkable(unworked, n)...)
	sortDifferences(diffs)
	res = Result{Blocks: n, Waiting: int64(len(view.waiting)), Differences: diffs}
	loss, err := a.lossAtEnd(ctx, tx, kept, n, view, diffs)
	if err != nil {
		return fail(err)
	}
	rootMain, rootAuditor := view.roots(own)
	if fresh, err = a.record(ctx, tx, kindQuick, n, view.newest(n), rootMain, rootAuditor, diffs, false, loss); err != nil {
		return fail(err)
	}
	// A block that was only arriving is held by the next comparison; one that still is not has been lost.
	was, err := unheld(ctx, tx)
	if err != nil {
		return fail(err)
	}
	if view.beyond != was {
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.unheld_receipts (n) VALUES ($1)`, view.beyond); err != nil {
			return fail(err)
		}
	}
	if was > n {
		if err := a.wentBack(ctx, tx, n+1); err != nil {
			return fail(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	// The records that were lost are back: a hold for them ends after a full check, which need not wait an hour.
	if len(diffs) == 0 {
		waits, err := a.waitsForCheck(ctx)
		if err != nil {
			return fail(err)
		}
		if waits {
			a.askFullCheck()
		}
	}
	return res, fresh, nil
}

// unheld is the highest block that the last quick comparison found receipted by this server and not held by it; 0
// when there is none.
func unheld(ctx context.Context, q rowQuerier) (n int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT n FROM public.unheld_receipts ORDER BY id DESC LIMIT 1`).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

func lock(ctx context.Context, tx *sql.Tx, key int) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, key)
	return err
}

func (a *Auditor) lastBlock(ctx context.Context) (n int64, err error) {
	err = a.conn.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM public.blocks`).Scan(&n)
	return n, err
}

// each runs query and calls scan for every row.
func each(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// head is the columns of one block, without its envelope.
type head struct {
	code     []byte // the code column
	caseRef  sql.NullString
	caseSeq  sql.NullInt64
	actionID sql.NullString
	alg      sql.NullString
}

// ownHeads is the Auditor's blocks 1 to n; the block numbered i is at place i-1. A place with no code is a block
// the copy does not hold.
func (a *Auditor) ownHeads(ctx context.Context, n int64) ([]head, error) {
	own := make([]head, n)
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var i int64
		var h head
		if err := rows.Scan(&i, &h.code, &h.caseRef, &h.caseSeq, &h.actionID, &h.alg); err != nil {
			return err
		}
		own[i-1] = h
		return nil
	}, `SELECT n, code, case_ref, case_seq, action_id, alg FROM public.blocks WHERE n BETWEEN 1 AND $1`, n)
	if err != nil {
		return nil, fmt.Errorf("read own blocks: %w", err)
	}
	return own, nil
}

// mainBlock is one row of the main server's ledger_blocks.
type mainBlock struct {
	n int64
	head
	sum      []byte // SHA-256 of the envelope; nil when there is none
	envelope []byte // kept only for a block the Auditor does not hold
}

// mainView is the main database as it was at one moment.
type mainView struct {
	blocks   []*mainBlock // place i-1 for block i up to the Auditor's last; nil when missing
	extra    []*mainBlock // a number below 1, or a number used twice
	waiting  []*mainBlock // above the Auditor's last block, in number order
	rows     map[string]*rowSet
	shape    []Difference // what is wrong with the tables themselves
	read     bool         // ledger_blocks could be read
	receipts []ledger.Receipt
	// beyond is the highest receipt with this server's signature for a block that it does not hold; 0 when none.
	beyond int64
	erased []string // the fingerprints in erased_files
}

// newest is the number of the newest block of the ledger in either copy; n is the Auditor's last.
func (v *mainView) newest(n int64) int64 {
	for _, b := range v.waiting {
		n = max(n, b.n)
	}
	return n
}

// roots are the Merkle roots of both copies at the size of the Auditor's (SDS §5.3 step 3).
func (v *mainView) roots(own []head) (rootMain, rootAuditor []byte) {
	right := make([][]byte, len(own))
	for i := range own {
		right[i] = own[i].code
	}
	r := merkle.Root(right)
	rootAuditor = r[:]
	if v.read {
		m := merkle.Root(v.leaves())
		rootMain = m[:]
	}
	return rootMain, rootAuditor
}

// leaves are the codes worked out from the main server's envelopes, one place for each of the Auditor's blocks.
func (v *mainView) leaves() [][]byte {
	out := make([][]byte, len(v.blocks))
	for i, b := range v.blocks {
		if b != nil {
			out[i] = b.sum
		}
	}
	return out
}

// readMain reads the main database in one read-only snapshot. n is the Auditor's last block: envelopes above it
// are kept. With hashHere every envelope is brought over and hashed here; without it the main database works out
// the codes (SDS §5.3, the quick comparison).
//
// The search path and the settings that change how a value is written are fixed here, so that nothing set on the
// main database can show the Auditor something else.
func (a *Auditor) readMain(ctx context.Context, main *sql.DB, n int64, hashHere bool) (*mainView, error) {
	// Asked just before the snapshot is taken: a check that began before a window opened does not read the update.
	if _, open, err := a.openWindow(ctx); err != nil {
		return nil, err
	} else if open {
		return nil, errPaused
	}
	tx, err := main.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("main database: %w", err)
	}
	defer tx.Rollback() // read only: nothing to keep
	if err := fixSettings(ctx, tx); err != nil {
		return nil, fmt.Errorf("main database: %w", err)
	}
	v := &mainView{blocks: make([]*mainBlock, n), rows: map[string]*rowSet{}}
	if v.shape, err = protection(ctx, tx); err != nil {
		return nil, fmt.Errorf("main database: %w", err)
	}

	ok, err := v.ledgerTable(ctx, tx, tableBlocks)
	if err != nil {
		return nil, fmt.Errorf("main database: %w", err)
	}
	if ok {
		v.read = true
		sum, envelope := `sha256(envelope)`, fmt.Sprintf(`CASE WHEN n > %d OR n < 1 THEN envelope END`, n)
		if hashHere {
			sum, envelope = `NULL::bytea`, `envelope`
		}
		err = each(ctx, tx, func(rows *sql.Rows) error {
			b := &mainBlock{}
			if err := rows.Scan(&b.n, &b.sum, &b.code, &b.caseRef, &b.caseSeq, &b.actionID, &b.alg, &b.envelope); err != nil {
				return err
			}
			if hashHere && b.envelope != nil {
				s := sha256.Sum256(b.envelope)
				b.sum = s[:]
			}
			switch {
			case b.n > n:
				v.waiting = append(v.waiting, b)
				return nil
			case b.n >= 1 && v.blocks[b.n-1] == nil:
				v.blocks[b.n-1] = b
			default:
				v.extra = append(v.extra, b)
			}
			b.envelope = nil // one block at a time: not held in memory
			return nil
		}, `SELECT coalesce(n, 0), `+sum+`, code, case_ref, case_seq, action_id, alg, `+envelope+` FROM public.ledger_blocks ORDER BY n`)
		if err != nil {
			return nil, fmt.Errorf("main database: read blocks: %w", err)
		}
	}

	ok, err = v.ledgerTable(ctx, tx, tableReceipts)
	if err != nil {
		return nil, fmt.Errorf("main database: %w", err)
	}
	if ok {
		receipts, unread, err := readReceipts(ctx, tx)
		if err != nil {
			return nil, err
		}
		v.receipts, v.shape = receipts, append(v.shape, unread...)
	}

	for _, t := range workingTables {
		ok, err := v.table(ctx, tx, t.name)
		if err != nil {
			return nil, fmt.Errorf("main database: %w", err)
		}
		if !ok {
			continue
		}
		if v.rows[t.name], err = readRows(ctx, tx, "public", t.name, t.caseColumn, t.keyColumn); err != nil {
			return nil, fmt.Errorf("main database: %w", err)
		}
	}
	ok, err = v.table(ctx, tx, tableErased)
	if err != nil {
		return nil, fmt.Errorf("main database: %w", err)
	}
	if ok {
		if err := each(ctx, tx, func(rows *sql.Rows) error {
			var sha []byte
			if err := rows.Scan(&sha); err != nil {
				return err
			}
			v.erased = append(v.erased, hex.EncodeToString(sha))
			return nil
		}, `SELECT sha256 FROM public.erased_files`); err != nil {
			return nil, fmt.Errorf("main database: read the erased files: %w", err)
		}
	}
	return v, nil
}

// unexplained reports each row of erased_files that no erasure order in the Auditor's own blocks explains. The
// account of the web server may add such a row, and the nightly copy then says nothing of the loss of that file. A
// row of a file that no case names holds the whole ledger, as it has no case (scope).
//
// The blocks are read after the rows of the main database: an order is receipted before cms-server erase writes a
// row, so no honest row is ahead of them.
//
// Only the full check looks, as it reads every block anyway: the comparison has 60 seconds (FR-AUD-10).
//
// limit: once a file has been erased, the full check reads every block once more for this. An unexplained row is
// reported within the hour, not within seconds.
func (a *Auditor) unexplained(ctx context.Context, rows []string) ([]Difference, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	named, unread := a.namedFiles(ctx)
	if named == nil {
		return nil, unread
	}
	if unread != nil { // the rows of what such a block names are reported
		log.Printf("cms-auditor: comparison: %v", unread)
	}
	var diffs []Difference
	for _, sha := range rows {
		f := named[sha]
		if f.removable {
			continue
		}
		refs := f.cases
		if len(refs) == 0 {
			refs = []string{""}
		}
		for _, ref := range refs {
			diffs = append(diffs, Difference{Table: tableErased, Key: sha, Case: ref, What: whatAdded,
				Found: "no erasure order explains the row"})
		}
	}
	return diffs, nil
}

// fixSettings fixes, for this transaction only, what decides the meaning of a name and the text of a value.
func fixSettings(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT set_config('search_path', 'pg_catalog', true),
		set_config('TimeZone', 'UTC', true), set_config('DateStyle', 'ISO, YMD', true),
		set_config('bytea_output', 'hex', true), set_config('row_security', 'off', true),
		set_config('statement_timeout', '0', true), set_config('lock_timeout', '0', true),
		set_config('idle_in_transaction_session_timeout', '0', true)`)
	return err
}

// protection names each add-only table of the main database whose triggers or rights are not as the migrations
// left them (FR-LED-03). A change that nobody has used yet is found here, before a record is changed.
func protection(ctx context.Context, tx *sql.Tx) ([]Difference, error) {
	gaps, err := db.Unprotected(ctx, tx, db.MainAddOnly, true)
	if err != nil {
		return nil, err
	}
	var out []Difference // one for a table; gaps are in the order of the tables
	for _, g := range gaps {
		if last := len(out) - 1; last >= 0 && out[last].Table == g.Table {
			out[last].Found += "; " + g.What
			continue
		}
		out = append(out, Difference{Table: g.Table, What: whatChanged, Field: "protection", Right: "add-only", Found: g.What})
	}
	return out, nil
}

// table tells whether public.name is an ordinary table that this account can read in full. When it is not, the
// reason is a difference: a view, or a rule that hides rows, can show the Auditor a clean copy.
func (v *mainView) table(ctx context.Context, tx *sql.Tx, name string) (bool, error) {
	var kind string
	var rowSecurity, mayRead bool
	err := tx.QueryRowContext(ctx, `SELECT relkind::text, relrowsecurity, has_table_privilege(oid, 'SELECT')
		FROM pg_catalog.pg_class WHERE oid = to_regclass($1)`, "public."+name).Scan(&kind, &rowSecurity, &mayRead)
	found := ""
	switch {
	case errors.Is(err, sql.ErrNoRows):
		found = "no table"
	case err != nil:
		return false, fmt.Errorf("table %s: %w", name, err)
	case kind != "r":
		found = "not an ordinary table (relkind " + kind + ")"
	case rowSecurity:
		found = "row-level security"
	case !mayRead:
		found = "the Auditor may not read it"
	default:
		return true, nil
	}
	v.shape = append(v.shape, Difference{Table: name, What: whatChanged, Field: "table", Right: "a table", Found: found})
	return false, nil
}

// ledgerTable is table, and then the columns of a ledger table.
func (v *mainView) ledgerTable(ctx context.Context, tx *sql.Tx, name string) (bool, error) {
	if ok, err := v.table(ctx, tx, name); !ok || err != nil {
		return false, err
	}
	got, err := columns(ctx, tx, "public."+name)
	if err != nil {
		return false, err
	}
	diffs := compareRows(name, &rowSet{columns: ledgerColumns[name]}, &rowSet{columns: got})
	v.shape = append(v.shape, diffs...)
	return len(diffs) == 0, nil
}

// columns gives the columns of a table and their types.
func columns(ctx context.Context, tx *sql.Tx, table string) (map[string]string, error) {
	out := map[string]string{}
	err := each(ctx, tx, func(rows *sql.Rows) error {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return err
		}
		out[name] = typ
		return nil
	}, `SELECT attname, format_type(atttypid, atttypmod) FROM pg_catalog.pg_attribute
		WHERE attrelid = to_regclass($1) AND attnum > 0 AND NOT attisdropped`, table)
	if err != nil {
		return nil, fmt.Errorf("columns of %s: %w", table, err)
	}
	return out, nil
}

// row is one working row, each value as the database writes it in JSON.
type row struct {
	caseRef, key string
	values       map[string]json.RawMessage
}

type rowSet struct {
	columns map[string]string
	rows    map[[2]string]row // by case and key
	twice   []row             // a second row with the same case and key
	unread  int               // rows with a value that cannot be read
}

func readRows(ctx context.Context, tx *sql.Tx, schema, table, caseColumn, keyColumn string) (*rowSet, error) {
	s := &rowSet{rows: map[[2]string]row{}}
	var err error
	if s.columns, err = columns(ctx, tx, schema+"."+table); err != nil {
		return nil, err
	}
	err = each(ctx, tx, func(rows *sql.Rows) error {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		var r row
		if err := json.Unmarshal(raw, &r.values); err != nil {
			// A value nested deeper than can be read: the row is a difference, not the end of the comparison.
			log.Printf("cms-auditor: a row of %s.%s cannot be read: %v", schema, table, err)
			s.unread++
			return nil
		}
		if caseColumn != "" {
			r.caseRef = text(r.values[caseColumn])
		}
		if keyColumn != "" {
			r.key = strings.TrimPrefix(text(r.values[keyColumn]), `\x`) // a bytea is written as \x and hex
		}
		id := [2]string{r.caseRef, r.key}
		if _, ok := s.rows[id]; ok {
			s.twice = append(s.twice, r)
		} else {
			s.rows[id] = r
		}
		return nil
	}, `SELECT to_jsonb(r)::text FROM `+schema+`.`+table+` r`)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", table, err)
	}
	return s, nil
}

// text is a JSON value as it is shown: text as it is, anything else as JSON.
func text(v json.RawMessage) string {
	switch {
	case v == nil:
		return noColumn
	case string(v) == "null":
		return noValue
	}
	var s string
	if v[0] == '"' && json.Unmarshal(v, &s) == nil {
		return s
	}
	return string(v)
}

// compareRows names the rows and columns of found that are not as in want.
func compareRows(table string, want, found *rowSet) []Difference {
	var out []Difference
	// The columns themselves: added, taken away, renamed or of another type.
	for _, name := range union(want.columns, found.columns) {
		right, have := want.columns[name], found.columns[name]
		if right != have {
			out = append(out, Difference{Table: table, What: whatChanged, Field: name,
				Right: cmp.Or(right, noColumn), Found: cmp.Or(have, noColumn)})
		}
	}
	whole := func(r row, what string) Difference {
		return Difference{Table: table, Case: r.caseRef, Key: r.key, What: what}
	}
	for id, w := range want.rows {
		f, ok := found.rows[id]
		if !ok {
			out = append(out, whole(w, whatMissing))
			continue
		}
		for name := range want.columns {
			if !bytes.Equal(w.values[name], f.values[name]) {
				d := whole(w, whatChanged)
				d.Field, d.Right, d.Found = name, text(w.values[name]), text(f.values[name])
				out = append(out, d)
			}
		}
	}
	for id, f := range found.rows {
		if _, ok := want.rows[id]; !ok {
			out = append(out, whole(f, whatAdded))
		}
	}
	for _, f := range found.twice {
		out = append(out, whole(f, whatAdded))
	}
	if found.unread > 0 {
		out = append(out, Difference{Table: table, What: whatChanged, Field: fieldRecord})
	}
	return out
}

func union(a, b map[string]string) []string {
	var out []string
	for k := range a {
		out = append(out, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	return out
}

// against compares the main database as read with the Auditor's blocks (own) and the rows built from them in
// schema. The blocks above the Auditor's last are judged, and the rows of those that pass are expected too; they
// are taken back again, so that only the Auditor's own blocks stay in schema.
func (a *Auditor) against(ctx context.Context, tx *sql.Tx, schema string, own []head, v *mainView) ([]Difference, error) {
	diffs := slices.Clone(v.shape)
	var good []ledger.Block
	if v.read {
		diffs = append(diffs, compareBlocks(own, v)...)
		var more []Difference
		var err error
		if good, more, err = a.judgeWaiting(ctx, own, v.waiting); err != nil {
			return nil, err
		}
		diffs = append(diffs, more...)
		receipts, err := a.receiptDiffs(ctx, own, v)
		if err != nil {
			return nil, err
		}
		diffs = append(diffs, receipts...)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT waiting`); err != nil {
		return nil, err
	}
	if len(good) > 0 {
		n := int64(len(own))
		bad, err := a.writeRows(ctx, tx, schema, n, n, good)
		if err != nil {
			return nil, err
		}
		// A block of the Auditor's own copy is named by whoever wrote the rows of that copy.
		bad = slices.DeleteFunc(bad, func(b ledger.Block) bool { return b.N <= n })
		diffs = append(diffs, unworkable(bad, n)...)
	}
	if err := fixSettings(ctx, tx); err != nil {
		return nil, err
	}
	for _, t := range workingTables {
		found := v.rows[t.name]
		if found == nil {
			continue // already a difference of the table itself
		}
		want, err := readRows(ctx, tx, schema, t.name, t.caseColumn, t.keyColumn)
		if err != nil {
			return nil, err
		}
		diffs = append(diffs, compareRows(t.name, want, found)...)
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT waiting`); err != nil {
		return nil, err
	}
	sortDifferences(diffs)
	return diffs, nil
}

func sortDifferences(diffs []Difference) {
	slices.SortFunc(diffs, func(a, b Difference) int {
		return cmp.Or(cmp.Compare(a.Table, b.Table), cmp.Compare(a.Block, b.Block), cmp.Compare(a.Case, b.Case),
			cmp.Compare(a.Key, b.Key), cmp.Compare(a.Field, b.Field), cmp.Compare(a.What, b.What),
			cmp.Compare(a.Right, b.Right), cmp.Compare(a.Found, b.Found))
	})
}

// compareBlocks names the blocks of the main server that are not the Auditor's. The two Merkle trees are walked
// from the root down to the blocks whose bytes differ (SDS §4); the other blocks have their columns compared.
func compareBlocks(own []head, v *mainView) []Difference {
	right := make([][]byte, len(own))
	for i := range own {
		right[i] = own[i].code
	}
	leaves := v.leaves()
	changed := map[int]bool{}
	for _, i := range merkle.Diff(right, leaves) {
		changed[i] = true
	}
	var out []Difference
	for i, w := range own {
		d := Difference{Table: tableBlocks, Block: int64(i + 1), Case: w.caseRef.String, What: whatChanged}
		f := v.blocks[i]
		switch {
		case f == nil || changed[i] && f.sum == nil:
			d.What = whatMissing
			out = append(out, d)
		case changed[i]:
			// The two codes, never the envelope itself.
			d.Field, d.Right, d.Found = "envelope", hex.EncodeToString(w.code), hex.EncodeToString(f.sum)
			out = append(out, d)
		default:
			out = append(out, compareHeads(d, w, f.head)...)
		}
	}
	for _, f := range v.extra {
		out = append(out, Difference{Table: tableBlocks, Block: f.n, Case: f.caseRef.String, What: whatAdded,
			Found: hex.EncodeToString(f.sum)})
	}
	return out
}

// compareHeads names the columns of found that are not those of right. d names the block.
func compareHeads(d Difference, right, found head) []Difference {
	number := func(n sql.NullInt64) sql.NullString {
		return sql.NullString{String: strconv.FormatInt(n.Int64, 10), Valid: n.Valid}
	}
	code := func(c []byte) sql.NullString { return sql.NullString{String: hex.EncodeToString(c), Valid: c != nil} }
	var out []Difference
	for _, c := range []struct {
		field        string
		right, found sql.NullString
	}{
		{"code", code(right.code), code(found.code)},
		{"case_ref", right.caseRef, found.caseRef},
		{"case_seq", number(right.caseSeq), number(found.caseSeq)},
		{"action_id", right.actionID, found.actionID},
		{"alg", right.alg, found.alg},
	} {
		if c.right != c.found {
			d.Field, d.Right, d.Found = c.field, noValue, noValue
			if c.right.Valid {
				d.Right = c.right.String
			}
			if c.found.Valid {
				d.Found = c.found.String
			}
			out = append(out, d)
		}
	}
	return out
}

func headOf(b ledger.Block) head {
	return head{
		code:     b.Code[:],
		caseRef:  sql.NullString{String: b.CaseRef, Valid: b.CaseRef != ""},
		caseSeq:  sql.NullInt64{Int64: b.CaseSeq, Valid: b.CaseSeq != 0},
		actionID: sql.NullString{String: b.ActionID, Valid: true},
		alg:      sql.NullString{String: b.Alg, Valid: true},
	}
}

// judgeWaiting applies checks 1 to 5 of SDS §3.6 to the main server's blocks above the Auditor's last. It
// returns those that pass. The first that fails, and every block after it, is one that was added: nothing can be
// judged on top of a block that is refused.
func (a *Auditor) judgeWaiting(ctx context.Context, own []head, waiting []*mainBlock) (good []ledger.Block, diffs []Difference, err error) {
	if len(waiting) == 0 {
		return nil, nil, nil
	}
	lists, err := a.lists.Loaded(ctx)
	if err != nil {
		return nil, nil, err
	}
	n := int64(len(own))
	var last [32]byte
	if n > 0 {
		copy(last[:], own[n-1].code)
	}
	noCase, err := a.blocksOf(ctx, `case_ref IS NULL AND n <= $1 ORDER BY n`, n)
	if err != nil {
		return nil, nil, err
	}
	// A stored record that cannot be worked out must not end the comparison (M6 A1).
	noCase, h := usable(noCase)
	prior := map[string][]ledger.Block{}
	used := map[string]bool{} // one-time IDs of the waiting blocks
	refused := false
	for _, w := range waiting {
		var b ledger.Block
		e, parseErr := ledger.ParseEnvelope(w.envelope)
		if parseErr == nil {
			b, parseErr = ledger.NewBlock(e)
		}
		ok := !refused && parseErr == nil && w.n == n+1 && b.N == n+1 && e.Prev == last && !used[b.ActionID]
		// The database is asked about both below, and cannot be asked about any text (M6 A5).
		ok = ok && (b.CaseRef == "" || cases.ValidRef(b.CaseRef)) && !strings.ContainsRune(b.ActionID, 0)
		if ok {
			var earlier bool
			if err := a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.blocks WHERE action_id = $1 AND n <= $2)`,
				b.ActionID, len(own)).Scan(&earlier); err != nil {
				return nil, nil, err
			}
			ok = !earlier
		}
		if ok && b.CaseRef != "" {
			if _, read := prior[b.CaseRef]; !read {
				if prior[b.CaseRef], err = a.blocksOf(ctx, `case_ref = $1 AND n <= $2 ORDER BY case_seq`, b.CaseRef, len(own)); err != nil {
					return nil, nil, err
				}
			}
			ok = b.CaseSeq == int64(len(prior[b.CaseRef]))+1
		}
		if ok {
			_, err := a.judge(ctx, a.conn, noCase, h, func() (*workflow.CaseSoFar, error) { return caseSoFar(prior[b.CaseRef]) },
				b, e, lists)
			if err != nil && !errors.Is(err, ErrRefused) {
				return nil, nil, err
			}
			ok = err == nil
		}
		if !ok {
			refused = true
			diffs = append(diffs, Difference{Table: tableBlocks, Block: w.n, Case: cmp.Or(b.CaseRef, w.caseRef.String),
				What: whatAdded, Found: hex.EncodeToString(w.sum)})
			continue
		}
		diffs = append(diffs, compareHeads(Difference{Table: tableBlocks, Block: w.n, Case: b.CaseRef, What: whatChanged},
			headOf(b), w.head)...)
		good = append(good, b)
		n, last, used[b.ActionID] = b.N, b.Code, true
		if b.CaseRef == "" {
			noCase = append(noCase, b)
			noCase, h = usable(noCase)
		} else {
			prior[b.CaseRef] = append(prior[b.CaseRef], b)
		}
	}
	return good, diffs, nil
}

// blocksOf reads the Auditor's blocks that match where, with their number, case and envelope.
func (a *Auditor) blocksOf(ctx context.Context, where string, args ...any) ([]ledger.Block, error) {
	return blocksIn(ctx, a.conn, where, args...)
}

// blocksIn is blocksOf read with q, for a caller that holds a transaction.
func blocksIn(ctx context.Context, q querier, where string, args ...any) ([]ledger.Block, error) {
	var out []ledger.Block
	err := each(ctx, q, func(rows *sql.Rows) error {
		var b ledger.Block
		if err := rows.Scan(&b.N, &b.CaseRef, &b.Envelope); err != nil {
			return err
		}
		out = append(out, b)
		return nil
	}, `SELECT n, coalesce(case_ref, ''), envelope FROM public.blocks WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read own blocks: %w", err)
	}
	return out, nil
}

// writeRows brings the rows in schema from block from to block to of the Auditor's own blocks, followed by
// waiting. Only the cases with a new block are read, one case at a time. bad are the blocks whose rows cannot be
// worked out or stored (attempt): the rows of all the others are written.
func (a *Auditor) writeRows(ctx context.Context, tx *sql.Tx, schema string, from, to int64,
	waiting []ledger.Block) (bad []ledger.Block, err error) {
	if _, err := tx.ExecContext(ctx, `SELECT set_config('search_path', $1, true)`, schema); err != nil {
		return nil, err
	}
	moreOf := map[string][]ledger.Block{}
	var moreCases []string
	var moreUsers []ledger.Block
	for _, b := range waiting {
		if b.CaseRef == "" {
			moreUsers = append(moreUsers, b)
			continue
		}
		if moreOf[b.CaseRef] == nil {
			moreCases = append(moreCases, b.CaseRef)
		}
		moreOf[b.CaseRef] = append(moreOf[b.CaseRef], b)
	}

	var newUsers bool
	if err := a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.blocks WHERE case_ref IS NULL AND n > $1 AND n <= $2)`,
		from, to).Scan(&newUsers); err != nil {
		return nil, err
	}
	if newUsers || len(moreUsers) > 0 {
		noCase, err := a.blocksOf(ctx, `case_ref IS NULL AND n <= $1 ORDER BY n`, to)
		if err != nil {
			return nil, err
		}
		if bad, err = writeUsers(ctx, tx, append(noCase, moreUsers...)); err != nil {
			return nil, fmt.Errorf("expected rows: %w", err)
		}
	}

	var one []ledger.Block // the blocks of the case being read
	write := func() error {
		if len(one) == 0 {
			return nil
		}
		ref := one[0].CaseRef
		one = append(one, moreOf[ref]...)
		delete(moreOf, ref)
		first, err := writeCase(ctx, tx, one, from)
		bad = append(bad, first...)
		one = one[:0]
		return err
	}
	err = each(ctx, a.conn, func(rows *sql.Rows) error {
		var b ledger.Block
		if err := rows.Scan(&b.N, &b.CaseRef, &b.Envelope); err != nil {
			return err
		}
		if len(one) > 0 && one[0].CaseRef != b.CaseRef {
			if err := write(); err != nil {
				return err
			}
		}
		one = append(one, b)
		return nil
	}, `SELECT n, case_ref, envelope FROM public.blocks WHERE n <= $2 AND case_ref IN
		(SELECT case_ref FROM public.blocks WHERE n > $1 AND n <= $2 UNION SELECT unnest($3::text[]))
		ORDER BY case_ref, case_seq`, from, to, moreCases)
	if err == nil {
		err = write()
	}
	if err != nil {
		return nil, fmt.Errorf("expected rows: %w", err)
	}
	for _, ref := range moreCases { // cases the Auditor holds no block of yet
		if blocks := moreOf[ref]; blocks != nil {
			first, err := writeCase(ctx, tx, blocks, from)
			if err != nil {
				return nil, fmt.Errorf("expected rows: %w", err)
			}
			bad = append(bad, first...)
		}
	}
	return bad, nil
}

// writeUsers writes the users of the blocks of no case. When that fails, the blocks are taken one by one and those
// that cannot be taken are left out and returned.
//
// limit: then the users are worked out again for each block.
func writeUsers(ctx context.Context, tx *sql.Tx, blocks []ledger.Block) (bad []ledger.Block, err error) {
	why, err := attempt(ctx, tx, func() error { return users.WriteRows(ctx, tx, blocks) })
	if err != nil || why == nil {
		return nil, err
	}
	var good []ledger.Block
	for _, b := range blocks {
		next := append(slices.Clip(good), b)
		why, err := attempt(ctx, tx, func() error { return users.WriteRows(ctx, tx, next) })
		if err != nil {
			return nil, err
		}
		if why != nil {
			log.Printf("cms-auditor: the rows of record %d cannot be worked out: %v", b.N, why)
			bad = append(bad, b)
			continue
		}
		good = next
	}
	return bad, nil
}

// writeCase writes the rows of the blocks of one case above from. When that fails, the rows are written block by
// block as far as they can be, and the first block that cannot be taken is returned: the later ones rest on it.
func writeCase(ctx context.Context, tx *sql.Tx, blocks []ledger.Block, from int64) ([]ledger.Block, error) {
	why, err := attempt(ctx, tx, func() error { return workflow.WriteRows(ctx, tx, blocks, from) })
	if err != nil || why == nil {
		return nil, err
	}
	done := from
	for i, b := range blocks {
		why, err := attempt(ctx, tx, func() error { return workflow.WriteRows(ctx, tx, blocks[:i+1], done) })
		if err != nil {
			return nil, err
		}
		if why != nil {
			log.Printf("cms-auditor: the rows of record %d cannot be worked out: %v", b.N, why)
			return blocks[i : i+1], nil
		}
		done = max(done, b.N)
	}
	return nil, nil
}

// attempt runs do under a savepoint. why is not nil when what do works on cannot be worked out or stored: what do
// wrote is then taken back and tx goes on. err is a fault of the run itself (the connection, the time limit).
func attempt(ctx context.Context, tx *sql.Tx, do func() error) (why, err error) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT record`); err != nil {
		return nil, err
	}
	why = do()
	if why == nil {
		_, err = tx.ExecContext(ctx, `RELEASE SAVEPOINT record`)
		return nil, err
	}
	// A database error other than of the values (22), a constraint (23) or a limit (54) is a fault.
	var pg *pgconn.PgError
	if ctx.Err() != nil || errors.As(why, &pg) && !slices.Contains([]string{"22", "23", "54"}, pg.Code[:2]) {
		return nil, why
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT record; RELEASE SAVEPOINT record`); err != nil {
		return nil, errors.Join(why, err)
	}
	return why, nil
}

// unworkable names the blocks whose rows cannot be worked out. One of the Auditor's own, up to n, is in its copy
// for good. One above n waits on the main server and counts as added.
func unworkable(blocks []ledger.Block, n int64) []Difference {
	var out []Difference
	for _, b := range blocks {
		d := Difference{Table: tableBlocks, Block: b.N, Case: b.CaseRef, What: whatUnworkable, Field: fieldRecord}
		if b.N > n {
			d.What = whatAdded
		}
		out = append(out, d)
	}
	return out
}

// usable gives the history of the blocks of no case, and the blocks it rests on: one that cannot be worked out is
// left out.
func usable(blocks []ledger.Block) ([]ledger.Block, users.History) {
	h, err := users.HistoryOf(blocks)
	if err == nil {
		return blocks, h
	}
	var good []ledger.Block
	h = users.History{}
	for _, b := range blocks {
		next := append(slices.Clip(good), b)
		if got, err := users.HistoryOf(next); err == nil {
			good, h = next, got
		} else {
			log.Printf("cms-auditor: record %d cannot be worked out: %v", b.N, err)
		}
	}
	return good, h
}

func clearRows(ctx context.Context, tx *sql.Tx, schema string) error {
	for _, t := range workingTables {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+schema+`.`+t.name); err != nil {
			return err
		}
	}
	return nil
}
