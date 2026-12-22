package workflow_test

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"reflect"
	"sync"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.1; FR-WF-01, FR-WF-09; SDS 3.4 check under the ledger lock; ADR-014 #5).
//
//	func Apply(ctx, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) (ledger.Block, error)
//
// Apply saves ONE action as exactly one ledger block, through ledger.AppendChecked. Inside the check, under the
// ledger lock, it reads the case's blocks from the open transaction, projects the state with StateOf, and refuses
// with ErrOutOfOrder unless Next allows the action; so two actions that race cannot both pass. Then:
//   - a DSC action needs exactly one signature and no session number; the signature must pass auth.CheckSignature
//     against the certificate registered for the actor (as cases.Register does). A DSC action sent as a session
//     block, or with no signature at all, is refused with ErrWrongKind;
//   - a session action (report.downloaded, comment.added) needs a session number and no signature; a DSC-signed
//     one is refused with ErrWrongKind;
//   - case.registered is never written by Apply (cases.Register writes it): ErrUnknownAction.
// A refusal leaves no block. The content's "case" must be set. Roles per action are checked from F4.2 (see roles_test.go).
//
// The case is registered in these tests by a permissive AppendChecked (the registration rules are F3.10's tests);
// the cases tables are not needed because the state comes from the ledger only.

func (e env) countBlocks() int {
	e.t.Helper()
	var n int
	if err := e.app.QueryRow(`SELECT count(*) FROM ledger_blocks`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// caseBlocks reads the blocks of one case in ledger order.
func (e env) caseBlocks(ref string) []ledger.Block {
	e.t.Helper()
	rows, err := e.app.Query(`SELECT n, coalesce(case_ref, ''), coalesce(case_seq, 0), action_id, alg, code, envelope FROM ledger_blocks WHERE case_ref = $1 ORDER BY n`, ref)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		if err := rows.Scan(&b.N, &b.CaseRef, &b.CaseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			e.t.Fatal(err)
		}
		copy(b.Code[:], code)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e env) stateOf(ref string) workflow.State {
	e.t.Helper()
	s, err := workflow.StateOf(e.caseBlocks(ref))
	if err != nil {
		e.t.Fatalf("StateOf: %v", err)
	}
	return s
}

func content(t testing.TB, a actor, ref, action string, data map[string]any) []byte {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	c, err := ledger.Content{Action: action, Actor: a.ID, Case: ref, Data: data, ID: id, Role: string(a.Role), Time: now}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// dsc is a block signed by the actor's DSC.
func dsc(t testing.TB, a actor, ref, action string, data map[string]any) ledger.Signed {
	t.Helper()
	c := content(t, a, ref, action, data)
	return ledger.Signed{Content: c, Signatures: []ledger.Signature{sign(t, a.Cert, a.ID, c)}}
}

// sess is a session block: the sign-in record number instead of a signature.
func sess(t testing.TB, a actor, ref, action string, data map[string]any) ledger.Signed {
	t.Helper()
	return ledger.Signed{Content: content(t, a, ref, action, data), Session: 7}
}

func (e env) apply(s ledger.Signed) (ledger.Block, error) {
	return workflow.Apply(e.ctx, e.app, e.signedIn(s, now), now, pki().pool, e.lists)
}

func (e env) mustApply(s ledger.Signed) ledger.Block {
	e.t.Helper()
	b, err := e.apply(s)
	if err != nil {
		e.t.Fatalf("Apply: %v", err)
	}
	return b
}

// register puts a case.registered block in the ledger without judging it, and writes its working rows with the
// projection that Rebuild uses. The items are those of the marks, all mobiles.
func (e env) register(ref string, marks ...string) {
	e.t.Helper()
	d := regReal("urgent")
	mobile := d["items"].([]any)[0].(map[string]any)
	items := []any{}
	for _, m := range marks {
		it := maps.Clone(mobile)
		it["mark"] = m
		items = append(items, it)
	}
	d["items"] = items
	_, err := ledger.AppendChecked(e.ctx, e.app, dsc(e.t, io, ref, "case.registered", d), now,
		func(ctx context.Context, tx *sql.Tx, b ledger.Block) error {
			return cases.WriteRegistration(ctx, tx, b)
		})
	if err != nil {
		e.t.Fatalf("seed registration: %v", err)
	}
}

func (e env) refused(s ledger.Signed, want error) {
	e.t.Helper()
	before := e.countBlocks()
	_, err := e.apply(s)
	if err == nil {
		e.t.Fatal("Apply accepted a refused action")
	}
	if want != nil && !errors.Is(err, want) {
		e.t.Fatalf("err = %v, want %v", err, want)
	}
	if after := e.countBlocks(); after != before {
		e.t.Fatalf("a refused action saved %d block(s)", after-before)
	}
}

func TestApply_InOrderActionSavesExactlyOneBlock_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1", "M-2")
	before := e.countBlocks()
	b := e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData("M-1", "M-2")))
	if got := e.countBlocks(); got != before+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", before, got)
	}
	if b.CaseRef != caseRef || b.CaseSeq != 2 {
		t.Fatalf("block = case %q seq %d, want %s seq 2", b.CaseRef, b.CaseSeq, caseRef)
	}
	if got := e.stateOf(caseRef); got.Case != workflow.CaseAccepted {
		t.Fatalf("state after acceptance = %+v", got)
	}
}

