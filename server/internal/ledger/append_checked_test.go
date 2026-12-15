package ledger_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// scratchDB returns a migrated database signed in as cms_app, with a scratch
// table the check function can write to (made as superuser, granted to cms_app).
func scratchDB(t *testing.T) *sql.DB {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	if _, err := super.Exec(`CREATE TABLE scratch (v text PRIMARY KEY); GRANT SELECT, INSERT ON scratch TO cms_app`); err != nil {
		t.Fatal(err)
	}
	return dbtest.As(t, u, "cms_app")
}

func scratchRows(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM scratch`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// FR-LED-04 (SDS 3.4): a check that fails saves nothing and its error comes back.
func TestAppendChecked_CheckErrorSavesNothing_FR_LED_04(t *testing.T) {
	conn := scratchDB(t)
	errStop := errors.New("refused by check")
	_, err := ledger.AppendChecked(context.Background(), conn, signedFor(t, ""), fixedTime,
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error { return errStop })
	if !errors.Is(err, errStop) {
		t.Fatalf("want the check's error, got %v", err)
	}
	if n := countRows(t, conn); n != 0 {
		t.Fatalf("%d blocks saved, want 0", n)
	}
}

// FR-LED-04: the check sees the block about to be inserted: next number, case number, ID.
func TestAppendChecked_CheckSeesNextBlock_FR_LED_04(t *testing.T) {
	conn := scratchDB(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := ledger.Append(ctx, conn, signedFor(t, "CASE-1"), fixedTime); err != nil {
			t.Fatal(err)
		}
	}
	s := signedFor(t, "CASE-1")
	var seen ledger.Block
	calls := 0
	got, err := ledger.AppendChecked(ctx, conn, s, fixedTime,
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			calls++
			seen = next
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("check called %d times, want 1", calls)
	}
	if seen.N != 3 || seen.CaseSeq != 3 || seen.CaseRef != "CASE-1" {
		t.Fatalf("check saw N=%d CaseSeq=%d CaseRef=%q, want 3, 3, CASE-1", seen.N, seen.CaseSeq, seen.CaseRef)
	}
	if seen.ActionID == "" || len(seen.Envelope) == 0 {
		t.Fatal("check saw a block without action ID or envelope")
	}
	if got.N != seen.N || got.Code != seen.Code {
		t.Fatal("the saved block is not the block the check saw")
	}
}

// FR-LED-04: a row the check writes is committed together with the block.
func TestAppendChecked_CheckRowCommitsWithBlock_FR_LED_04(t *testing.T) {
	conn := scratchDB(t)
	b, err := ledger.AppendChecked(context.Background(), conn, signedFor(t, ""), fixedTime,
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO scratch (v) VALUES ('from-check')`)
			return err
		})
	if err != nil {
		t.Fatal(err)
	}
	if b.N != 1 || countRows(t, conn) != 1 || scratchRows(t, conn) != 1 {
		t.Fatal("block and the check's row must both be saved")
	}
}

// FR-LED-04: if the check writes a row and then fails, the row is rolled back.
func TestAppendChecked_CheckRowRolledBackOnCheckError_FR_LED_04(t *testing.T) {
	conn := scratchDB(t)
	errStop := errors.New("late refusal")
	_, err := ledger.AppendChecked(context.Background(), conn, signedFor(t, ""), fixedTime,
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			if _, err := tx.ExecContext(ctx, `INSERT INTO scratch (v) VALUES ('doomed')`); err != nil {
				return err
			}
			return errStop
		})
	if !errors.Is(err, errStop) {
		t.Fatalf("want the check's error, got %v", err)
	}
	if countRows(t, conn) != 0 || scratchRows(t, conn) != 0 {
		t.Fatal("nothing may be saved")
	}
}

