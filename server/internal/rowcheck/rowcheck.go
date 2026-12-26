// Package rowcheck writes the rows that blocks of the ledger give and compares them with the rows of a database.
// The Auditor server's comparison and the restore drill of the main server both use it. It holds no key and no
// code of the Auditor server: the main server may be built with it (FR-AUD-01).
package rowcheck

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
	"github.com/jackc/pgx/v5/pgconn"
)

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

// The values of a difference.
const (
	TableBlocks = "ledger_blocks"

	Changed = "changed"
	Missing = "missing"
	Added   = "added"
	// Unworkable is a record in the Auditor's own copy whose rows cannot be worked out or stored. It was taken and
	// nothing can restore it, so it is alerted and holds the whole ledger once.
	Unworkable = "unworkable"
	// FieldRecord marks a difference of a record whose rows cannot be worked out: it holds the whole ledger.
	FieldRecord = "record"

	NoValue  = "(no value)"
	NoColumn = "(no column)"
)

// Table is one of them: its name and the columns that hold the case and the key of a row.
type Table struct{ Name, CaseColumn, KeyColumn string }

// Tables are the tables of the main database that are built from its blocks.
var Tables = []Table{
	{"cases", "case_ref", ""},
	{"case_files", "case_ref", "sha256"},
	{"items", "case_ref", "mark"},
	{"users", "", "user_id"},
}

// Each runs query and calls scan for every row.
func Each(ctx context.Context, q interface {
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

// FixSettings fixes, for this transaction only, what decides the meaning of a name and the text of a value.
func FixSettings(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT set_config('search_path', 'pg_catalog', true),
		set_config('TimeZone', 'UTC', true), set_config('DateStyle', 'ISO, YMD', true),
		set_config('bytea_output', 'hex', true), set_config('row_security', 'off', true),
		set_config('statement_timeout', '0', true), set_config('lock_timeout', '0', true),
		set_config('idle_in_transaction_session_timeout', '0', true)`)
	return err
}

// Columns gives the columns of a table and their types.
func Columns(ctx context.Context, tx *sql.Tx, table string) (map[string]string, error) {
	out := map[string]string{}
	err := Each(ctx, tx, func(rows *sql.Rows) error {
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

// RowSet is one table as read: its columns and its rows.
type RowSet struct {
	Columns map[string]string // by name, the type
	Rows    map[[2]string]row // by case and key
	twice   []row             // a second row with the same case and key
	unread  int               // rows with a value that cannot be read
}

func ReadRows(ctx context.Context, tx *sql.Tx, schema, table, caseColumn, keyColumn string) (*RowSet, error) {
	s := &RowSet{Rows: map[[2]string]row{}}
	var err error
	if s.Columns, err = Columns(ctx, tx, schema+"."+table); err != nil {
		return nil, err
	}
	err = Each(ctx, tx, func(rows *sql.Rows) error {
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
			r.caseRef = shown(r.values[caseColumn])
		}
		if keyColumn != "" {
			r.key = strings.TrimPrefix(shown(r.values[keyColumn]), `\x`) // a bytea is written as \x and hex
		}
		id := [2]string{r.caseRef, r.key}
		if _, ok := s.Rows[id]; ok {
			s.twice = append(s.twice, r)
		} else {
			s.Rows[id] = r
		}
		return nil
	}, `SELECT to_jsonb(r)::text FROM `+schema+`.`+table+` r`)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", table, err)
	}
	return s, nil
}

// shown is a JSON value as it is shown: text as it is, anything else as JSON.
func shown(v json.RawMessage) string {
	switch {
	case v == nil:
		return NoColumn
	case string(v) == "null":
		return NoValue
	}
	var s string
	if v[0] == '"' && json.Unmarshal(v, &s) == nil {
		return s
	}
	return string(v)
}

// CompareRows names the rows and columns of found that are not as in want.
func CompareRows(table string, want, found *RowSet) []Difference {
	var out []Difference
	// The columns themselves: added, taken away, renamed or of another type.
	for _, name := range union(want.Columns, found.Columns) {
		right, have := want.Columns[name], found.Columns[name]
		if right != have {
			out = append(out, Difference{Table: table, What: Changed, Field: name,
				Right: cmp.Or(right, NoColumn), Found: cmp.Or(have, NoColumn)})
		}
	}
	whole := func(r row, what string) Difference {
		return Difference{Table: table, Case: r.caseRef, Key: r.key, What: what}
	}
	for id, w := range want.Rows {
		f, ok := found.Rows[id]
		if !ok {
			out = append(out, whole(w, Missing))
			continue
		}
		for name := range want.Columns {
			if !bytes.Equal(w.values[name], f.values[name]) {
				d := whole(w, Changed)
				d.Field, d.Right, d.Found = name, shown(w.values[name]), shown(f.values[name])
				out = append(out, d)
			}
		}
	}
	for id, f := range found.Rows {
		if _, ok := want.Rows[id]; !ok {
			out = append(out, whole(f, Added))
		}
	}
	for _, f := range found.twice {
		out = append(out, whole(f, Added))
	}
	if found.unread > 0 {
		out = append(out, Difference{Table: table, What: Changed, Field: FieldRecord})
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

func Sort(diffs []Difference) {
	slices.SortFunc(diffs, func(a, b Difference) int {
		return cmp.Or(cmp.Compare(a.Table, b.Table), cmp.Compare(a.Block, b.Block), cmp.Compare(a.Case, b.Case),
			cmp.Compare(a.Key, b.Key), cmp.Compare(a.Field, b.Field), cmp.Compare(a.What, b.What),
			cmp.Compare(a.Right, b.Right), cmp.Compare(a.Found, b.Found))
	})
}

// WriteUsers writes the users of the blocks of no case. When that fails, the blocks are taken one by one and those
// that cannot be taken are left out and returned.
//
// limit: then the users are worked out again for each block.
func WriteUsers(ctx context.Context, tx *sql.Tx, blocks []ledger.Block) (bad []ledger.Block, err error) {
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

// WriteCase writes the rows of the blocks of one case above from. When that fails, the rows are written block by
// block as far as they can be, and the first block that cannot be taken is returned: the later ones rest on it.
func WriteCase(ctx context.Context, tx *sql.Tx, blocks []ledger.Block, from int64) ([]ledger.Block, error) {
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

// BadBlocks names the blocks whose rows cannot be worked out. One of the Auditor's own, up to n, is in its copy
// for good. One above n waits on the main server and counts as added.
func BadBlocks(blocks []ledger.Block, n int64) []Difference {
	var out []Difference
	for _, b := range blocks {
		d := Difference{Table: TableBlocks, Block: b.N, Case: b.CaseRef, What: Unworkable, Field: FieldRecord}
		if b.N > n {
			d.What = Added
		}
		out = append(out, d)
	}
	return out
}