func TestApply_OutOfOrderActionSavesNoBlock_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	// Submitted: assignment needs acceptance first.
	e.refused(dsc(t, lm, caseRef, "items.assigned", itemsData("M-1")), workflow.ErrOutOfOrder)
	// Repeating an action that already happened.
	e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData()))
	e.refused(dsc(t, lm, caseRef, "case.accepted", acceptData()), workflow.ErrOutOfOrder)
	if got := e.stateOf(caseRef); got.Case != workflow.CaseAccepted {
		t.Fatalf("a refusal changed the state: %+v", got)
	}
}

func TestApply_ActionOnACaseThatIsNotRegisteredRefused_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.refused(dsc(t, lm, "999/2026", "case.accepted", acceptData()), workflow.ErrOutOfOrder)
}

func TestApply_UnknownItemRefusedAndNoBlock_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData()))
	e.refused(dsc(t, lm, caseRef, "items.assigned", itemsData("M-9")), workflow.ErrUnknownItem)
}

func TestApply_UnknownActionRefused_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.refused(dsc(t, lm, caseRef, "bogus.action", map[string]any{}), workflow.ErrUnknownAction)
}

func TestApply_RegistrationIsNotWrittenHere_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.refused(dsc(t, io, "400/2026", "case.registered", regData("M-1")), workflow.ErrUnknownAction)
}

func TestApply_ContentWithoutACaseRefused_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.refused(dsc(t, lm, "", "case.accepted", acceptData()), nil)
}

// Two actions that race: the second sees the first's block because the check runs under the ledger lock.
func TestApply_TwoConflictingActionsExactlyOneSucceeds_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	before := e.countBlocks()
	reject := dsc(t, lm, caseRef, "case.rejected", rejectData())
	accept := dsc(t, lm, caseRef, "case.accepted", acceptData())
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, s := range []ledger.Signed{reject, accept} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.apply(s)
		}()
	}
	wg.Wait()
	ok, refused := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, workflow.ErrOutOfOrder):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("ok = %d, out of order = %d; want 1 and 1 (%v)", ok, refused, errs)
	}
	if got := e.countBlocks(); got != before+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", before, got)
	}
}

func TestApply_ManyIdenticalActionsExactlyOneSucceeds_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	before := e.countBlocks()
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range errs {
		s := dsc(t, lm, caseRef, "case.accepted", acceptData()) // each has its own one-time ID
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.apply(s)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if !errors.Is(err, workflow.ErrOutOfOrder) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d of %d identical actions succeeded, want 1", ok, n)
	}
	if got := e.countBlocks(); got != before+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", before, got)
	}
}

// ---------- DSC and session kinds (FR-WF-09, ADR-014 #5) ----------

func TestApply_DSCActionSentAsSessionBlockRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.refused(sess(t, lm, caseRef, "case.accepted", acceptData()), workflow.ErrWrongKind)
}

func TestApply_DSCActionWithNoSignatureRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	s := dsc(t, lm, caseRef, "case.accepted", acceptData())
	s.Signatures = nil
	e.refused(s, workflow.ErrWrongKind)
}

