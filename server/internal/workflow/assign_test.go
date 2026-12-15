package workflow_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.4; FR-WF-04; SDS 10.3 row 5 and the signing-sitting paragraph; D-16; FR-LED-04).
//
// SRS FR-WF-04: "Team Lead assigns an analyst to each item; items of one case may go to different analysts ... One click on
// 'Sign' may assign items of several cases listed on one screen; each case gets its own signed block." SDS 10.3: "the signing
// program makes one signed block for each case". The SDS and the SRS do not say whether the click is all-or-nothing; the safe
// reading is chosen here (decision 3 below).
//
// SHAPE OF THE DATA (decision 1). The data of items.assigned is exactly two keys:
//
//	{"items": ["M-1", "M-2"], "assignments": [{"mark": "M-1", "analyst": "u-an"}, {"mark": "M-2", "analyst": "u-an2"}]}
//
// "items" stays the list of marks, as F4.1 fixed it, so StateOf, Next and every action that names items read it unchanged.
// "assignments" is parallel to it: one {mark, analyst} per mark. This is the shape that lets items of one case go to different
// analysts in ONE block (one block per analyst would make one click on several analysts several blocks, and SDS 10.3 says
// one block per case). It also keeps the signed content flat and strict: a missing analyst is a missing entry, not a null.
//
// API assumed:
//
//	type Assignee struct{ Mark, Analyst string }
//	func ParseAssignment(data json.RawMessage) ([]Assignee, error)
//	  Strict, as ParseAcceptance (cases.ReadObject and friends): keys exactly "items" and "assignments"; missing, unknown and
//	  repeated keys, nulls, non-text values, blank text and invalid UTF-8 are refused with ErrInvalid. At least one item. No mark
//	  twice in "items" or in "assignments". The marks of "assignments" are exactly the marks of "items" (a mark with no
//	  analyst, or an assignment for a mark not in "items", is refused). The result is in the order of "assignments". It does
//	  not look at the case or at users.
//	func ApplyAll(ctx, conn *sql.DB, blocks []ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) ([]ledger.Block, error)
//	  One click: the signed blocks the signing program made, one per case, all items.assigned. They are saved in the order
//	  given, each checked exactly as Apply checks it (state of its own case, role, data, signature), in ONE database
//	  transaction under the ledger lock. If any block is refused no block of the click is saved and no row changes
//	  (decision 3). Empty list, two blocks for one case, or any action other than items.assigned: ErrInvalid.
//	  (limit: needs a ledger entry that appends several checked blocks in one transaction; ledger.AppendChecked does one.)
//
// Apply and ApplyAll, for items.assigned, additionally refuse (ErrInvalid) an analyst who is not an ACTIVE user of role
// analyst at that moment (users.ActiveCert), and they write, in the same transaction and through writeDecision (the hook
// of F4.3), for each assigned item: items.analyst, items.status = "assigned" and items.last_block = the block number; and
// cases.status and cases.last_block = the block number, with the case state of Next (accepted until every item is
// assigned, then assigned; D-16). A refused action changes no row.
//
// workflow.Rebuild writes the same rows from the stored blocks and, for items.assigned, checks what Apply checked: DSC
// block, signed by an active team_lead (users.VerifiedHistory at that block), valid data for the case, the analyst was an
// active analyst at that block, and a valid signature. Nothing is written if one check fails.
//
// Out of scope: item.reassigned (F4.13). Assigning an item that is already assigned stays ErrOutOfOrder (state.go).

const (
	caseP = "10/2026"
	caseQ = "20/2026"
)

// assignData is the data of items.assigned: pairs mark, analyst, in order. Both keys are built from the same pairs.
func assignData(pairs ...string) map[string]any {
	marks, as := []any{}, []any{}
	for i := 0; i+1 < len(pairs); i += 2 {
		marks = append(marks, pairs[i])
		as = append(as, map[string]any{"mark": pairs[i], "analyst": pairs[i+1]})
	}
	return map[string]any{"items": marks, "assignments": as}
}

type itemRow struct {
	status    string
	analyst   sql.NullString
	lastBlock int64
}

func (e env) itemRow(ref, mark string) itemRow {
	e.t.Helper()
	var r itemRow
	if err := e.app.QueryRow(`SELECT status, analyst, last_block FROM items WHERE case_ref = $1 AND mark = $2`, ref, mark).
		Scan(&r.status, &r.analyst, &r.lastBlock); err != nil {
		e.t.Fatalf("read item %s/%s: %v", ref, mark, err)
	}
	return r
}

