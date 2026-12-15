package cases_test

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// qc is one cases row for the queue tests; "" in due/approved means NULL.
type qc struct {
	ref, status, requested, approved, due, reason, registered string
}

// queueDB migrates a fresh database, inserts the rows as superuser and returns
// a cms_app connection (the account the server uses).
func queueDB(t *testing.T, rows []qc) *sql.DB {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	code := strings.Repeat("a", 64)
	if _, err := super.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.registered == "" {
			r.registered = "2026-12-10"
		}
		if r.status == "" {
			r.status = "registered"
		}
		_, err := super.Exec(`INSERT INTO cases (case_ref, registered_on, unit, io, offence, exam_required, fir_no, fir_date,
			police_station, sections, court, pending_before_2024_07_01, due_date, due_reason,
			priority_requested, priority_reason, priority_approved, status, last_block)
			VALUES ($1, $2, 'Cyber Crime Unit', 'u-io-1', 'Cheating', 'Extract chats', '123/2026', '2026-12-01',
			'Central PS', ARRAY['BNS 318'], 'CJM Court', false, NULLIF($3, '')::date, NULLIF($4, ''),
			$5, 'reason', NULLIF($6, ''), $7, 1)`,
			r.ref, r.registered, r.due, r.reason, r.requested, r.approved, r.status)
		if err != nil {
			t.Fatalf("test setup: %v", err)
		}
	}
	return app
}

func refs(rows []cases.QueueRow) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.CaseRef)
	}
	return out
}

func queue(t *testing.T, app *sql.DB, statuses ...string) []cases.QueueRow {
	t.Helper()
	rows, err := cases.Queue(context.Background(), app, statuses)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestQueue_SortsByPriorityThenDueDateNilLast_FR_CASE_05(t *testing.T) {
	app := queueDB(t, []qc{
		{ref: "H", requested: "routine"},
		{ref: "F", requested: "routine", due: "2026-12-22", reason: "Hearing"},
		{ref: "C", requested: "critical"},
		{ref: "E", requested: "urgent"},
		{ref: "D", requested: "urgent", due: "2026-12-25", reason: "Hearing"},
		{ref: "A", requested: "critical", due: "2026-12-20", reason: "Hearing"},
		{ref: "B", requested: "critical", due: "2026-12-18", reason: "Accused in custody"},
		{ref: "G", requested: "routine", due: "2026-12-19", reason: "Hearing"},
	})
	got := refs(queue(t, app, "registered"))
	want := []string{"B", "A", "C", "D", "E", "G", "F", "H"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("queue order = %v, want %v", got, want)
	}
}

func TestQueue_ApprovedPriorityOverridesRequestedAndBothReturned_FR_WF_03(t *testing.T) {
	app := queueDB(t, []qc{
		{ref: "UP", requested: "routine", approved: "critical", due: "2026-12-30", reason: "r"},
		{ref: "SAME", requested: "urgent", due: "2026-12-01", reason: "r"},
		{ref: "DOWN", requested: "critical", approved: "routine", due: "2026-12-01", reason: "r"},
	})
	rows := queue(t, app, "registered")
	if got, want := refs(rows), []string{"UP", "SAME", "DOWN"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v (approved priority decides, not requested)", got, want)
	}
	if r := rows[0]; r.PriorityRequested != "routine" || r.PriorityApproved != "critical" {
		t.Errorf("UP: requested/approved = %q/%q, want routine/critical", r.PriorityRequested, r.PriorityApproved)
	}
	if r := rows[1]; r.PriorityRequested != "urgent" || r.PriorityApproved != "" {
		t.Errorf("SAME: requested/approved = %q/%q, want urgent/\"\" (not set)", r.PriorityRequested, r.PriorityApproved)
	}
	if r := rows[2]; r.PriorityRequested != "critical" || r.PriorityApproved != "routine" {
		t.Errorf("DOWN: requested/approved = %q/%q, want critical/routine", r.PriorityRequested, r.PriorityApproved)
	}
}

func TestQueue_TiesBrokenByRegisteredOnThenCaseRef_FR_CASE_05(t *testing.T) {
	app := queueDB(t, []qc{
		{ref: "C-3", requested: "urgent", due: "2026-12-20", reason: "r", registered: "2026-12-05"},
		{ref: "C-2", requested: "urgent", due: "2026-12-20", reason: "r", registered: "2026-12-05"},
		{ref: "C-4", requested: "urgent", due: "2026-12-20", reason: "r", registered: "2026-12-01"},
		{ref: "C-6", requested: "routine", registered: "2026-12-09"},
		{ref: "C-5", requested: "routine", registered: "2026-12-09"},
		{ref: "C-7", requested: "routine", registered: "2026-12-02"},
	})
	got := refs(queue(t, app, "registered"))
	want := []string{"C-4", "C-2", "C-3", "C-7", "C-5", "C-6"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tie order = %v, want %v", got, want)
	}
}

func TestQueue_DueDateAndReasonReturnedNeverCalculated_FR_CASE_05(t *testing.T) {
	app := queueDB(t, []qc{
		{ref: "WITH", requested: "urgent", due: "2026-12-30", reason: "Accused in custody", registered: "2026-12-10"},
		{ref: "NONE", requested: "routine", registered: "2026-12-11"},
	})
	rows := queue(t, app, "registered")
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	w, n := rows[0], rows[1]
	if w.DueDate == nil || w.DueDate.Format("2006-01-02") != "2026-12-30" {
		t.Errorf("WITH.DueDate = %v, want 2026-12-30", w.DueDate)
	}
	if w.DueReason != "Accused in custody" {
		t.Errorf("WITH.DueReason = %q", w.DueReason)
	}
	if n.DueDate != nil || n.DueReason != "" {
		t.Errorf("NONE: due = %v / %q, want nil and empty (the system never calculates a date)", n.DueDate, n.DueReason)
	}
	if w.Status != "registered" || w.RegisteredOn.Format("2006-01-02") != "2026-12-10" {
		t.Errorf("WITH: status/registered_on = %q/%v", w.Status, w.RegisteredOn)
	}
}

func TestQueue_FiltersByStatus_FR_CASE_05(t *testing.T) {
	app := queueDB(t, []qc{
		{ref: "R1", requested: "routine", status: "registered"},
		{ref: "A1", requested: "critical", status: "accepted"},
		{ref: "X1", requested: "critical", status: "closed"},
	})
	if got, want := refs(queue(t, app, "registered")), []string{"R1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("registered = %v, want %v", got, want)
	}
	if got, want := refs(queue(t, app, "registered", "accepted")), []string{"A1", "R1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("registered+accepted = %v, want %v", got, want)
	}
	if got := queue(t, app, "no-such-status"); len(got) != 0 {
		t.Errorf("unknown status returned %v, want none", refs(got))
	}
}

func TestQueue_EmptyStatusesRefusedNotAll_FR_CASE_05(t *testing.T) {
	app := queueDB(t, []qc{{ref: "R1", requested: "routine"}})
	for _, s := range [][]string{nil, {}} {
		rows, err := cases.Queue(context.Background(), app, s)
		if err == nil {
			t.Errorf("statuses %v: accepted, want an error", s)
		}
		if len(rows) != 0 {
			t.Errorf("statuses %v: returned %d rows, want none", s, len(rows))
		}
	}
}