// FR-LED-04 + FR-LED-06: when the insert fails (ID already used), the check's row is absent.
func TestAppendChecked_CheckRowRolledBackWhenInsertFails_FR_LED_04(t *testing.T) {
	conn := scratchDB(t)
	ctx := context.Background()
	s := signedFor(t, "")
	if _, err := ledger.Append(ctx, conn, s, fixedTime); err != nil {
		t.Fatal(err)
	}
	_, err := ledger.AppendChecked(ctx, conn, s, fixedTime,
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO scratch (v) VALUES ('doomed')`)
			return err
		})
	if !errors.Is(err, ledger.ErrIDUsed) {
		t.Fatalf("want ErrIDUsed, got %v", err)
	}
	if countRows(t, conn) != 1 || scratchRows(t, conn) != 0 {
		t.Fatal("the check's row must not survive a failed insert")
	}
}

// FR-LED-04: Append is AppendChecked with no check.
func TestAppendChecked_NilCheckBehavesLikeAppend_FR_LED_04(t *testing.T) {
	conn := scratchDB(t)
	ctx := context.Background()
	a, err := ledger.AppendChecked(ctx, conn, signedFor(t, ""), fixedTime, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ledger.Append(ctx, conn, signedFor(t, ""), fixedTime)
	if err != nil {
		t.Fatal(err)
	}
	if a.N != 1 || b.N != 2 {
		t.Fatalf("numbers %d, %d, want 1, 2", a.N, b.N)
	}
}

// N6: only users.Save, through AppendChecked, may write user.* blocks.
func userSigned(t *testing.T, action string) ledger.Signed {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	content, err := ledger.Content{Action: action, Actor: "officer-1", Data: map[string]any{},
		ID: id, Role: "io", Time: fixedTime}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{{
		By: "officer-1", Certs: []string{"AAAA"}, CRLs: []string{"BBBB"}, Sig: "CCCC"}}}
}

func TestAppend_RefusesUserActions_N6(t *testing.T) {
	conn := scratchDB(t)
	for _, action := range []string{"user.proposed", "user.confirmed", "user.anything"} {
		if _, err := ledger.Append(context.Background(), conn, userSigned(t, action), fixedTime); err == nil {
			t.Errorf("Append accepted %s", action)
		}
	}
	if n := countRows(t, conn); n != 0 {
		t.Fatalf("%d blocks saved, want 0", n)
	}
}

func TestAppend_OtherActionsStillAccepted_N6(t *testing.T) {
	conn := scratchDB(t)
	if _, err := ledger.Append(context.Background(), conn, userSigned(t, "usernote.add"), fixedTime); err != nil {
		t.Fatalf("an action that only starts with 'user' was refused: %v", err)
	}
}

func TestAppendChecked_AcceptsUserActions_N6(t *testing.T) {
	conn := scratchDB(t)
	_, err := ledger.AppendChecked(context.Background(), conn, userSigned(t, "user.proposed"), fixedTime,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil })
	if err != nil {
		t.Fatalf("AppendChecked with a check must accept user actions: %v", err)
	}
}

// S5: AppendChecked with no check refuses user.* exactly like Append.
func TestAppendChecked_NilCheckRefusesUserActions_S5(t *testing.T) {
	conn := scratchDB(t)
	for _, action := range []string{"user.proposed", "user.confirmed", "user.anything"} {
		if _, err := ledger.AppendChecked(context.Background(), conn, userSigned(t, action), fixedTime, nil); err == nil {
			t.Errorf("AppendChecked with a nil check accepted %s", action)
		}
	}
	if n := countRows(t, conn); n != 0 {
		t.Fatalf("%d blocks saved, want 0", n)
	}
}

// N1 (M3 review): case.* blocks change the case tables, so only their package's
// check may write them. A nil check refuses any action that starts with "case.",
// as it does for "user.". An action that only starts with "case" stays accepted.
func caseActionSigned(t *testing.T, action string) ledger.Signed {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	content, err := ledger.Content{Action: action, Actor: "officer-1", Case: "311/2026", Data: map[string]any{},
		ID: id, Role: "io", Time: fixedTime}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{{
		By: "officer-1", Certs: []string{"AAAA"}, CRLs: []string{"BBBB"}, Sig: "CCCC"}}}
}

func TestAppendChecked_NilCheckRefusesCaseActions_N1(t *testing.T) {
	conn := scratchDB(t)
	for _, action := range []string{"case.registered", "case.anything"} {
		if _, err := ledger.AppendChecked(context.Background(), conn, caseActionSigned(t, action), fixedTime, nil); err == nil {
			t.Errorf("AppendChecked with a nil check accepted %s", action)
		}
		if _, err := ledger.Append(context.Background(), conn, caseActionSigned(t, action), fixedTime); err == nil {
			t.Errorf("Append accepted %s", action)
		}
	}
	if n := countRows(t, conn); n != 0 {
		t.Fatalf("%d blocks saved, want 0", n)
	}
}

func TestAppendChecked_CheckAcceptsCaseActions_N1(t *testing.T) {
	conn := scratchDB(t)
	_, err := ledger.AppendChecked(context.Background(), conn, caseActionSigned(t, "case.registered"), fixedTime,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil })
	if err != nil {
		t.Fatalf("AppendChecked with a check must accept case actions: %v", err)
	}
}

func TestAppend_ActionsThatOnlyStartWithCaseStillAccepted_N1(t *testing.T) {
	conn := scratchDB(t)
	if _, err := ledger.Append(context.Background(), conn, caseActionSigned(t, "casework.add"), fixedTime); err != nil {
		t.Fatalf("an action that only starts with 'case' was refused: %v", err)
	}
}

// F4.1: the workflow actions (items., item., report., review., final., secret., record., comment.) are written
// only by workflow.Apply, through a check that enforces the order of steps. A nil check refuses them all.
var workflowActions = []string{
	"case.accepted", "items.assigned", "item.mismatch", "report.submitted", "review.passed",
	"final.approved", "secret.revealed", "record.corrected", "comment.added",
}

func TestAppendChecked_NilCheckRefusesWorkflowActions_F4_1(t *testing.T) {
	conn := scratchDB(t)
	for _, action := range workflowActions {
		if _, err := ledger.AppendChecked(context.Background(), conn, caseActionSigned(t, action), fixedTime, nil); err == nil {
			t.Errorf("AppendChecked with a nil check accepted %s", action)
		}
		if _, err := ledger.Append(context.Background(), conn, caseActionSigned(t, action), fixedTime); err == nil {
			t.Errorf("Append accepted %s", action)
		}
	}
	if n := countRows(t, conn); n != 0 {
		t.Fatalf("%d blocks saved, want 0", n)
	}
}

func TestAppendChecked_CheckAcceptsWorkflowActions_F4_1(t *testing.T) {
	conn := scratchDB(t)
	for _, action := range workflowActions {
		if _, err := ledger.AppendChecked(context.Background(), conn, caseActionSigned(t, action), fixedTime,
			func(context.Context, *sql.Tx, ledger.Block) error { return nil }); err != nil {
			t.Errorf("AppendChecked with a check refused %s: %v", action, err)
		}
	}
	if n := countRows(t, conn); n != len(workflowActions) {
		t.Fatalf("%d blocks saved, want %d", n, len(workflowActions))
	}
}

func TestAppend_NearMissesOfWorkflowPrefixesStillAccepted_F4_1(t *testing.T) {
	conn := scratchDB(t)
	near := []string{"itemsx.add", "reporting.add", "commentary.add", "casework.add"}
	for _, action := range near {
		if _, err := ledger.Append(context.Background(), conn, caseActionSigned(t, action), fixedTime); err != nil {
			t.Errorf("%s was refused: %v", action, err)
		}
	}
	if n := countRows(t, conn); n != len(near) {
		t.Fatalf("%d blocks saved, want %d", n, len(near))
	}
}
