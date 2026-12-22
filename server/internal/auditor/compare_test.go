package auditor_test

// F6.3 (FR-AUD-10, SDS §5.3 "Quick comparison"): every 30 seconds the Auditor
// compares the working tables and recalculated block codes of the main database
// with its own copy; a difference, or no finished comparison for 60 seconds, is
// an alert.
//
// Interface:
//
//	(*Auditor).Compare(ctx, main *sql.DB) (Result, error)
//	  One comparison. main is signed in as cms_auditor_ro. It returns an error when
//	  it could not finish; such a run is not a finished comparison. A difference is
//	  no error: it is in Result, and its alert is stored before Compare returns.
//	(*Auditor).CheckOverdue(ctx) error
//	  Raises the alert when no comparison has finished for more than 60 seconds by
//	  the Auditor's clock, counted from the last finished comparison stored, or from
//	  New when none is stored. It does not wait for a running Compare.
//	(*Auditor).Watch(ctx, main *sql.DB, tick <-chan time.Time)
//	  The loop of cms-auditor. On each tick, by the Auditor's clock: compare when 30
//	  seconds have passed since the last start and none is running; run the full
//	  check at the first tick and then each hour (F6.4); CheckOverdue always,
//	  also while a comparison hangs. It returns when ctx ends.
//	(*Auditor).Alerts(ctx) ([]Alert, error), oldest first.
//	Result{Blocks int64; Waiting int64; Differences []Difference}
//	  Blocks is the Auditor's own last number; Waiting counts the main server's blocks above it.
//	Alert{No int64; Time time.Time; Kind string; Differences []Difference}
//	  Kind is AlertMismatch ("mismatch") or AlertNoComparison ("no_comparison").
//	Difference{Table, Case, Key, Field, What, Right, Found string; Block int64}: see pinpoint_test.go.
//	Auditor database, add-only (SDS §2.5): checks(..., kind, blocks, root_main,
//	  root_auditor, result, ...) with kind "quick" or "full" and result "match" or
//	  "mismatch" (a run that did not finish leaves no "match"), and alerts.

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// mainDump reads the blocks and working tables of the main database.
func mainDump(t *testing.T, s *site) []string {
	t.Helper()
	var out []string
	for _, name := range append([]string{"ledger_blocks", "receipts", "audit_queue"}, workingTables...) {
		rows, err := s.main.Query(`SELECT r::text FROM public.` + name + ` r ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			out = append(out, name+" "+v)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	return out
}

func TestCompare_HonestMainMatches_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	before := mainDump(t, s)
	res := s.compare(t)
	if len(res.Differences) != 0 || res.Waiting != 0 || res.Blocks != int64(len(s.c.Blocks)) {
		t.Fatalf("Compare = %+v, want no difference, nothing waiting, %d blocks", res, len(s.c.Blocks))
	}
	if got := s.alerts(t); len(got) != 0 {
		t.Fatalf("alerts = %+v, want none", got)
	}
	var matches int
	if err := s.admin.QueryRow(`SELECT count(*) FROM checks WHERE kind = 'quick' AND result = 'match' AND blocks = $1`,
		len(s.c.Blocks)).Scan(&matches); err != nil || matches != 1 {
		t.Fatalf("stored quick comparisons that matched = %d (%v), want 1", matches, err)
	}
	if !slices.Equal(before, mainDump(t, s)) {
		t.Fatal("the comparison changed the main database")
	}
}

// SDS §5.3 step 1 and 5: blocks above the Auditor's own last number are waiting,
// and the rows they give are expected.
func TestCompare_BlocksNotYetReceiptedAreWaiting_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	ordinary(s.c)
	s.loadMain(t)
	// Held back: the last steps of case A (reseal, keep) and the whole of case B.
	s.deliverFirst(t, len(s.c.Blocks)-3)
	res := s.compare(t)
	if len(res.Differences) != 0 || res.Waiting != 3 || res.Blocks != int64(len(s.c.Blocks)-3) {
		t.Fatalf("Compare = %+v, want no difference and 3 waiting", res)
	}
	if got := s.alerts(t); len(got) != 0 {
		t.Fatalf("alerts = %+v, want none", got)
	}
}

// A block the Auditor stored as late (no revocation list of its own was current
// when it was saved) is an honest block: replaying it must not fail.
func TestCompare_LateBlocksAreNotAMismatch_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	// The Auditor's only list ends 30 s after the start. The main server has a newer one.
	pki := audittest.NewPKI(t)
	pki.FirstListUntil(audittest.Time.Add(30 * time.Second))
	u, admin := audittest.NewDB(t)
	e := envWith(t, u, admin, dbtest.As(t, u, "cms_auditor"), pki)
	s.env, s.c = e, e.chain(t)
	s.aud = auditor.New(e.svc, e.key, s.clk.Now, pki.Pool)
	e.load(t, s.c)
	audittest.StoreList(t, s.main, pki.List(audittest.Time))
	preamble := len(s.c.Blocks)
	s.c.At = audittest.Time.Add(40 * time.Second)
	s.c.Case(caseA, audittest.Registered)
	s.loadMain(t)
	e.deliver(t, s.c.Blocks[preamble], s.c.At, s.c.At, true)
	s.clean(t)
}

// Every column of every working table, changed one at a time.
func TestCompare_FindsEveryChangedColumn_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	one := map[string]string{ // the row that each mutation changes
		"cases":      `case_ref = '318/2026'`,
		"case_files": `case_ref = '318/2026' AND kind = 'request_letter'`,
		"items":      `case_ref = '318/2026' AND mark = 'M-1'`,
		"users":      `user_id = 'u-an'`,
	}
	// Constraints that a person with full control would drop first.
	for _, q := range []string{
		`ALTER TABLE cases DROP CONSTRAINT cases_priority_requested_check, DROP CONSTRAINT cases_priority_approved_check,
		   DROP CONSTRAINT cases_fir_pair, DROP CONSTRAINT cases_gd_pair, DROP CONSTRAINT cases_order_pair, DROP CONSTRAINT cases_due_pair`,
		`ALTER TABLE case_files DROP CONSTRAINT case_files_kind_check, DROP CONSTRAINT case_files_alg_check`,
		`ALTER TABLE items DROP CONSTRAINT items_type_check`,
		`ALTER TABLE users DROP CONSTRAINT users_role_check, DROP CONSTRAINT users_cert_alg_check`,
	} {
		s.tamper(t, q)
	}
	// By the type of the column.
	change := map[string]string{
		"text":                     `coalesce(%[1]s, '') || 'x'`,
		"boolean":                  `NOT %[1]s`,
		"bigint":                   `%[1]s - 1`,
		"date":                     `coalesce(%[1]s, date '2026-01-01') + 1`,
		"timestamp with time zone": `%[1]s + interval '1 second'`,
		"jsonb":                    `coalesce(%[1]s, '{}'::jsonb) || '{"x": 1}'::jsonb`,
		"ARRAY":                    `array_append(%[1]s, 'x')`,
		"bytea":                    `sha256(%[1]s)`,
	}
	for _, table := range workingTables {
		rows, err := s.main.Query(`SELECT column_name, data_type FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 ORDER BY ordinal_position`, table)
		if err != nil {
			t.Fatal(err)
		}
		var cols [][2]string
		for rows.Next() {
			var c [2]string
			if err := rows.Scan(&c[0], &c[1]); err != nil {
				t.Fatal(err)
			}
			cols = append(cols, c)
		}
		rows.Close()
		if len(cols) == 0 {
			t.Fatalf("no columns of %s", table)
		}
		for _, c := range cols {
			expr, ok := change[c[1]]
			if !ok {
				t.Fatalf("%s.%s: no mutation for type %s", table, c[0], c[1])
			}
			s.tamper(t, fmt.Sprintf(`UPDATE public.%s SET %s = %s WHERE %s`, table, c[0], fmt.Sprintf(expr, c[0]), one[table]))
			if res := s.compare(t); !inTable(res, table) {
				t.Errorf("%s.%s changed: Compare = %+v, want a difference in %s", table, c[0], res.Differences, table)
			}
			restore()
		}
	}
	s.clean(t)
}

func TestCompare_FindsRowsAddedAndRemoved_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	for _, tc := range []struct{ table, query string }{
		{"cases", `DELETE FROM cases WHERE case_ref = '9/2026'`},
		{"cases", `INSERT INTO cases SELECT (json_populate_record(c, '{"case_ref": "999/2026"}')).* FROM cases c WHERE case_ref = '9/2026'`},
		{"items", `DELETE FROM items WHERE case_ref = '9/2026' AND mark = 'M-2'`},
		{"items", `INSERT INTO items SELECT (json_populate_record(i, '{"mark": "M-9"}')).* FROM items i WHERE case_ref = '9/2026' AND mark = 'M-1'`},
		{"case_files", `DELETE FROM case_files WHERE case_ref = '9/2026' AND kind = 'seizure_list'`},
		{"case_files", `INSERT INTO case_files SELECT '9/2026', NULL, decode('` + audittest.RepSHA1 + `', 'hex'), 'SHA-256', 'other', 'planted.pdf'`},
		{"users", `DELETE FROM users WHERE user_id = 'u-an2'`},
		{"users", `INSERT INTO users SELECT (json_populate_record(u, '{"user_id": "u-planted", "role": "auditor"}')).* FROM users u WHERE user_id = 'u-an'`},
	} {
		s.tamper(t, tc.query)
		if res := s.compare(t); !inTable(res, tc.table) {
			t.Errorf("%s: Compare = %+v, want a difference in %s", tc.query, res.Differences, tc.table)
		}
		restore()
	}
	s.clean(t)
}

// resigned is block b with its envelope changed and its code worked out again.
func resigned(t *testing.T, b ledger.Block, change func(e *ledger.Envelope)) ledger.Block {
	t.Helper()
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	change(&e)
	out, err := ledger.NewBlock(e)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// writeEnvelope stores the envelope and code of b over the block of the same number.
func (s *site) writeEnvelope(t *testing.T, n int64, b ledger.Block) {
	t.Helper()
	s.tamper(t, `UPDATE ledger_blocks SET envelope = $2, code = $3 WHERE n = $1`, n, b.Envelope, b.Code[:])
}

func TestCompare_FindsEveryChangeToTheBlocks_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	last := len(s.c.Blocks)
	mid, other := s.c.Blocks[midBlock], s.c.Blocks[otherBlock]
	later := resigned(t, mid, func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) })

	s.tamper(t, `ALTER TABLE ledger_blocks DROP CONSTRAINT ledger_blocks_alg_check`)
	for name, do := range map[string]func(){
		"envelope only": func() {
			s.tamper(t, `UPDATE ledger_blocks SET envelope = $2 WHERE n = $1`, mid.N, later.Envelope)
		},
		"code only": func() {
			s.tamper(t, `UPDATE ledger_blocks SET code = sha256(code) WHERE n = $1`, mid.N)
		},
		"envelope and code together": func() { s.writeEnvelope(t, mid.N, later) },
		"another signature": func() {
			s.writeEnvelope(t, mid.N, resigned(t, mid, func(e *ledger.Envelope) {
				e.Signatures = []ledger.Signature{s.pki.Sign(audittest.TL.Cert, e.Signatures[0].By, e.Content)}
			}))
		},
		"case_ref column":                 func() { s.tamper(t, `UPDATE ledger_blocks SET case_ref = '999/2026' WHERE n = $1`, mid.N) },
		"case_seq column":                 func() { s.tamper(t, `UPDATE ledger_blocks SET case_seq = 99 WHERE n = $1`, mid.N) },
		"action_id column":                func() { s.tamper(t, `UPDATE ledger_blocks SET action_id = 'x' WHERE n = $1`, mid.N) },
		"alg column":                      func() { s.tamper(t, `UPDATE ledger_blocks SET alg = 'MD5' WHERE n = $1`, mid.N) },
		"a block removed from the middle": func() { s.tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, mid.N) },
		"the last block removed":          func() { s.tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, last) },
		"two blocks swapped": func() {
			s.writeEnvelope(t, other.N, mid)
			s.writeEnvelope(t, mid.N, other)
		},
		"a block added without a signature": func() {
			forged := s.c.Make(s.c.Session(audittest.Actor{ID: "u-nobody", Role: audittest.IO.Role}, caseA, "comment.added",
				map[string]any{"text": "planted"}))
			insertMainBlock(t, replica{s, t}, forged)
		},
		"a block added with another officer's key": func() {
			signed := s.c.DSC(audittest.LM, caseB, "case.accepted", audittest.AcceptData())
			signed.Signatures = []ledger.Signature{s.pki.Sign(audittest.TL.Cert, audittest.LM.ID, signed.Content)}
			insertMainBlock(t, replica{s, t}, s.c.Make(signed))
			s.tamper(t, `UPDATE cases SET status = 'accepted', priority_approved = 'urgent' WHERE case_ref = $1`, caseB)
		},
		"a block added after a gap": func() {
			e := s.c.Next(s.c.DSC(audittest.LM, caseB, "case.accepted", audittest.AcceptData()))
			e.N += 3
			insertMainBlock(t, replica{s, t}, s.c.Block(e))
		},
	} {
		do()
		if res := s.compare(t); !inTable(res, "ledger_blocks") {
			t.Errorf("%s: Compare = %+v, want a difference in ledger_blocks", name, res.Differences)
		}
		restore()
	}
	s.clean(t)
}

// replica inserts with triggers off.
type replica struct {
	s *site
	t *testing.T
}

func (r replica) Exec(query string, args ...any) (sql.Result, error) {
	r.s.tamper(r.t, query, args...)
	return nil, nil
}

// SDS §5.3: table names are written with their schema, so a changed search path
// cannot show the Auditor a clean copy.
func TestCompare_IsNotRedirectedBySearchPath_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for _, q := range []string{
		`CREATE SCHEMA evil`,
		`GRANT USAGE ON SCHEMA evil TO cms_auditor_ro`,
		`CREATE TABLE evil.cases AS TABLE public.cases`,
		`GRANT SELECT ON evil.cases TO cms_auditor_ro`,
		`DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET search_path = evil, public', current_database()); END $$`,
	} {
		if _, err := s.main.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.tamper(t, `UPDATE public.cases SET offence = 'changed' WHERE case_ref = $1`, caseA)
	s.ro = dbtest.As(t, s.murl, "cms_auditor_ro") // new connections have the changed path
	if res := s.compare(t); !inTable(res, "cases") {
		t.Fatalf("Compare = %+v, want the changed row of public.cases", res.Differences)
	}
}

// An alert is stored, add-only, and raised once for one incident.
func TestCompare_AlertsOncePerIncident_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	change := func() { s.tamper(t, `UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, caseA) }

	change()
	s.compare(t)
	got := s.alerts(t)
	if len(got) != 1 || got[0].Kind != auditor.AlertMismatch || len(got[0].Differences) == 0 || got[0].No < 1 {
		t.Fatalf("alerts = %+v, want one mismatch with its differences", got)
	}
	if d := got[0].Time.Sub(s.clk.Now()); d > time.Second || d < -time.Second {
		t.Errorf("alert time = %s, want the Auditor's clock %s", got[0].Time, s.clk.Now())
	}
	for range 3 {
		s.clk.advance(30 * time.Second)
		if res := s.compare(t); len(res.Differences) == 0 {
			t.Fatal("the difference is not reported again")
		}
	}
	// A restart of the Auditor does not raise it again.
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool)
	s.compare(t)
	if n := len(s.alerts(t)); n != 1 {
		t.Fatalf("%d alerts for one incident, want 1", n)
	}
	// A further change is news.
	s.tamper(t, `UPDATE users SET role = 'lab_manager' WHERE user_id = 'u-an'`)
	s.compare(t)
	if n := len(s.alerts(t)); n != 2 {
		t.Fatalf("%d alerts after a second change, want 2", n)
	}
	// Put right and changed again is a new incident.
	restore()
	s.clean(t)
	change()
	s.compare(t)
	if n := len(s.alerts(t)); n != 3 {
		t.Fatalf("%d alerts after the change came back, want 3", n)
	}
	for _, q := range []string{`UPDATE alerts SET kind = 'x'`, `DELETE FROM alerts`, `TRUNCATE alerts CASCADE`,
		`UPDATE checks SET result = 'match'`, `DELETE FROM checks`, `TRUNCATE checks CASCADE`} {
		for name, conn := range map[string]interface {
			Exec(string, ...any) (sql.Result, error)
		}{"superuser": s.admin, "cms_auditor": s.svc} {
			if _, err := conn.Exec(q); err == nil {
				t.Errorf("%s as %s succeeded: the table is add-only", q, name)
			}
		}
	}
}

func TestOverdue_NoComparisonFor60Seconds_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	overdue := func(want int, when string) {
		t.Helper()
		if err := s.aud.CheckOverdue(context.Background()); err != nil {
			t.Fatalf("CheckOverdue: %v", err)
		}
		if got := ofKind(s.alerts(t), auditor.AlertNoComparison); len(got) != want {
			t.Fatalf("%s: %d no-comparison alerts, want %d", when, len(got), want)
		}
	}
	s.clk.advance(59 * time.Second)
	overdue(0, "59 s after the start")
	s.clk.advance(2 * time.Second)
	overdue(1, "61 s after the start with no comparison")
	s.clk.advance(time.Minute)
	overdue(1, "a minute later, the same silence")

	s.clean(t)
	s.clk.advance(59 * time.Second)
	overdue(1, "59 s after a comparison")
	s.clk.advance(2 * time.Second)
	overdue(2, "61 s after the last comparison")

	// The time of the last comparison is stored: a restart does not forget it.
	s.clean(t)
	s.clk.advance(2 * time.Minute)
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool)
	overdue(3, "after a restart, two minutes after the last comparison")
}

// A comparison that cannot finish is no comparison.
func TestCompare_FailedRunDoesNotCount_FR_AUD_10(t *testing.T) {
	t.Parallel()
	for name, breakIt := range map[string]func(t *testing.T, s *site){
		"main database cannot be reached": func(t *testing.T, s *site) {
			s.ro = dbtest.As(t, dbtest.WithDatabase(t, s.murl, "cms_no_such_database"), "cms_auditor_ro")
		},
		"right to read a table taken away": func(t *testing.T, s *site) {
			if _, err := s.main.Exec(`REVOKE SELECT ON items FROM cms_auditor_ro`); err != nil {
				t.Fatal(err)
			}
		},
		"a table removed": func(t *testing.T, s *site) {
			if _, err := s.main.Exec(`ALTER TABLE users RENAME TO users_hidden`); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			breakIt(t, s)
			s.clk.advance(30 * time.Second)
			res, err := s.aud.Compare(context.Background(), s.ro)
			if err == nil && len(res.Differences) == 0 {
				t.Fatalf("Compare = %+v, nil: it must not report a match", res)
			}
			var matches int
			if err := s.admin.QueryRow(`SELECT count(*) FROM checks WHERE result = 'match'`).Scan(&matches); err != nil || matches != 0 {
				t.Fatalf("stored matches = %d (%v), want 0", matches, err)
			}
			if err == nil {
				return // reported as a difference instead, which raised its own alert
			}
			s.clk.advance(31 * time.Second)
			if err := s.aud.CheckOverdue(context.Background()); err != nil {
				t.Fatal(err)
			}
			if n := len(ofKind(s.alerts(t), auditor.AlertNoComparison)); n != 1 {
				t.Fatalf("%d no-comparison alerts, want 1", n)
			}
		})
	}
}

// silentServer accepts connections and never answers: a main database that hangs.
func silentServer(t *testing.T) (url string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var held []net.Conn
	go func() {
		defer close(done)
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			held = append(held, c)
		}
	}()
	t.Cleanup(func() {
		l.Close()
		<-done
		for _, c := range held {
			c.Close()
		}
	})
	return "postgres://cms_auditor_ro@" + l.Addr().String() + "/cms?sslmode=disable"
}

func TestOverdue_AlertsWhileAComparisonHangs_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	hung := dbtest.As(t, silentServer(t), "cms_auditor_ro")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := s.aud.Compare(ctx, hung)
		result <- err
	}()
	s.clk.advance(61 * time.Second)
	short, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if err := s.aud.CheckOverdue(short); err != nil {
		t.Fatalf("CheckOverdue while a comparison hangs: %v", err)
	}
	if n := len(ofKind(s.alerts(t), auditor.AlertNoComparison)); n != 1 {
		t.Fatalf("%d no-comparison alerts, want 1", n)
	}
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("Compare against a database that never answered returned no error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Compare did not return when its context ended")
	}
}

// watch starts the loop. until ticks it until ok is true; the Auditor's clock
// stands still unless the test moves it.
func watch(t *testing.T, s *site, mainDB *sql.DB) (until func(what string, ok func() bool)) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.aud.Watch(ctx, mainDB, ticks)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("Watch did not return when its context ended")
		}
	})
	return func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second) // only bounds a failing test
		for {
			select {
			case ticks <- s.clk.Now():
			case <-done:
				t.Fatalf("%s: Watch returned", what)
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: Watch stopped taking ticks", what)
			}
			if ok() {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: did not happen", what)
			}
			time.Sleep(20 * time.Millisecond) // polling another goroutine
		}
	}
}

func (s *site) countRows(t *testing.T, where string) int {
	t.Helper()
	return count(t, s.admin, where)
}

// The exit condition of F6.3: a changed row is found within 30 seconds.
func TestWatch_FindsAChangedRowWithin30Seconds_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	until := watch(t, s, s.ro)
	until("the first comparison", func() bool { return s.countRows(t, `checks WHERE kind = 'quick'`) > 0 })
	s.tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
	s.clk.advance(30 * time.Second)
	until("the alert", func() bool { return len(ofKind(s.alerts(t), auditor.AlertMismatch)) == 1 })
}

func TestWatch_AlertsWhenTheMainDatabaseNeverAnswers_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	until := watch(t, s, dbtest.As(t, silentServer(t), "cms_auditor_ro"))
	until("the first tick", func() bool { return true })
	s.clk.advance(61 * time.Second)
	until("the alert", func() bool { return len(ofKind(s.alerts(t), auditor.AlertNoComparison)) == 1 })
}

// Blocks that reach the Auditor while it compares are not a false alarm (SDS §5.3 step 5).
func TestCompare_BlocksArrivingMeanwhileAreNoFalseAlarm_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	ordinary(s.c)
	s.loadMain(t)
	start := len(s.c.Blocks) - 20
	s.deliverFirst(t, start)
	s.clock.T = audittest.Time
	received := make(chan error, 1)
	go func() {
		for _, b := range s.c.Blocks[start:] {
			if _, err := s.a.Receive(context.Background(), b.Envelope, audittest.Time); err != nil {
				received <- err
				return
			}
		}
		received <- nil
	}()
	for done := false; !done; {
		s.clean(t)
		select {
		case err := <-received:
			if err != nil {
				t.Fatal(err)
			}
			done = true
		default:
		}
	}
	s.clean(t)
	if got := s.alerts(t); len(got) != 0 {
		t.Fatalf("alerts = %+v", got)
	}
	if got := s.compare(t).Blocks; got != int64(len(s.c.Blocks)) {
		t.Fatalf("Blocks = %d, want %d", got, len(s.c.Blocks))
	}
}
