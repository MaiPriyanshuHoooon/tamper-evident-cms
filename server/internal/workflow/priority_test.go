package workflow_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.3; FR-WF-03, FR-ITEM-06, FR-LED-04; SDS 2.1 working tables hold nothing that is not in a block; D-17).
//
// The IO's requested priority is already in the registration (cases.ParseDetails: "priority_requested", required, one of
// critical / urgent / routine, with "priority_reason") and in cases.priority_requested since F3.10. No change is needed there.
// The table cases already has priority_approved (NULL until accepted) and items has condition_arrived (NULL until accepted);
// cases.Queue already returns both priorities and sorts by COALESCE(approved, requested). So F4.3 adds NO migration and
// NO change to the registration data. What is missing is writing them from the case.accepted block.
//
// API assumed:
//
//	workflow.Apply (unchanged signature). When it saves case.accepted, inside the same AppendChecked transaction, it
//	  updates the case's rows: cases.status = "accepted", cases.priority_approved = the block's priority, cases.last_block =
//	  the block's number, and for every item of the block items.condition_arrived = the block's condition (same stored form
//	  as condition_seized, cases.conditionJSON) with items.last_block = the block's number. When it saves case.rejected it
//	  sets cases.status = "rejected" and cases.last_block (priority_approved stays NULL). A refused action changes no row.
//	  If the case has no working row (the F4.1/F4.2 tests seed blocks only) Apply still saves the block and writes nothing.
//	func workflow.Rebuild(ctx, conn *sql.DB, roots *x509.CertPool, lists *auth.RevocationLists) error
//	  Fills EMPTY cases, case_files and items from the ledger: what cases.Rebuild does for case.registered, then applies
//	  every case.accepted and case.rejected block in ledger order with the same writes Apply makes. It refuses non-empty
//	  tables. It checks the signature of every case.accepted/case.rejected block (valid, by an active Lab Manager whose
//	  certificate was registered at that block) and writes nothing when any check fails: ONE transaction, so a forged
//	  decision cannot change a priority on rebuild.
//
// Decisions fixed here (to report): (1) approved priority, when present, decides the queue order, else the requested one
// (already built in F3.3; SRS FR-WF-03 and SDS say only "kept and shown beside it"); (2) the case status becomes "accepted" /
// "rejected" in the same write (the queue filters on it); (3) item status is not changed by acceptance.

const (
	ioCaseA = "10/2026"
	ioCaseB = "20/2026"
	ioCaseC = "30/2026"
)

// regReal is a full registration (details, two documents, items M-1 mobile and M-2 storage media) that cases.Register accepts.
// requested is the IO's priority. Files abc and abcdbc are stored by newEnv.
func regReal(requested string) map[string]any {
	cond := func() map[string]any {
		return map[string]any{"power": "off", "isolation": "shielded_bag", "battery": int64(40),
			"sim_present": true, "card_present": false,
			"photographs": []any{map[string]any{"alg": "SHA-256", "sha256": photoABC}}}
	}
	item := func(mark, typ string) map[string]any {
		return map[string]any{
			"mark": mark, "type": typ, "seal_no": "S-1001",
			"seized_at": "2026-12-10T09:30:00+05:30", "seized_place": "Residence", "seized_by": "SI R. Kumar",
			"make": "Acme", "model": "X1", "serial_no": "SN-1",
			"type_fields": map[string]any{}, "condition_seized": cond(), "lock_held": false,
		}
	}
	mobile := item("M-1", "mobile")
	mobile["imei"] = "490154203237518"
	doc := func(kind, name, sha string) map[string]any {
		return map[string]any{"kind": kind, "name": name, "sha256": sha, "alg": "SHA-256"}
	}
	return map[string]any{
		"case": map[string]any{
			"registered_on": "2026-12-10", "unit": "Cyber Crime Unit", "offence": "Cheating by personation",
			"exam_required": "Extract chats and call records", "fir": map[string]any{"no": "123/2026", "date": "2026-12-01"},
			"police_station": "Central PS", "sections": []any{"BNS 318"}, "court": "CJM Court, Lucknow",
			"pending_before_2024_07_01": false, "due_date": "2026-12-30", "due_reason": "Court hearing",
			"priority_requested": requested, "priority_reason": "Suspect is in custody",
		},
		"documents": []any{doc("request_letter", "Request letter.pdf", photoABC), doc("seizure_list", "Seizure list.pdf", photoABCDBC)},
		"items":     []any{mobile, item("M-2", "storage_media")},
	}
}