func (e env) wantItem(ref, mark, status, analyst string, lastBlock int64) {
	e.t.Helper()
	r := e.itemRow(ref, mark)
	if r.status != status || r.analyst.String != analyst || r.analyst.Valid != (analyst != "") || r.lastBlock != lastBlock {
		e.t.Errorf("item %s/%s = %+v, want status %q analyst %q last_block %d", ref, mark, r, status, analyst, lastBlock)
	}
}

// acceptedCase registers case ref (items M-1, M-2) through cases.Register and accepts it, with working rows.
func (e env) acceptedCase(ref string) {
	e.t.Helper()
	e.registerReal(ref, "urgent")
	e.accept(ref, "urgent")
}

// deactivate makes u inactive: a proposal by the super admin, confirmed by the lab manager.
func (e env) deactivate(u actor, name string) {
	e.t.Helper()
	rec := userRec(u, name)
	rec["active"] = false
	p := e.userBlock("user.proposed", sa, rec)
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p})
}

func (e env) applyAll(bs ...ledger.Signed) ([]ledger.Block, error) {
	return workflow.ApplyAll(e.ctx, e.app, bs, now, pki().pool, e.lists)
}

// refusedAll checks that ApplyAll refused the click with want and saved no block and changed no row.
func (e env) refusedAll(want error, bs ...ledger.Signed) {
	e.t.Helper()
	blocks, rows := e.countBlocks(), e.dump()
	if _, err := e.applyAll(bs...); err == nil {
		e.t.Fatal("ApplyAll accepted a refused click")
	} else if want != nil && !errors.Is(err, want) {
		e.t.Fatalf("err = %v, want %v", err, want)
	}
	if got := e.countBlocks(); got != blocks {
		e.t.Fatalf("a refused click saved %d block(s)", got-blocks)
	}
	if !reflect.DeepEqual(e.dump(), rows) {
		e.t.Fatal("a refused click changed working rows")
	}
}

// refusedRows is env.refused plus: no working row changed.
func (e env) refusedRows(s ledger.Signed, want error) {
	e.t.Helper()
	rows := e.dump()
	e.refused(s, want)
	if !reflect.DeepEqual(e.dump(), rows) {
		e.t.Fatal("a refused action changed working rows")
	}
}

// ---------- ParseAssignment (pure) ----------

func rawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseAssignment_GoodBlockIsReadInOrder_FR_WF_04(t *testing.T) {
	got, err := workflow.ParseAssignment(rawJSON(t, assignData("M-2", "u-an2", "M-1", "u-an")))
	if err != nil {
		t.Fatalf("ParseAssignment: %v", err)
	}
	want := []workflow.Assignee{{Mark: "M-2", Analyst: "u-an2"}, {Mark: "M-1", Analyst: "u-an"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseAssignment_OneAnalystForManyItemsIsFine_FR_WF_04(t *testing.T) {
	got, err := workflow.ParseAssignment(rawJSON(t, assignData("M-1", "u-an", "M-2", "u-an")))
	if err != nil || len(got) != 2 || got[0].Analyst != "u-an" || got[1].Analyst != "u-an" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestParseAssignment_BadBlocksRefused_FR_WF_04(t *testing.T) {
	entry := func(mark, analyst any) map[string]any { return map[string]any{"mark": mark, "analyst": analyst} }
	data := func(items []any, as ...any) map[string]any { return map[string]any{"items": items, "assignments": as} }
	marks := func(m ...any) []any { return m }
	cases := map[string]any{
		"empty object":           map[string]any{},
		"no assignments key":     map[string]any{"items": marks("M-1")},
		"no items key":           map[string]any{"assignments": []any{entry("M-1", "u-an")}},
		"unknown key":            map[string]any{"items": marks("M-1"), "assignments": []any{entry("M-1", "u-an")}, "upload": true},
		"assignments null":       map[string]any{"items": marks("M-1"), "assignments": nil},
		"assignments not a list": map[string]any{"items": marks("M-1"), "assignments": entry("M-1", "u-an")},
		"no item":                map[string]any{"items": []any{}, "assignments": []any{}},
		"mark with no analyst":   data(marks("M-1", "M-2"), entry("M-1", "u-an")),
		"assignment for a mark that is not in items": data(marks("M-1"), entry("M-1", "u-an"), entry("M-2", "u-an2")),
		"mark assigned twice":                        data(marks("M-1"), entry("M-1", "u-an"), entry("M-1", "u-an2")),
		"mark twice in items":                        data(marks("M-1", "M-1"), entry("M-1", "u-an")),
		"analyst missing":                            data(marks("M-1"), map[string]any{"mark": "M-1"}),
		"analyst null":                               data(marks("M-1"), entry("M-1", nil)),
		"analyst empty":                              data(marks("M-1"), entry("M-1", "")),
		"analyst blank":                              data(marks("M-1"), entry("M-1", "  ")),
		"analyst not text":                           data(marks("M-1"), entry("M-1", 7)),
		"mark missing in entry":                      data(marks("M-1"), map[string]any{"analyst": "u-an"}),
		"mark empty":                                 data(marks(""), entry("", "u-an")),
		"unknown key in entry":                       data(marks("M-1"), map[string]any{"mark": "M-1", "analyst": "u-an", "note": "x"}),
		"entry not an object":                        data(marks("M-1"), "M-1"),
		"item is not text":                           data(marks(7), entry(7, "u-an")),
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := workflow.ParseAssignment(rawJSON(t, v)); !errors.Is(err, workflow.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
	for name, text := range map[string]string{
		"not an object":         `["M-1"]`,
		"repeated key":          `{"items":["M-1"],"items":["M-1"],"assignments":[{"mark":"M-1","analyst":"u-an"}]}`,
		"repeated key (nested)": `{"items":["M-1"],"assignments":[{"mark":"M-1","analyst":"u-an","analyst":"u-an2"}]}`,
		"invalid UTF-8":         "{\"items\":[\"M-1\"],\"assignments\":[{\"mark\":\"M-1\",\"analyst\":\"u-\xff\"}]}",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := workflow.ParseAssignment(json.RawMessage(text)); !errors.Is(err, workflow.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

// ---------- Apply ----------

func TestApply_AssignmentGivesItemsOfOneCaseDifferentAnalystsInOneBlock_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	before := e.countBlocks()
	b := e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)))
	if e.countBlocks() != before+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", before, e.countBlocks())
	}
	e.wantItem(caseP, "M-1", "assigned", an.ID, b.N)
	e.wantItem(caseP, "M-2", "assigned", an2.ID, b.N)
	if r := e.caseRow(caseP); r.status != "assigned" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want assigned at block %d", r, b.N)
	}
	if got := e.stateOf(caseP); got.Case != workflow.CaseAssigned || !reflect.DeepEqual(got.Items, both(workflow.ItemAssigned)) {
		t.Fatalf("state = %+v", got)
	}
}

func TestApply_TheAnalystIsInTheSignedBlock_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	b := e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)))
	env, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(env.Content, &c); err != nil {
		t.Fatal(err)
	}
	got, err := workflow.ParseAssignment(c.Data)
	if err != nil || !reflect.DeepEqual(got, []workflow.Assignee{{Mark: "M-1", Analyst: an.ID}, {Mark: "M-2", Analyst: an2.ID}}) {
		t.Fatalf("assignments in the stored block = %+v, err %v", got, err)
	}
}

func TestApply_CaseAssignedInTwoBlocksEndsAssignedEachItemWithItsAnalyst_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	b1 := e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID)))
	// D-16: one item is still registered, so the case stays accepted.
	if r := e.caseRow(caseP); r.status != "accepted" || r.lastBlock != b1.N {
		t.Fatalf("after the first block: case row = %+v, want accepted at block %d", r, b1.N)
	}
	e.wantItem(caseP, "M-1", "assigned", an.ID, b1.N)
	if r := e.itemRow(caseP, "M-2"); r.status != "registered" || r.analyst.Valid {
		t.Fatalf("M-2 after the first block = %+v, want registered with no analyst", r)
	}
	b2 := e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-2", an2.ID)))
	if r := e.caseRow(caseP); r.status != "assigned" || r.lastBlock != b2.N {
		t.Fatalf("after the second block: case row = %+v, want assigned at block %d", r, b2.N)
	}
	e.wantItem(caseP, "M-1", "assigned", an.ID, b1.N) // untouched by the second block
	e.wantItem(caseP, "M-2", "assigned", an2.ID, b2.N)
}

func TestApply_AssigningAnItemAlreadyAssignedIsOutOfOrderAndChangesNothing_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID)))
	// Changing the analyst is item.reassigned (F4.13), not a second assignment.
	e.refusedRows(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an2.ID)), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an2.ID, "M-2", an2.ID)), workflow.ErrOutOfOrder)
	if r := e.itemRow(caseP, "M-2"); r.status != "registered" || r.analyst.Valid {
		t.Fatalf("M-2 = %+v after a refused block that named it", r)
	}
}