func TestApply_EveryDSCActionRefusedAsSession_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	for _, name := range allActions {
		if k, _ := workflow.KindOf(name); k != workflow.DSC || name == "case.registered" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refused(sess(t, lm, caseRef, name, itemsData("M-1")), workflow.ErrWrongKind)
		})
	}
}

func TestApply_SessionActionWithDSCSignatureRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.refused(dsc(t, io, caseRef, "comment.added", map[string]any{"text": "x"}), workflow.ErrWrongKind)
}

func TestApply_SessionActionSavesOneBlockAndChangesNoState_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	state := e.stateOf(caseRef)
	before := e.countBlocks()
	e.mustApply(sess(t, io, caseRef, "comment.added", map[string]any{"text": "Please hurry"}))
	if got := e.countBlocks(); got != before+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", before, got)
	}
	if got := e.stateOf(caseRef); !reflect.DeepEqual(got, state) {
		t.Fatalf("a comment changed the state: %+v -> %+v", state, got)
	}
}

func TestApply_SessionActionNeedsASessionNumber_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	s := sess(t, io, caseRef, "comment.added", map[string]any{"text": "x"})
	s.Session = 0
	e.refused(s, nil)
}

func TestApply_SessionActionOnUnregisteredCaseRefused_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.refused(sess(t, io, "999/2026", "comment.added", map[string]any{"text": "x"}), workflow.ErrOutOfOrder)
}

// ---------- the signature is checked as in cases.Register ----------

func TestApply_SignatureOverOtherBytesRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	s := dsc(t, lm, caseRef, "case.accepted", acceptData())
	other := content(t, lm, caseRef, "case.accepted", map[string]any{"changed": true})
	s.Signatures = []ledger.Signature{sign(t, lm.Cert, lm.ID, other)}
	e.refused(s, nil)
}

func TestApply_SignatureOfAnotherOfficersCertificateRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	s := dsc(t, lm, caseRef, "case.accepted", acceptData())
	s.Signatures = []ledger.Signature{sign(t, io.Cert, lm.ID, s.Content)} // lm's name, the io's key
	e.refused(s, nil)
}

func TestApply_ActorWhoIsNotAUserRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	ghost := actor{"u-ghost", lm.Role, 2}
	e.refused(dsc(t, ghost, caseRef, "case.accepted", acceptData()), nil)
}

func TestApply_DSCActionAfterFullPathBuildsTheStateFromTheLedger_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeEvidenceFile() // F4.5: M-2 is an uploaded file, so the case is registered for real (receipt_test.go)
	e.storeReportFiles()  // F4.7: the report and the log of each item are stored files (report_test.go)
	e.registerRecv(caseRef)
	for _, s := range []ledger.Signed{
		dsc(t, lm, caseRef, "case.accepted", acceptData("M-1", "M-2")),
		dsc(t, tl, caseRef, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)),
		dsc(t, an, caseRef, "items.received", recvData(false, devEntry("M-1"))),
		dsc(t, an, caseRef, "item.imaged", imagedData("M-1", photoABC, photoABC)),
		dsc(t, an, caseRef, "items.received", recvData(true, fileEntry("M-2", fileSHA))),
		dsc(t, an, caseRef, "report.signed", goodReport("M-1", "M-2")),
	} {
		e.mustApply(s)
	}
	want := workflow.State{Case: workflow.CaseTechReview, Items: both(workflow.ItemReported)}
	if got := e.stateOf(caseRef); !reflect.DeepEqual(got, want) {
		t.Fatalf("state = %+v, want %+v", got, want)
	}
	// The chain of the case is the whole record: seven blocks, numbered 1 to 7.
	blocks := e.caseBlocks(caseRef)
	if len(blocks) != 7 || blocks[6].CaseSeq != 7 {
		t.Fatalf("case has %d blocks", len(blocks))
	}
}

func TestApply_CasesAreIndependent_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.register("311/2026", "M-1")
	e.register("312/2026", "M-1")
	e.mustApply(dsc(t, lm, "311/2026", "case.accepted", acceptData()))
	// 312/2026 is still Submitted: assignment is out of order there.
	e.refused(dsc(t, lm, "312/2026", "items.assigned", itemsData("M-1")), workflow.ErrOutOfOrder)
}