// registerReal registers a case through cases.Register (rows and block in one transaction).
func (e env) registerReal(ref, requested string) ledger.Block {
	e.t.Helper()
	b, err := cases.Register(e.ctx, e.app, dsc(e.t, io, ref, "case.registered", regReal(requested)), now, pki().pool, e.lists)
	if err != nil {
		e.t.Fatalf("register %s: %v", ref, err)
	}
	return b
}

func (e env) accept(ref, priority string) ledger.Block {
	e.t.Helper()
	d := acceptData("M-1", "M-2")
	d["priority"] = priority
	return e.mustApply(dsc(e.t, lm, ref, "case.accepted", d))
}

type caseRow struct {
	status, requested string
	approved          sql.NullString
	lastBlock         int64
}

func (e env) caseRow(ref string) caseRow {
	e.t.Helper()
	var r caseRow
	err := e.app.QueryRow(`SELECT status, priority_requested, priority_approved, last_block FROM cases WHERE case_ref = $1`, ref).
		Scan(&r.status, &r.requested, &r.approved, &r.lastBlock)
	if err != nil {
		e.t.Fatalf("read case %s: %v", ref, err)
	}
	return r
}

// arrived returns items.condition_arrived of one item (nil when NULL).
func (e env) arrived(ref, mark string) (cond map[string]any, lastBlock int64) {
	e.t.Helper()
	var raw []byte
	if err := e.app.QueryRow(`SELECT condition_arrived, last_block FROM items WHERE case_ref = $1 AND mark = $2`, ref, mark).Scan(&raw, &lastBlock); err != nil {
		e.t.Fatalf("read item %s/%s: %v", ref, mark, err)
	}
	if raw == nil {
		return nil, lastBlock
	}
	if err := json.Unmarshal(raw, &cond); err != nil {
		e.t.Fatal(err)
	}
	return cond, lastBlock
}

func (e env) queue(statuses ...string) []cases.QueueRow {
	e.t.Helper()
	rows, err := cases.Queue(e.ctx, e.app, statuses)
	if err != nil {
		e.t.Fatal(err)
	}
	return rows
}

func TestRegistration_CarriesTheRequestedPriority_FR_WF_03(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"critical", "urgent", "routine"} {
		ref := map[string]string{"critical": ioCaseA, "urgent": ioCaseB, "routine": ioCaseC}[p]
		e.registerReal(ref, p)
		r := e.caseRow(ref)
		if r.requested != p || r.approved.Valid {
			t.Errorf("%s: requested = %q, approved = %+v; want %q and NULL", ref, r.requested, r.approved, p)
		}
	}
}

func TestApply_AcceptWritesTheApprovedPriorityBesideTheRequested_FR_WF_03(t *testing.T) {
	for _, approved := range []string{"critical", "urgent", "routine"} {
		t.Run(approved, func(t *testing.T) {
			e := newEnv(t)
			e.registerReal(caseRef, "urgent")
			b := e.accept(caseRef, approved)
			r := e.caseRow(caseRef)
			if r.requested != "urgent" {
				t.Errorf("requested priority changed to %q; the IO's request must stay", r.requested)
			}
			if !r.approved.Valid || r.approved.String != approved {
				t.Errorf("approved = %+v, want %q", r.approved, approved)
			}
			if r.status != "accepted" || r.lastBlock != b.N {
				t.Errorf("status/last_block = %q/%d, want accepted/%d", r.status, r.lastBlock, b.N)
			}
		})
	}
}