func TestApply_AssignmentRefusedForAnalystWhoIsNotAnActiveAnalyst_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	for name, who := range map[string]string{
		"a team lead":        tl.ID,
		"a lab manager":      lm.ID,
		"an io":              io.ID,
		"a user who is none": "u-ghost",
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, tl, caseP, "items.assigned", assignData("M-1", who)), workflow.ErrInvalid)
		})
	}
	// One bad name spoils the whole block: nothing is assigned, not even the item with the good analyst.
	e.refusedRows(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", tl.ID)), workflow.ErrInvalid)
	e.deactivate(an2, "Analyst Two")
	e.refusedRows(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an2.ID)), workflow.ErrInvalid)
	e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID))) // the active analyst still works
}

func TestApply_AssignmentWithBadDataSavesNoBlock_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	for name, d := range map[string]map[string]any{
		"no assignments":       {"items": []any{"M-1"}},
		"mark with no analyst": {"items": []any{"M-1", "M-2"}, "assignments": []any{map[string]any{"mark": "M-1", "analyst": an.ID}}},
		"assignment for a mark not in items": {"items": []any{"M-1"}, "assignments": []any{
			map[string]any{"mark": "M-1", "analyst": an.ID}, map[string]any{"mark": "M-2", "analyst": an.ID}}},
		"mark twice": {"items": []any{"M-1"}, "assignments": []any{
			map[string]any{"mark": "M-1", "analyst": an.ID}, map[string]any{"mark": "M-1", "analyst": an2.ID}}},
		"blank analyst": assignData("M-1", " "),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, tl, caseP, "items.assigned", d), workflow.ErrInvalid)
		})
	}
	// An item that is not in the case is refused as an unknown item, as before F4.4.
	e.refusedRows(dsc(t, tl, caseP, "items.assigned", assignData("M-9", an.ID)), workflow.ErrUnknownItem)
}

func TestApply_AssignmentByOtherRolesStillRefused_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	for _, who := range []actor{lm, io, an, au, sa} {
		e.refusedRows(dsc(t, who, caseP, "items.assigned", assignData("M-1", an.ID)), workflow.ErrRole)
	}
}

func TestApply_AssignmentSignedByAnotherOfficersKeyRefusedAndChangesNothing_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	s := dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID))
	s.Signatures = []ledger.Signature{sign(t, an.Cert, tl.ID, s.Content)}
	e.refusedRows(s, nil)
}

// ---------- ApplyAll: one click, one block per case ----------

func TestApplyAll_OneBlockForEachCaseAndEachCasesRows_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.acceptedCase(caseQ)
	before := e.countBlocks()
	bs, err := e.applyAll(
		dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)),
		dsc(t, tl, caseQ, "items.assigned", assignData("M-1", an2.ID)), // part of case Q only
	)
	if err != nil {
		t.Fatalf("ApplyAll: %v", err)
	}
	if e.countBlocks() != before+2 || len(bs) != 2 {
		t.Fatalf("blocks %d -> %d, returned %d; want exactly two more", before, e.countBlocks(), len(bs))
	}
	if bs[0].CaseRef != caseP || bs[1].CaseRef != caseQ || bs[0].N >= bs[1].N {
		t.Fatalf("blocks = %s/%d and %s/%d, want case P then case Q in the order given", bs[0].CaseRef, bs[0].N, bs[1].CaseRef, bs[1].N)
	}
	if bs[0].CaseSeq != 3 || bs[1].CaseSeq != 3 { // registered, accepted, assigned
		t.Fatalf("case sequence numbers = %d, %d, want 3 and 3: each block is the next block of its own case", bs[0].CaseSeq, bs[1].CaseSeq)
	}
	e.wantItem(caseP, "M-1", "assigned", an.ID, bs[0].N)
	e.wantItem(caseP, "M-2", "assigned", an2.ID, bs[0].N)
	e.wantItem(caseQ, "M-1", "assigned", an2.ID, bs[1].N)
	if r := e.itemRow(caseQ, "M-2"); r.status != "registered" || r.analyst.Valid {
		t.Fatalf("Q/M-2 = %+v, want untouched", r)
	}
	if r := e.caseRow(caseP); r.status != "assigned" || r.lastBlock != bs[0].N {
		t.Fatalf("case P = %+v", r)
	}
	if r := e.caseRow(caseQ); r.status != "accepted" || r.lastBlock != bs[1].N {
		t.Fatalf("case Q = %+v, want accepted (one item still unassigned)", r)
	}
	// The blocks of the click are each signed on their own: the stored signature verifies against its own content (Apply checked it),
	// and a block of one case holds nothing of the other.
	for i, b := range bs {
		env, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil || len(env.Signatures) != 1 || env.Session != 0 {
			t.Fatalf("block %d: envelope %+v, err %v: want exactly one DSC signature", i, env, err)
		}
	}
}

