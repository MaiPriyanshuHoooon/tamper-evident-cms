package auditor_test

// The findings A1 to A11 of the security audit of M6 (docs/08-reviews/M6-auditor.md).

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// poisoned is a user whose name no database can store.
var poisoned = audittest.Actor{ID: "u-new", Role: auth.Analyst, Cert: 90}

// poison adds a proposal and a confirmation of such a user to the chain, and gives the two blocks.
func (s *site) poison() []ledger.Block {
	s.c.At = s.clk.Now()
	n := len(s.c.Blocks)
	s.c.Confirm(audittest.LM, s.c.Propose(audittest.SA, poisoned, "A\x00B", true))
	return s.c.Blocks[n:]
}

// A1: a signed record that cannot be stored, put into the main database, is a difference. The comparison still
// finds what else was changed, and once it is put right the holds can end.
func TestCompare_ASignedRecordThatCannotBeStoredDoesNotEndTheComparison_M6_A1(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	n := len(s.c.Blocks)
	for _, b := range s.poison() {
		insertMainBlock(t, s.main, b)
	}
	s.tamper(t, changeSeal, caseA)
	res, err := s.aud.Compare(context.Background(), s.ro)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if !inTable(res, "ledger_blocks") || !inTable(res, "items") {
		t.Fatalf("differences %+v, want the added blocks and the changed item", res.Differences)
	}
	s.wantHeld(t, "", caseA)
	restore()
	s.c.Blocks = s.c.Blocks[:n] // the officers' next blocks follow what both servers hold
	s.clean(t)
	s.check(t)
	alert := s.holds(t)[0].Alert
	s.writeRecord(t, alert)
	s.release(t, alert)
	s.release(t, alert)
	s.wantHeld(t)
}

// A1: such a record already in the Auditor's own copy (taken before the rule) is a difference that holds the
// whole ledger once. The rest is still compared, and after a full check the officers can end the hold.
func TestCompare_AStoredRecordWhoseRowsCannotBeWrittenHoldsAndCanBeReleased_M6_A1(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for _, b := range s.poison() {
		insertMainBlock(t, s.main, b)
		asReplica(t, s.admin, func(tx *sql.Tx) {
			if _, err := tx.Exec(`INSERT INTO blocks (n, alg, code, envelope, received_at, action_id) VALUES ($1, $2, $3, $4, $5, $6)`,
				b.N, b.Alg, b.Code[:], b.Envelope, s.clk.Now(), b.ActionID); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`INSERT INTO receipts (n, alg, code, received_at, late, sig) VALUES ($1, $2, $3, $4, false, $3)`,
				b.N, b.Alg, b.Code[:], s.clk.Now()); err != nil {
				t.Fatal(err)
			}
		})
	}
	s.compare(t)
	s.wholeHeld(t)
	s.wantHeld(t, "")
	if res := s.check(t); len(res.Differences) != 1 {
		t.Fatalf("full check: %+v, want only the record that cannot be worked out", res.Differences)
	}
	// The rest is still compared.
	restore := s.backup(t)
	s.tamper(t, changeSeal, caseA)
	if res := s.compare(t); !inTable(res, "items") {
		t.Fatalf("differences %+v, want the changed item", res.Differences)
	}
	s.wantHeld(t, "", caseA)
	restore()
	s.check(t)
	for _, h := range s.holds(t) {
		s.writeRecord(t, h.Alert)
		s.release(t, h.Alert)
	}
	s.wantHeld(t)
	// It holds nothing again.
	s.check(t)
	s.compare(t)
	s.wantHeld(t)
}

