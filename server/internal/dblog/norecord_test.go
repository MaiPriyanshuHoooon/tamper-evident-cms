package dblog_test

// D-50 (FR-ALR-02): a write by cms_app to a table that only a ledger action may
// change is expected only in a database transaction that also inserts a block
// into ledger_blocks. Without one it is a command alert, whatever the tool calls
// itself.
//
// The tables, from the migrations and the code (every write of the server to
// them is in the transaction of a block: cases.Register, workflow.Apply,
// users.Save, secrets.SealNew):
//
//	cases, case_files, items, users, item_secrets
//
// Not among them, written without a block in ordinary work: user_secrets,
// sessions, sign_ins, audit_queue, drafts, pending_actions, files,
// file_uploads, receipts, revocation_lists. ledger_blocks alone is left to the
// block checks.
//
// Interface fixed by these tests (no new exported name):
//   - POST /dblog raises the alert (AlertCommand, one for each database
//     session) when the records show that the transaction was committed.
//   - (*Auditor).CheckLog judges by the Auditor's clock a transaction whose end
//     has not arrived: within 60 seconds of its write it is alerted, unless a
//     block was inserted in it. A restart of the Auditor does not forget it.
//   - A transaction that was rolled back changed nothing: no alert. So also one
//     that a failed command aborted, or whose session ended without COMMIT.
//   - Alert.Lines holds the write.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

// The logging of newCluster.
const csvLogging = " -c logging_collector=on -c log_destination=csvlog -c log_connections=on" +
	" -c log_disconnections=on -c log_statement=all -c log_file_mode=0600" +
	" -c log_parameter_max_length=0 -c log_rotation_age=0 -c log_rotation_size=0"

// seededCluster is newCluster with one row in each case table and one user,
// written while the log was off, so that a write by hand changes a real row.
func seededCluster(t *testing.T) *cluster {
	t.Helper()
	c := newCluster(t)
	c.stop(t)
	c.start(t, "")
	const sum = `decode(repeat('ab', 32), 'hex')`
	c.run(t, c.socket("postgres", "cms"),
		`SET session_replication_role = replica`,
		`INSERT INTO ledger_blocks VALUES (1, NULL, NULL, 'seed-1', 'SHA-256', `+sum+`, '\x7b7d')`,
		`INSERT INTO users VALUES ('u-an', 'Analyst Rao', 'analyst', `+sum+`, 'SHA-256', true, 1)`,
		`INSERT INTO cases (case_ref, registered_on, unit, io, offence, exam_required, fir_no, fir_date, police_station,
			sections, court, pending_before_2024_07_01, priority_requested, priority_reason, status, last_block)
			VALUES ('1/2026', '2026-12-10', 'Cyber Crime Unit', 'u-io', 'Cheating', 'Extract chats', '123/2026',
			'2026-12-01', 'Central PS', '{BNS 318}', 'CJM Court', false, 'urgent', 'Custody', 'registered', 1)`,
		`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
			VALUES (decode(repeat('ef', 32), 'hex'), 'SHA-256', 1, 'application/pdf', repeat('ef', 32), now())`,
		`INSERT INTO case_files VALUES ('1/2026', NULL, `+sum+`, 'SHA-256', 'other', 'a.pdf')`,
		`INSERT INTO items (case_ref, mark, type, type_fields, seal_no, seized_on, seized_place, seized_by,
			condition_seized, lock_held, status, last_block)
			VALUES ('1/2026', 'M-1', 'mobile', '{}', 'S-1001', '2026-12-10T09:30:00Z', 'Residence', 'SI Kumar', '{}',
			false, 'registered', 1)`)
	c.stop(t)
	if err := os.RemoveAll(c.logs); err != nil {
		t.Fatal(err)
	}
	c.start(t, csvLogging)
	return c
}

// nowSite is newSite with the Auditor's clock at the time of the real log.
func nowSite(t *testing.T, logDir string) *site {
	t.Helper()
	s := newSite(t, logDir)
	s.clk.T = time.Now().UTC()
	s.restartAuditor()
	return s
}

// overdue lets more than 60 seconds pass and has the Auditor look at its log.
func (s *site) overdue() {
	s.t.Helper()
	s.advance(61 * time.Second)
	if err := s.aud.CheckLog(context.Background()); err != nil {
		s.t.Fatalf("CheckLog: %v", err)
	}
}

// hand is one database session of a person who holds the password of cms_app.
type hand struct {
	t    *testing.T
	db   *sql.DB
	conn *sql.Conn
}

// handBlocks numbers the blocks inserted by hand.
var handBlocks atomic.Int64

func (c *cluster) hand(t *testing.T, tool string) *hand {
	t.Helper()
	db := c.open(t, program(c.socket("cms_app", "cms"), tool))
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h := &hand{t: t, db: db, conn: conn}
	t.Cleanup(h.close)
	return h
}