func TestApplyAll_ASingleCaseIsTheSameAsApply_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	bs, err := e.applyAll(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)))
	if err != nil || len(bs) != 1 {
		t.Fatalf("ApplyAll: %d blocks, err %v", len(bs), err)
	}
	e.wantItem(caseP, "M-2", "assigned", an2.ID, bs[0].N)
}

// The click is all or nothing (decision 3): the SRS and SDS say "one click", and a screen that half-saved would leave the
// Team Lead guessing which cases were signed.
func TestApplyAll_AFailureInOneCaseSavesNoBlockForAnyCase_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.acceptedCase(caseQ)
	e.register("30/2026", "M-1") // submitted only: not accepted yet
	good := func() ledger.Signed {
		return dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID))
	}

	t.Run("second case has an analyst who is not an analyst", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedAll(workflow.ErrInvalid, good(), dsc(t, tl, caseQ, "items.assigned", assignData("M-1", tl.ID)))
	})
	t.Run("first case is the bad one", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedAll(workflow.ErrInvalid, dsc(t, tl, caseQ, "items.assigned", assignData("M-1", tl.ID)), good())
	})
	t.Run("second case is out of order", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedAll(workflow.ErrOutOfOrder, good(), dsc(t, tl, "30/2026", "items.assigned", assignData("M-1", an.ID)))
	})
	t.Run("second case names an unknown item", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedAll(workflow.ErrUnknownItem, good(), dsc(t, tl, caseQ, "items.assigned", assignData("M-9", an.ID)))
	})
	t.Run("second case is signed by the wrong role", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedAll(workflow.ErrRole, good(), dsc(t, lm, caseQ, "items.assigned", assignData("M-1", an.ID)))
	})
	t.Run("second case has a signature of another key", func(t *testing.T) {
		e := e
		e.t = t
		bad := dsc(t, tl, caseQ, "items.assigned", assignData("M-1", an.ID))
		bad.Signatures = []ledger.Signature{sign(t, an.Cert, tl.ID, bad.Content)}
		e.refusedAll(nil, good(), bad)
	})
	t.Run("second case is a session block", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedAll(workflow.ErrWrongKind, good(), sess(t, tl, caseQ, "items.assigned", assignData("M-1", an.ID)))
	})
	t.Run("second case has bad data", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedAll(workflow.ErrInvalid, good(), dsc(t, tl, caseQ, "items.assigned", map[string]any{"items": []any{"M-1"}}))
	})
	// After all those refusals the same click, made good, is accepted: nothing was left half done.
	if _, err := e.applyAll(good(), dsc(t, tl, caseQ, "items.assigned", assignData("M-1", an.ID))); err != nil {
		t.Fatalf("the good click after the refusals: %v", err)
	}
}

func TestApplyAll_TwoBlocksOfOneCaseRefused_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.acceptedCase(caseQ)
	// One block per case: the signing program merges the items of a case into one block.
	e.refusedAll(workflow.ErrInvalid,
		dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID)),
		dsc(t, tl, caseQ, "items.assigned", assignData("M-1", an.ID)),
		dsc(t, tl, caseP, "items.assigned", assignData("M-2", an2.ID)))
}

func TestApplyAll_EmptyClickAndOtherActionsRefused_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(caseP, "urgent")
	e.refusedAll(workflow.ErrInvalid)
	// Only the assignment of items is signed in one click here; an acceptance is a click of its own.
	e.refusedAll(workflow.ErrInvalid, dsc(t, lm, caseP, "case.accepted", acceptData("M-1", "M-2")))
	if r := e.caseRow(caseP); r.status != "registered" {
		t.Fatalf("case = %+v", r)
	}
}