func TestQueue_ShowsBothPrioritiesAfterAcceptance_FR_WF_03(t *testing.T) {
	e := newEnv(t)
	e.registerReal(ioCaseA, "routine")
	e.registerReal(ioCaseB, "urgent")
	e.accept(ioCaseB, "critical")
	got := map[string]cases.QueueRow{}
	for _, r := range e.queue("registered", "accepted") {
		got[r.CaseRef] = r
	}
	if a := got[ioCaseA]; a.PriorityRequested != "routine" || a.PriorityApproved != "" {
		t.Errorf("not yet accepted: requested/approved = %q/%q, want routine/(none)", a.PriorityRequested, a.PriorityApproved)
	}
	if b := got[ioCaseB]; b.PriorityRequested != "urgent" || b.PriorityApproved != "critical" || b.Status != "accepted" {
		t.Errorf("accepted: %+v, want requested urgent, approved critical, status accepted", b)
	}
}

// Approved decides the order, else requested. C3 was requested critical but approved routine; C2 was requested routine but
// approved critical; C1 is not yet accepted and is routine. All have the same due date and registration date, so case
// reference breaks the tie: expect C2 (critical), then C1 (routine, ref 10), then C3 (routine, ref 30).
func TestQueue_SortsByApprovedPriorityElseRequested_FR_WF_03(t *testing.T) {
	e := newEnv(t)
	e.registerReal(ioCaseA, "routine")
	e.registerReal(ioCaseB, "routine")
	e.registerReal(ioCaseC, "critical")
	e.accept(ioCaseB, "critical")
	e.accept(ioCaseC, "routine")
	var got []string
	for _, r := range e.queue("registered", "accepted") {
		got = append(got, r.CaseRef)
	}
	if want := []string{ioCaseB, ioCaseA, ioCaseC}; !reflect.DeepEqual(got, want) {
		t.Fatalf("queue order = %v, want %v", got, want)
	}
}

func TestApply_RejectLeavesNoApprovedPriority_FR_WF_03(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseRef, "critical")
	b := e.mustApply(dsc(t, lm, caseRef, "case.rejected", rejectData()))
	r := e.caseRow(caseRef)
	if r.approved.Valid || r.requested != "critical" || r.status != "rejected" || r.lastBlock != b.N {
		t.Fatalf("row = %+v, want requested critical, approved NULL, rejected, last_block %d", r, b.N)
	}
	if c, _ := e.arrived(caseRef, "M-1"); c != nil {
		t.Fatalf("a rejected case has a condition on arrival: %v", c)
	}
}

func TestApply_RefusedAcceptChangesNoRow_FR_WF_03(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseRef, "urgent")
	before := e.caseRow(caseRef)
	d := acceptData("M-1", "M-2")
	d["priority"] = "highest" // not one of the three
	e.refused(dsc(t, lm, caseRef, "case.accepted", d), workflow.ErrInvalid)
	d = acceptData("M-1") // M-2 missing
	e.refused(dsc(t, lm, caseRef, "case.accepted", d), workflow.ErrInvalid)
	e.refused(dsc(t, io, caseRef, "case.accepted", acceptData("M-1", "M-2")), nil) // wrong role
	if after := e.caseRow(caseRef); after != before {
		t.Fatalf("row after refusals = %+v, before = %+v", after, before)
	}
	if c, _ := e.arrived(caseRef, "M-1"); c != nil {
		t.Fatalf("condition_arrived set by a refused accept: %v", c)
	}
}

func TestApply_AcceptWritesTheConditionOnArrivalOfEveryItem_FR_ITEM_06(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseRef, "urgent")
	if c, _ := e.arrived(caseRef, "M-1"); c != nil {
		t.Fatalf("condition_arrived before acceptance = %v, want NULL", c)
	}
	b := e.accept(caseRef, "urgent")
	// arrivals() gives item 0 the photograph abc and item 1 the photograph abcdbc.
	for mark, photo := range map[string]string{"M-1": photoABC, "M-2": photoABCDBC} {
		c, last := e.arrived(caseRef, mark)
		if c == nil {
			t.Fatalf("%s: condition_arrived is NULL after acceptance", mark)
		}
		if c["power"] != "off" || c["isolation"] != "shielded_bag" || c["battery"] != float64(40) {
			t.Errorf("%s: condition = %v", mark, c)
		}
		ph, _ := c["photographs"].([]any)
		if len(ph) != 1 || !reflect.DeepEqual(ph[0], map[string]any{"alg": "SHA-256", "sha256": photo}) {
			t.Errorf("%s: photographs = %v, want one SHA-256 %s", mark, c["photographs"], photo)
		}
		if last != b.N {
			t.Errorf("%s: last_block = %d, want %d", mark, last, b.N)
		}
	}
	// The condition at seizure is never overwritten.
	var seized []byte
	if err := e.app.QueryRow(`SELECT condition_seized FROM items WHERE case_ref = $1 AND mark = 'M-2'`, caseRef).Scan(&seized); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(seized), photoABC) || strings.Contains(string(seized), photoABCDBC) {
		t.Errorf("condition_seized changed: %s", seized)
	}
}