func (h *hand) close() {
	h.conn.Close()
	h.db.Close()
}

func (h *hand) run(statements ...string) {
	h.t.Helper()
	for _, q := range statements {
		if _, err := h.conn.ExecContext(context.Background(), q); err != nil {
			h.t.Fatalf("%s: %v", q, err)
		}
	}
}

// message sends several statements as one simple query: one record in the log.
func (h *hand) message(q string) {
	h.t.Helper()
	if _, err := h.conn.ExecContext(context.Background(), q, pgx.QueryExecModeSimpleProtocol); err != nil {
		h.t.Fatalf("%s: %v", q, err)
	}
}

func (h *hand) fails(q string) {
	h.t.Helper()
	if _, err := h.conn.ExecContext(context.Background(), q); err == nil {
		h.t.Fatalf("%s succeeded, want refused", q)
	}
}

// block inserts a block with the statement that package ledger writes.
func (h *hand) block() {
	h.t.Helper()
	n := handBlocks.Add(1)
	if _, err := h.conn.ExecContext(context.Background(),
		`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		1000+n, nil, nil, fmt.Sprintf("hand-%d", n), "SHA-256", make([]byte, 32), []byte("{}")); err != nil {
		h.t.Fatal(err)
	}
}

const (
	change     = `UPDATE cases SET offence = 'Theft' WHERE case_ref = '1/2026'`
	changeBack = `UPDATE cases SET offence = 'Cheating' WHERE case_ref = '1/2026'`
)

var tempTables = []string{
	`CREATE TEMPORARY TABLE cases (LIKE public.cases INCLUDING ALL) ON COMMIT DROP`,
	`CREATE TEMPORARY TABLE case_files (LIKE public.case_files INCLUDING ALL) ON COMMIT DROP`,
	`CREATE TEMPORARY TABLE items (LIKE public.items INCLUDING ALL) ON COMMIT DROP`,
}

type byHandCase struct {
	name string
	do   func(h, other *hand)
}

// sessions runs each case in its own database session of one cluster, named by
// its program name, sends the log and returns the command alerts of each.
func sessions(t *testing.T, cases []byHandCase) (got func(i int) []auditor.Alert) {
	t.Helper()
	c := seededCluster(t)
	s := nowSite(t, c.logs)
	for i, tc := range cases {
		t.Log(tc.name)
		h, other := c.hand(t, fmt.Sprintf("cms-server-%02d", i)), c.hand(t, "cms-server-other")
		tc.do(h, other)
		h.close()
		other.close()
	}
	c.stop(t)
	s.forward()
	s.overdue()
	all := s.commandAlerts()
	return func(i int) []auditor.Alert {
		return slices.DeleteFunc(slices.Clone(all), func(a auditor.Alert) bool {
			return len(a.Lines) == 0 || a.Lines[0].Program != fmt.Sprintf("cms-server-%02d", i)
		})
	}
}

// inTx runs the statements in one committed transaction.
func inTx(statements ...string) func(h, other *hand) {
	return func(h, _ *hand) {
		h.run("BEGIN")
		h.run(statements...)
		h.run("COMMIT")
	}
}

func TestLiveAlert_ChangeWithoutALedgerRecord_FR_ALR_02(t *testing.T) {
	t.Parallel()
	alone := func(statements ...string) func(h, other *hand) {
		return func(h, _ *hand) { h.run(statements...) }
	}
	cases := []byHandCase{
		{"changed and changed back, each on its own", alone(change, changeBack)},
		{"changed and changed back in one transaction", inTx(change, changeBack)},
		// Every table that only a ledger action may change.
		{"update of items", inTx(`UPDATE items SET seal_no = 'S-9999' WHERE mark = 'M-1'`)},
		{"update of users", inTx(`UPDATE users SET active = false WHERE user_id = 'u-an'`)},
		{"insert into users", inTx(`INSERT INTO users SELECT (jsonb_populate_record(u, '{"user_id":"u-x"}')).* FROM users u WHERE u.user_id = 'u-an'`)},
		{"insert into cases", inTx(`INSERT INTO cases SELECT (jsonb_populate_record(c, '{"case_ref":"2/2026"}')).* FROM cases c WHERE c.case_ref = '1/2026'`)},
		{"insert into case_files", inTx(`INSERT INTO case_files SELECT case_ref, mark, decode(repeat('ef', 32), 'hex'), alg, kind, 'b.pdf' FROM case_files WHERE name = 'a.pdf'`)},
		{"insert into items", inTx(`INSERT INTO items SELECT (jsonb_populate_record(i, '{"mark":"M-2"}')).* FROM items i WHERE i.mark = 'M-1'`)},
		{"insert into item_secrets", inTx(`INSERT INTO item_secrets (case_ref, mark, registration, key_id, nonce, ciphertext)
			VALUES ('1/2026', 'M-1', 1, 'k', '\x000000000000000000000000', '\x00')`)},
		// Other ways to write the same.
		{"schema and capitals", inTx(`update ONLY public.Cases SET offence = 'Theft'`)},
		{"quoted table name", inTx(`UPDATE "cases" SET offence = 'Theft'`)},
		{"quoted name after the schema", inTx(`UPDATE public."items" SET seal_no = 'S-9999'`)},
		{"a comment inside", inTx(`UPDATE /* ledger_blocks */ cases SET offence = 'Theft'`)},
		{"a write inside WITH", inTx(`WITH x AS (UPDATE cases SET offence = 'Theft' RETURNING 1) SELECT count(*) FROM x`)},
		{"one message with its own COMMIT", func(h, _ *hand) { h.message("BEGIN; " + change + "; COMMIT") }},
		{"END for COMMIT", func(h, _ *hand) { h.run("BEGIN", change, "END") }},
		// A block elsewhere gives no cover.
		{"a block in the transaction before", func(h, _ *hand) {
			h.run("BEGIN")
			h.block()
			h.run("COMMIT", change)
		}},
		{"a block in the transaction after", func(h, _ *hand) {
			h.run("BEGIN", change, "COMMIT", "BEGIN")
			h.block()
			h.run("COMMIT")
		}},
		{"a block after COMMIT AND CHAIN", func(h, _ *hand) {
			h.run("BEGIN", change, "COMMIT AND CHAIN")
			h.block()
			h.run("COMMIT")
		}},
		{"a block of another session", func(h, other *hand) {
			h.run("BEGIN", `UPDATE items SET seal_no = 'S-9999'`)
			other.run("BEGIN")
			other.block()
			other.run("COMMIT")
			h.run("COMMIT")
		}},
		{"the block rolled back to a savepoint", func(h, _ *hand) {
			h.run("BEGIN", change, "SAVEPOINT s")
			h.block()
			h.run("ROLLBACK TO SAVEPOINT s", "COMMIT")
		}},
		{"an insert into ledger_blocks that inserts nothing", inTx(change,
			`INSERT INTO ledger_blocks SELECT * FROM ledger_blocks WHERE false`)},
		// The private tables of the check on opening a case cover only themselves.
		{"the public table beside the temporary ones", inTx(append(slices.Clone(tempTables),
			`UPDATE public.cases SET offence = 'Theft'`)...)},
		{"users beside the temporary tables", inTx(append(slices.Clone(tempTables),
			`UPDATE users SET active = false`)...)},
		{"temporary tables of an earlier transaction", func(h, _ *hand) {
			h.run("BEGIN")
			h.run(tempTables...)
			h.run("COMMIT", "BEGIN", change, "COMMIT")
		}},
		{"a table with no temporary table of its name", inTx(tempTables[0], `UPDATE items SET seal_no = 'S-9999'`)},
		// With public searched first, the plain name is the public table again.
		{"search_path moved after the temporary tables", inTx(append(slices.Clone(tempTables),
			`SET LOCAL search_path = public, pg_temp`, `UPDATE cases SET offence = 'Theft'`)...)},
		{"search_path moved before the transaction", func(h, _ *hand) {
			h.run("SET search_path = public, pg_temp", "BEGIN")
			h.run(tempTables...)
			h.run(change, "COMMIT")
		}},
	}
	got := sessions(t, cases)
	for i, tc := range cases {
		a := got(i)
		if len(a) != 1 {
			t.Errorf("%s: %d command alerts, want 1", tc.name, len(a))
			continue
		}
		if text := strings.ToLower(commands(a[0].Lines)); a[0].Lines[0].Account != "cms_app" ||
			!strings.Contains(text, "update ") && !strings.Contains(text, "insert ") {
			t.Errorf("%s: the alert does not hold the write: %+v", tc.name, a[0].Lines)
		}
	}
}

func TestLiveAlert_ChangeWithALedgerRecordIsQuiet_FR_ALR_02(t *testing.T) {
	t.Parallel()
	cases := []byHandCase{
		// As the server writes: the rows first, then the block.
		{"the write, then the block", func(h, _ *hand) {
			h.run("BEGIN", change)
			h.block()
			h.run("COMMIT")
		}},
		{"the block, then the write", func(h, _ *hand) {
			h.run("BEGIN")
			h.block()
			h.run(change, "COMMIT")
		}},
		{"a block alone", func(h, _ *hand) { h.block() }},
		{"rolled back", func(h, _ *hand) { h.run("BEGIN", change, "ROLLBACK") }},
		{"aborted by a failed command", func(h, _ *hand) {
			h.run("BEGIN", change)
			h.fails(`SELECT 1/0`)
			h.run("COMMIT") // PostgreSQL rolls back
		}},
		{"the session ended without COMMIT", func(h, _ *hand) { h.run("BEGIN", change) }},
		{"the temporary tables of the check on opening a case", func(h, _ *hand) {
			h.run("BEGIN", pathLine)
			h.run(tempTables...)
			h.run(`INSERT INTO cases SELECT * FROM public.cases`, `INSERT INTO case_files SELECT * FROM public.case_files`,
				`INSERT INTO items SELECT * FROM public.items`, `UPDATE cases SET offence = 'x'`, "COMMIT")
		}},
		{"tables written without a ledger action", func(h, _ *hand) {
			const sum = `decode(repeat('cd', 32), 'hex')`
			h.run(`INSERT INTO audit_queue (event) VALUES ('{}')`,
				`UPDATE user_secrets SET totp_last_step = 1`,
				`UPDATE sessions SET last_seen = now()`, `DELETE FROM sessions`,
				`INSERT INTO sign_ins (user_id, at, ip) VALUES ('u-an', now(), '10.0.0.5')`,
				`UPDATE drafts SET updated_at = now()`, `DELETE FROM drafts`, `DELETE FROM pending_actions`,
				`INSERT INTO files (sha256, alg, size, media_type, path, stored_at) SELECT `+sum+`, 'SHA-256', 1,
					'application/pdf', repeat('cd', 32), now()`,
				`INSERT INTO file_uploads (sha256, user_id, uploaded_at) VALUES (`+sum+`, 'u-an', now())`,
				`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES (1, 'SHA-256', `+sum+`, now(), '\x00', false)`,
				`INSERT INTO revocation_lists (sha256, alg, issuer, issued_on, body) VALUES (`+sum+`, 'SHA-256', 'x', now(), '\x00')`)
		}},
	}
	got := sessions(t, cases)
	for i, tc := range cases {
		if a := got(i); len(a) != 0 {
			t.Errorf("%s: %d command alerts, want none: %q", tc.name, len(a), commands(a[0].Lines))
		}
	}
}

// send sends what the log holds now, while the sessions stay open.
func (s *site) send(c *cluster) {
	s.t.Helper()
	c.flushed(s.t)
	s.forward()
}

func (s *site) wantAlerts(want int, when string) {
	s.t.Helper()
	if got := s.commandAlerts(); len(got) != want {
		s.t.Fatalf("%s: %d command alerts, want %d: %+v", when, len(got), want, got)
	}
}

// The records of one transaction may arrive in two requests.
func TestLiveAlert_TransactionSentInTwoParts_FR_ALR_02(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		first, second func(h *hand)
		alerts        int
	}{
		"the write, then COMMIT": {
			func(h *hand) { h.run("BEGIN", change) },
			func(h *hand) { h.run("COMMIT") }, 1},
		"the write, then the block": {
			func(h *hand) { h.run("BEGIN", change) },
			func(h *hand) { h.block(); h.run("COMMIT") }, 0},
		"the block, then the write": {
			func(h *hand) { h.run("BEGIN"); h.block() },
			func(h *hand) { h.run(change, "COMMIT") }, 0},
		"the temporary tables, then the rows": {
			func(h *hand) { h.run("BEGIN", pathLine); h.run(tempTables...) },
			func(h *hand) { h.run(`INSERT INTO cases SELECT * FROM public.cases`, "COMMIT") }, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := seededCluster(t)
			s := nowSite(t, c.logs)
			h := c.hand(t, "cms-server")
			tc.first(h)
			s.send(c)
			s.wantAlerts(0, "the transaction is still open")
			tc.second(h)
			s.send(c)
			s.overdue()
			s.wantAlerts(tc.alerts, "after the second part")
		})
	}
}

// A sender that is stopped, or a transaction that is held open, hides nothing:
// the open transaction is judged by the Auditor's clock.
func TestLiveAlert_OpenTransactionIsJudgedInTheEnd_FR_ALR_02(t *testing.T) {
	t.Parallel()
	for name, restart := range map[string]bool{"the Auditor keeps running": false, "the Auditor is restarted": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := seededCluster(t)
			s := nowSite(t, c.logs)
			h := c.hand(t, "cms-server")
			h.run("BEGIN", change)
			s.send(c) // nothing more is ever sent
			s.advance(10 * time.Second)
			if err := s.aud.CheckLog(context.Background()); err != nil {
				t.Fatal(err)
			}
			s.wantAlerts(0, "10 seconds after the write")
			if restart {
				s.restartAuditor()
			}
			s.overdue()
			s.wantAlerts(1, "more than 60 seconds after the write")
			if got := commands(s.commandAlerts()[0].Lines); !strings.Contains(got, "UPDATE cases") {
				t.Errorf("the alert does not hold the write: %q", got)
			}
			s.overdue()
			s.wantAlerts(1, "the same transaction")
		})
	}
}