// takeBlock puts a block straight into the Auditor's copy, as one stored before the rule of its texts was.
func (s *site) takeBlock(t *testing.T, b ledger.Block, received time.Time) {
	t.Helper()
	asReplica(t, s.admin, func(tx *sql.Tx) {
		if _, err := tx.Exec(`INSERT INTO blocks (n, alg, code, envelope, received_at, action_id) VALUES ($1, $2, $3, $4, $5, $6)`,
			b.N, b.Alg, b.Code[:], b.Envelope, received, b.ActionID); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO receipts (n, alg, code, received_at, late, sig) VALUES ($1, $2, $3, $4, false, $3)`,
			b.N, b.Alg, b.Code[:], received); err != nil {
			t.Fatal(err)
		}
	})
}

// A2: a stored record that the database cannot read as JSON does not stop the audit log on its way.
func TestPostEvents_AStoredRecordWithANULDoesNotStopTheAuditLog_M6_A2(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := linkTo(t, s.aud)
	n := len(s.c.Blocks)
	l.stored(t, overdueEvent(1, n)) // the first alert of an outage
	s.c.At = s.clk.Now()
	s.c.Propose(audittest.SA, poisoned, "A\x00B", true)
	s.takeBlock(t, s.c.Blocks[n], s.clk.Now())
	// The next entry looks at the records since that alert, the proposal among them.
	l.stored(t, overdueEvent(2, n+2))
	if got := len(auditLog(t, s.aud)); got != 2 {
		t.Fatalf("%d entries in the audit log, want 2", got)
	}
	// That record arrived in time, so the outage had ended.
	if got := ofKind(s.alerts(t), auditor.AlertReceiptOverdue); len(got) != 2 {
		t.Fatalf("alerts %+v, want a second one", got)
	}
}

// A2: an alert about a late record that cannot be made does not refuse the entries, and is not silent.
func TestPostEvents_AnOverdueAlertThatFailsKeepsTheEntriesAndIsAlerted_M6_A2(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if _, err := s.admin.Exec(`ALTER TABLE alerts ADD CONSTRAINT no_overdue CHECK (kind <> 'receipt_overdue') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	l := linkTo(t, s.aud)
	l.stored(t, overdueEvent(1, len(s.c.Blocks)+1))
	if got := len(auditLog(t, s.aud)); got != 1 {
		t.Fatalf("%d entries in the audit log, want 1", got)
	}
	got := ofKind(s.alerts(t), auditor.AlertAuditLog)
	if len(got) != 1 || !strings.Contains(got[0].Reason, "waited") {
		t.Fatalf("alerts %+v, want one that says the alert about the late record could not be made", got)
	}
}

// A2: an alert that names text the database cannot read as JSON does not stop the later checks.
func TestCompare_AnAlertThatNamesANULDoesNotStopTheNextCheck_M6_A2(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t) // a check that a later one is judged against
	if _, err := s.admin.Exec(`INSERT INTO alerts (time, kind, detail, after_check) VALUES ($1, 'mismatch', $2, 0)`,
		s.clk.Now(), `[{"table":"ledger_blocks","case":"1\u0000","what":"added"}]`); err != nil {
		t.Fatal(err)
	}
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	s.wantHeld(t, caseA)
	s.check(t)
}

// shaFirst sorts before every other file, so that it is the first of the files never read.
const shaFirst = "0000000000000000000000000000000000000000000000000000000000000000"

// runFor is one run that is cut off after d, and the files that have a result after it.
func (s *fileSite) runFor(t *testing.T, d time.Duration) (results map[string]int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	if _, err := s.aud.CheckFiles(ctx, s.dir); err == nil {
		t.Fatal("the run was to be cut off")
	}
	results = map[string]int{}
	rows, err := s.admin.Query(`SELECT encode(sha256, 'hex'), count(*) FROM file_checks WHERE sha256 IS NOT NULL GROUP BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var sha string
		var n int
		if err := rows.Scan(&sha, &n); err != nil {
			t.Fatal(err)
		}
		results[sha] = n
	}
	return results
}

// A3: a very large file that no record names is read after the files that the records name.
func TestCheckFiles_FilesThatNoRecordNamesAreReadLast_M6_A3(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	s.sparse(t, shaFirst, 8<<30)
	got := s.runFor(t, 3*time.Second)
	for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA} {
		if got[sha] != 1 {
			t.Errorf("results %v: the named file %s was not read", got, sha)
		}
	}
	// The named files were read, so the run counts as finished.
	var finished int
	if err := s.admin.QueryRow(`SELECT count(*) FROM file_runs WHERE state = 'finished'`).Scan(&finished); err != nil || finished != 1 {
		t.Errorf("finished runs %d (%v), want 1", finished, err)
	}
}

// A3: a run that is cut off at a large file leaves it to the end of the next run, which reads the others first.
func TestCheckFiles_TheFileWhereARunWasCutOffIsReadLast_M6_A3(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.load(t, s.c)
	s.c.Push(s.c.DSC(audittest.IO, caseA, "case.registered", withDocuments(shaFirst, audittest.PhotoABC)))
	s.load(t, s.c)
	s.put(t, audittest.PhotoABC, "abc")
	s.sparse(t, shaFirst, 8<<30)
	if got := s.runFor(t, 2*time.Second); got[audittest.PhotoABC] != 0 || got[shaFirst] != 0 {
		t.Fatalf("results %v, want the run cut off at the large file", got)
	}
	s.clk.advance(day)
	if got := s.runFor(t, 3*time.Second); got[audittest.PhotoABC] != 1 {
		t.Fatalf("results %v, want the other file read", got)
	}
}

// A3: no finished check of the files for 48 hours is an alert, also while a run does not return.
func TestWatch_NoFinishedFileCheckFor48HoursIsAlerted_M6_A3(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	// The run cannot keep a result and so never returns, as with storage that hangs.
	stop, err := s.admin.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer stop.Rollback()
	if _, err := stop.Exec(`LOCK TABLE file_checks IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s.aud.FilesDir = dir
	overdue := func() []auditor.Alert { return ofKind(s.alerts(t), auditor.AlertFilesOverdue) }
	until := watch(t, s, s.ro)
	until("the run has started", func() bool {
		var n int
		if err := s.admin.QueryRow(`SELECT count(*) FROM file_runs`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n > 0
	})
	if got := overdue(); len(got) != 0 {
		t.Fatalf("alerts %+v, want none yet", got)
	}
	s.clk.advance(49 * time.Hour)
	until("the alert", func() bool { return len(overdue()) > 0 })
	s.clk.advance(time.Hour)
	seen := 0
	until("some more ticks", func() bool { seen++; return seen > 5 })
	if got := overdue(); len(got) != 1 {
		t.Fatalf("alerts %+v, want one", got)
	}
	if err := stop.Rollback(); err != nil {
		t.Fatal(err)
	}
}

// A3: the pages show when the last check of the files finished.
func TestPages_TheLastFinishedFileCheckIsShown_M6_A3(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if _, err := s.admin.Exec(`INSERT INTO file_runs (time, state) VALUES ('2026-12-14T19:00:00Z', 'finished'),
		('2026-12-15T19:00:00Z', 'started')`); err != nil {
		t.Fatal(err)
	}
	p := newPortal(t, s)
	var state struct {
		LastFileCheck *time.Time `json:"last_file_check"`
	}
	p.get(p.signIn(audittest.AU), "/api/state", &state)
	if state.LastFileCheck == nil || !state.LastFileCheck.Equal(time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC)) {
		t.Fatalf("last_file_check = %v", state.LastFileCheck)
	}
}

// A4: a row of the main database that cannot be read counts as changed: an alert and a hold of the whole ledger,
// and the comparison still ends. So does a change of the structure of a ledger table.
func TestCompare_AMainRowOrColumnThatCannotBeReadHoldsTheWholeLedger_M6_A4(t *testing.T) {
	t.Parallel()
	receipt := `INSERT INTO receipts (n, alg, code, received_at, sig, late)
		SELECT n, alg, code, '2026-12-15T09:00:00Z', code, false FROM ledger_blocks WHERE n = 1`
	loose := func(column string) []string {
		return []string{`ALTER TABLE receipts DROP CONSTRAINT receipts_pkey; ALTER TABLE receipts ALTER COLUMN ` + column + ` DROP NOT NULL`,
			receipt, `UPDATE receipts SET ` + column + ` = NULL`}
	}
	for name, tamper := range map[string][]string{
		"a receipt with no time":   loose("received_at"),
		"a receipt with no late":   loose("late"),
		"a receipt with no number": loose("n"),
		"a receipt at no time":     {receipt, `UPDATE receipts SET received_at = 'infinity'`},
		"a case number as text": {`ALTER TABLE ledger_blocks DROP CONSTRAINT ledger_blocks_case_seq_check;
			ALTER TABLE ledger_blocks ALTER COLUMN case_seq TYPE text`},
		"an envelope as text": {`ALTER INDEX ledger_blocks_holds RENAME TO h; DROP INDEX h; ALTER INDEX ledger_blocks_saved
			RENAME TO v; DROP INDEX v; DROP STATISTICS ledger_blocks_holds_rate;
			ALTER TABLE ledger_blocks ALTER COLUMN envelope TYPE text USING 'x'`},
		"a column of another type": {`ALTER TABLE ledger_blocks ALTER COLUMN action_id TYPE varchar(100)`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.clean(t)
			for _, q := range tamper {
				s.tamper(t, q)
			}
			if res := s.compare(t); len(res.Differences) == 0 {
				t.Fatal("no difference")
			}
			s.wantHeld(t, "")
			if got := ofKind(s.alerts(t), auditor.AlertMismatch); len(got) == 0 {
				t.Fatal("no alert")
			}
			s.check(t)
		})
	}
}

// A4: the same for a value of a working row that cannot be read.
func TestCompare_AWorkingValueThatCannotBeReadHoldsTheWholeLedger_M6_A4(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.tamper(t, `ALTER TABLE users ALTER COLUMN name TYPE jsonb USING (repeat('[', 11000) || repeat(']', 11000))::jsonb`)
	s.compare(t)
	s.wantHeld(t, "")
	s.check(t)
}

// A5: a case that the Auditor does not know is no case to hold: the whole ledger is held.
func TestCompare_ADifferenceOfAnUnknownCaseHoldsTheWholeLedger_M6_A5(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.tamper(t, `UPDATE cases SET case_ref = '999/2026' WHERE case_ref = $1`, caseA)
	s.compare(t)
	s.wantHeld(t, "", caseA)
}

// A5: a case number with a NUL, in a block that waits on the main server, ends neither the comparison nor the hold.
func TestCompare_AWaitingBlockWithABadCaseNumberIsRefused_M6_A5(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.c.At = s.clk.Now()
	b := s.c.Push(s.c.Session(audittest.IO, "1\x00/2026", "comment.added", map[string]any{"text": "x"}))
	b.CaseRef = "1/2026" // the column cannot hold a NUL
	insertMainBlock(t, s.main, b)
	s.compare(t)
	s.wantHeld(t, "")
}

// A5: more than 50 cases at once are one hold of the whole ledger, not a hold for each.
func TestCompare_MoreThan50CasesAtOnceAreOneHold_M6_A5(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.c.At = s.clk.Now()
	for i := range 51 { // registered and held by the Auditor; the main database loses them all
		b := s.c.Push(s.c.DSC(audittest.IO, fmt.Sprintf("%d/2026", 400+i), "case.registered", withDocuments(audittest.PhotoABC)))
		if err := s.send(t, b); err != nil {
			t.Fatal(err)
		}
	}
	s.compare(t)
	s.wantHeld(t, "")
}

// A7: a false case number of great length is cut like the other values.
func TestLists_ALongCaseNumberIsCut_M6_A7(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.tamper(t, `UPDATE cases SET case_ref = repeat('9', 100000) WHERE case_ref = $1`, caseA)
	s.compare(t)
	l := linkTo(t, s.aud)
	for _, path := range []string{"/incidents", "/alerts"} {
		status, body := do(t, l.client, "GET", l.url+path, nil)
		if status != http.StatusOK || !bytes.Contains(body, []byte("999")) || bytes.Contains(body, []byte(strings.Repeat("9", 1000))) {
			t.Errorf("GET %s = %d, %d bytes: want the number cut", path, status, len(body))
		}
	}
}

// A8: a number far above the newest record does not silence the later alerts; it is alerted once.
func TestPostEvents_ANumberFarAboveTheNewestRecordIsIgnoredAndAlertedOnce_M6_A8(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := linkTo(t, s.aud)
	n := len(s.c.Blocks)
	l.stored(t, overdueEvent(1, 999999999), overdueEvent(2, 888888888))
	l.stored(t, overdueEvent(3, 999999999))
	if got := ofKind(s.alerts(t), auditor.AlertAuditLog); len(got) != 1 || !strings.Contains(got[0].Reason, "far above") {
		t.Fatalf("alerts %+v, want one for the false number", got)
	}
	l.stored(t, overdueEvent(4, n+1))
	got := ofKind(s.alerts(t), auditor.AlertReceiptOverdue)
	if len(got) != 1 || !strings.Contains(got[0].Reason, fmt.Sprintf("record %d ", n+1)) {
		t.Fatalf("alerts %+v, want one for record %d", got, n+1)
	}
}

// A9: what is still missing after a restore is known also after a restart.
func TestWentBack_NoReleaseAfterARestartBeforeTheLostBlocksArrive_M6_A9(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.keepReceipts(t)
	s.clean(t)
	s.goBack(t, 1)
	s.clean(t)
	s.clean(t)
	alert := s.wholeHeld(t)
	s.check(t)
	s.writeRecord(t, alert)
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool) // the program was started again
	if _, err := s.aud.Prepare(context.Background(), alert, "hold.released", audittest.AU.ID); !errors.Is(err, auditor.ErrRefused) ||
		!strings.Contains(err.Error(), "not arrived") {
		t.Fatalf("Prepare after a restart = %v, want a refusal that says so", err)
	}
}

// A11: an officer is answered a limited number of times in an hour; then again after it.
func TestOfficers_AskingForReleasesIsLimitedForEachOfficer_M6_A11(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	c := d.as(t, d.dsc(audittest.IO.Cert))
	ask := func() int {
		t.Helper()
		status, _ := d.releases(t, c, relCase, "n")
		return status
	}
	for i := range 60 {
		if status := ask(); status != http.StatusOK {
			t.Fatalf("call %d: %d", i+1, status)
		}
	}
	for range 2 {
		if status := ask(); status != http.StatusTooManyRequests {
			t.Fatalf("call 61: %d, want 429", status)
		}
	}
	if status, _ := d.releases(t, d.as(t, d.dsc(audittest.IO2.Cert)), relCase, "n"); status != http.StatusNotFound {
		t.Errorf("another officer: %d, want 404 as before", status)
	}
	d.clock.T = d.clock.T.Add(time.Hour + time.Second)
	if status := ask(); status != http.StatusOK {
		t.Fatalf("after an hour: %d", status)
	}
}