// dump is the working rows of cases and items as JSON text, in a fixed order.
func (e env) dump() [2][]string {
	e.t.Helper()
	read := func(q string) []string {
		rows, err := e.app.Query(q)
		if err != nil {
			e.t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				e.t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			e.t.Fatal(err)
		}
		return out
	}
	return [2][]string{
		read(`SELECT row_to_json(c)::text FROM cases c ORDER BY case_ref`),
		read(`SELECT row_to_json(i)::text FROM items i ORDER BY case_ref, mark`),
	}
}

// dropRows empties the working tables as the database owner (case_files is add-only for the application: its trigger is paused).
func (e env) dropRows() {
	e.t.Helper()
	for _, q := range []string{
		`DELETE FROM items`,
		`ALTER TABLE case_files DISABLE TRIGGER USER`,
		`DELETE FROM case_files`,
		`ALTER TABLE case_files ENABLE TRIGGER USER`,
		`DELETE FROM cases`,
	} {
		if _, err := e.super.Exec(q); err != nil {
			e.t.Fatalf("%s: %v", q, err)
		}
	}
}

func (e env) rebuild() error {
	return workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists)
}

func TestRebuild_GivesTheSamePrioritiesAndConditionsAsTheLiveWrites_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(ioCaseA, "routine")   // stays registered
	e.registerReal(ioCaseB, "urgent")    // accepted as critical
	e.registerReal(ioCaseC, "critical")  // rejected
	e.registerReal("40/2026", "routine") // accepted as routine
	e.accept(ioCaseB, "critical")
	e.mustApply(dsc(t, lm, ioCaseC, "case.rejected", rejectData()))
	e.accept("40/2026", "routine")
	live := e.dump()
	if len(live[0]) != 4 || !strings.Contains(live[0][1], `"priority_approved":"critical"`) {
		t.Fatalf("the live rows do not hold the approved priority (so the comparison would prove nothing): %v", live[0])
	}

	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

func TestRebuild_RefusesTablesThatAreNotEmpty_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseRef, "urgent")
	e.accept(caseRef, "critical")
	live := e.dump()
	if err := e.rebuild(); err == nil {
		t.Fatal("Rebuild filled tables that were not empty")
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatal("a refused Rebuild changed the rows")
	}
}

// A case.accepted block put into the ledger by someone with insert rights, signed with the wrong key, must not set a priority.
func TestRebuild_RefusesAForgedDecisionAndWritesNothing_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseRef, "routine")
	s := dsc(t, lm, caseRef, "case.accepted", acceptData("M-1", "M-2"))
	s.Signatures = []ledger.Signature{sign(t, io.Cert, lm.ID, s.Content)} // lm's name, the io's key
	if _, err := ledger.AppendChecked(e.ctx, e.app, s, now,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil }); err != nil {
		t.Fatalf("seed forged block: %v", err)
	}
	e.dropRows()
	if err := e.rebuild(); err == nil {
		t.Fatal("Rebuild accepted a decision with a wrong signature")
	}
	var n int
	if err := e.app.QueryRow(`SELECT (SELECT count(*) FROM cases) + (SELECT count(*) FROM items)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("a refused Rebuild left %d rows", n)
	}
}

// A decision by someone who is not a Lab Manager (valid signature, wrong role) must not set a priority either.
func TestRebuild_RefusesADecisionByTheWrongRole_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseRef, "routine")
	if _, err := ledger.AppendChecked(e.ctx, e.app, dsc(t, io, caseRef, "case.accepted", acceptData("M-1", "M-2")), now,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil }); err != nil {
		t.Fatalf("seed block: %v", err)
	}
	e.dropRows()
	if err := e.rebuild(); err == nil {
		t.Fatal("Rebuild applied an acceptance made by an io")
	}
}