func TestApplyAll_TwoClicksRaceOnTheSameCaseExactlyOneWins_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.acceptedCase(caseQ)
	a := []ledger.Signed{dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)), dsc(t, tl, caseQ, "items.assigned", assignData("M-1", an.ID))}
	b := []ledger.Signed{dsc(t, tl, caseQ, "items.assigned", assignData("M-1", an2.ID, "M-2", an2.ID)), dsc(t, tl, caseP, "items.assigned", assignData("M-1", an2.ID))}
	before := e.countBlocks()
	errs := make(chan error, 2)
	for _, bs := range [][]ledger.Signed{a, b} {
		go func() { _, err := e.applyAll(bs...); errs <- err }()
	}
	var failed int
	for range 2 {
		if err := <-errs; err != nil {
			failed++
		}
	}
	// Both clicks assign M-1 of both cases, so they conflict whichever order the cases are listed in: one wins as a whole.
	if failed != 1 {
		t.Fatalf("%d clicks refused, want exactly 1", failed)
	}
	if got := e.countBlocks(); got != before+2 {
		t.Fatalf("blocks %d -> %d, want exactly the two of the winning click", before, got)
	}
}

// ---------- Rebuild ----------

func TestRebuild_GivesTheSameAssignmentsAsTheLiveWrites_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.acceptedCase(caseQ)
	e.registerReal("30/2026", "routine") // stays registered
	e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID)))
	if _, err := e.applyAll(
		dsc(t, tl, caseP, "items.assigned", assignData("M-2", an2.ID)),
		dsc(t, tl, caseQ, "items.assigned", assignData("M-1", an2.ID))); err != nil {
		t.Fatal(err)
	}
	live := e.dump()
	if got := e.itemRow(caseP, "M-2"); got.analyst.String != an2.ID {
		t.Fatalf("the live rows do not hold the analysts (so the comparison would prove nothing): %+v", got)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// seedAssigned puts an items.assigned block into the ledger as someone with insert rights could, with no check.
func (e env) seedAssigned(s ledger.Signed) {
	e.t.Helper()
	if _, err := ledger.AppendChecked(e.ctx, e.app, s, now,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil }); err != nil {
		e.t.Fatalf("seed block: %v", err)
	}
}

// refusedRebuild drops the working rows, expects Rebuild to refuse and the tables to stay empty.
func (e env) refusedRebuild(why string) {
	e.t.Helper()
	e.dropRows()
	if err := e.rebuild(); err == nil {
		e.t.Fatalf("Rebuild accepted %s", why)
	}
	var n int
	if err := e.app.QueryRow(`SELECT (SELECT count(*) FROM cases) + (SELECT count(*) FROM items)`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	if n != 0 {
		e.t.Fatalf("a refused Rebuild left %d rows", n)
	}
}

func TestRebuild_RefusesAnAssignmentToSomeoneWhoWasNotAnAnalyst_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.seedAssigned(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", tl.ID)))
	e.refusedRebuild("an assignment to a team lead")
}

func TestRebuild_RefusesAnAssignmentToAnAnalystWhoWasInactiveAtTheBlock_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.deactivate(an2, "Analyst Two")
	e.seedAssigned(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an2.ID, "M-2", an.ID)))
	e.refusedRebuild("an assignment to an analyst who was inactive at that block")
}

// The check is made at the block: an analyst who is deactivated later, or whose block came before the user existed as
// an analyst, is judged by the record then in force (users.VerifiedHistory), not by today's record.
func TestRebuild_AcceptsAnAssignmentToAnAnalystDeactivatedLater_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.mustApply(dsc(t, tl, caseP, "items.assigned", assignData("M-1", an2.ID, "M-2", an.ID)))
	e.deactivate(an2, "Analyst Two")
	live := e.dump()
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild refused an assignment made while the analyst was active: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

func TestRebuild_RefusesAForgedAssignmentAndWritesNothing_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	s := dsc(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID))
	s.Signatures = []ledger.Signature{sign(t, io.Cert, tl.ID, s.Content)} // the team lead's name, the io's key
	e.seedAssigned(s)
	e.refusedRebuild("an assignment with a wrong signature")
}

func TestRebuild_RefusesAnAssignmentByTheWrongRole_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.seedAssigned(dsc(t, lm, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.refusedRebuild("an assignment made by a lab manager")
}

func TestRebuild_RefusesAnAssignmentWithBadData_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.seedAssigned(dsc(t, tl, caseP, "items.assigned", map[string]any{"items": []any{"M-1", "M-2"}}))
	e.refusedRebuild("an assignment with no analysts")
}

func TestRebuild_RefusesAnAssignmentSavedAsASessionBlock_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.seedAssigned(sess(t, tl, caseP, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.refusedRebuild("an assignment with a session number and no signature")
}
