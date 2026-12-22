package workflow_test

// RULES UNDER TEST (F4.14; FR-WF-02, FR-WF-11, FR-CASE-03, FR-LED-04; SDS 3.5, 10.2, 10.3).
//
// case.resubmitted is saved by workflow.Apply (no new function). Its data has exactly the shape of case.registered
// ({"case", "documents", "items"}) and passes the same checks: the parser of package cases (seal numbers, no lock
// secret, seized_at not after the saving), every document and photograph a stored file. It is DSC-signed once, only
// from "rejected", only by the present IO of the case. The case goes to "submitted".
//
// The latest version counts: the cases row (status "registered" as for a new case, D-18; priority_requested; io;
// last_block), the item set and the items rows, and every value compared at a later step. Old blocks stay.
//
// Working rows (decisions of the test writer, see the report):
//   - an item that the latest version does not list is not part of the case (ledger state), and its items row STAYS
//     with status "removed" and last_block = the resubmission block: cms_app may not delete items rows and
//     item_secrets (add-only) refers to them;
//   - case_files is add-only: rows of new documents are added, rows of earlier documents stay.

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	// Fixed vectors, computed with `printf '%s' "<text>" | sha256sum`; storeNewEvidence checks them against the store.
	newEvidenceText = "Corrected evidence file for item M-2, exported again by the investigating officer."
	newEvidenceSHA  = "df1b7dd9a1e250c038710ce0ab09d843c37c48301851dd9b5391f9f8572faa20"
	newListText     = "Seizure list, corrected: seal number of item M-1 written again."
	newListSHA      = "cebb30db843980248d84fc93a5fc67f91d5ccda9d42ed613fcec29d568debdea"

	sealNew = "S-3001" // the corrected seal number of M-1
)

func (e env) storeNewEvidence() {
	e.t.Helper()
	for _, f := range []struct{ text, want string }{{newEvidenceText, newEvidenceSHA}, {newListText, newListSHA}} {
		got, err := e.store.Put(e.ctx, strings.NewReader(f.text), "application/octet-stream", 1<<20, now)
		if err != nil {
			e.t.Fatal(err)
		}
		if hexOf(got.SHA256) != f.want {
			e.t.Fatalf("stored %s, want %s", hexOf(got.SHA256), f.want)
		}
	}
}

// version is a registration like regReal("urgent") after f has changed it.
func version(f func(d map[string]any)) map[string]any {
	d := regReal("urgent")
	if f != nil {
		f(d)
	}
	return d
}

func itemOf(d map[string]any, i int) map[string]any { return d["items"].([]any)[i].(map[string]any) }

func caseOf(d map[string]any) map[string]any { return d["case"].(map[string]any) }

// newItem is a third item of regReal's kind with its own mark and seal number.
func newItem(mark, seal string) map[string]any {
	it := itemOf(regReal("urgent"), 1)
	it["mark"], it["seal_no"] = mark, seal
	return it
}

func resubmit(t testing.TB, by actor, ref string, data map[string]any) ledger.Signed {
	t.Helper()
	return dsc(t, by, ref, "case.resubmitted", data)
}

func (e env) reject(ref string) {
	e.t.Helper()
	e.mustApply(dsc(e.t, lm, ref, "case.rejected", rejectData()))
}

// rejectedCase registers case ref (regReal: M-1 and M-2, both sealed S-1001) and rejects it.
func (e env) rejectedCase(ref string) {
	e.t.Helper()
	e.registerReal(ref, "routine")
	e.reject(ref)
}

// refusedBuilt is refusedRows for a refusal by a rule of the built action: want names the error, so that a
// refusal for another reason does not pass (second code review of M4, R8). It is never ErrNotBuilt.
func (e env) refusedBuilt(s ledger.Signed, want error) {
	e.t.Helper()
	rows := e.dump()
	n := e.countBlocks()
	_, err := e.apply(s)
	if !errors.Is(err, want) || errors.Is(err, workflow.ErrNotBuilt) {
		e.t.Fatalf("err = %v, want %v", err, want)
	}
	if e.countBlocks() != n || !reflect.DeepEqual(e.dump(), rows) {
		e.t.Fatal("a refused action saved a block or changed rows")
	}
}

type itemValues struct {
	seal, status, colour string
	analyst              *string
	arrived              *string
	lockHeld             bool
	lastBlock            int64
}

// items reads the items rows of a case, keyed by mark.
func (e env) items(ref string) map[string]itemValues {
	e.t.Helper()
	rows, err := e.app.Query(`SELECT mark, seal_no, status, coalesce(colour, ''), analyst, condition_arrived::text, lock_held, last_block
		FROM items WHERE case_ref = $1`, ref)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]itemValues{}
	for rows.Next() {
		var mark string
		var v itemValues
		if err := rows.Scan(&mark, &v.seal, &v.status, &v.colour, &v.analyst, &v.arrived, &v.lockHeld, &v.lastBlock); err != nil {
			e.t.Fatal(err)
		}
		out[mark] = v
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e env) wantStates(ref string, c workflow.CaseState, want map[string]workflow.ItemState) {
	e.t.Helper()
	got := e.stateOf(ref)
	if got.Case != c || !reflect.DeepEqual(got.Items, want) {
		e.t.Fatalf("state of %s = %s %v, want %s %v", ref, got.Case, got.Items, c, want)
	}
}

// documents lists the fingerprints of the case_files rows of a case, sorted.
func (e env) documents(ref string) []string {
	e.t.Helper()
	rows, err := e.app.Query(`SELECT encode(sha256, 'hex') FROM case_files WHERE case_ref = $1 ORDER BY 1`, ref)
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

// ---------- the happy path ----------

func TestApply_IOResubmitsARejectedCaseAsOneBlockAndTheLatestVersionIsInTheRows_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	old := e.caseBlocks(recvA)

	data := version(func(d map[string]any) {
		caseOf(d)["priority_requested"] = "critical"
		caseOf(d)["offence"] = "Cheating and forgery"
		itemOf(d, 0)["seal_no"] = sealNew
		itemOf(d, 1)["colour"] = "black"
	})
	b := e.applied(resubmit(t, io, recvA, data), data) // one block, holding the data signed

	env, _ := ledger.ParseEnvelope(b.Envelope)
	if len(env.Signatures) != 1 || env.Signatures[0].By != io.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the IO", env)
	}
	if got := e.caseBlocks(recvA); !reflect.DeepEqual(got[:len(old)], old) || len(got) != len(old)+1 {
		t.Fatal("the earlier blocks of the case must stay as they were")
	}
	e.wantStates(recvA, workflow.CaseSubmitted, map[string]workflow.ItemState{
		"M-1": workflow.ItemRegistered, "M-2": workflow.ItemRegistered})

	r := e.caseRow(recvA)
	if r.status != "registered" || r.requested != "critical" || r.approved.Valid || r.lastBlock != b.N {
		t.Errorf("case row = %+v, want registered, critical, not approved, block %d", r, b.N)
	}
	var offence string
	if err := e.app.QueryRow(`SELECT offence FROM cases WHERE case_ref = $1`, recvA).Scan(&offence); err != nil || offence != "Cheating and forgery" {
		t.Errorf("offence = %q, %v", offence, err)
	}
	items := e.items(recvA)
	for mark, want := range map[string]struct{ seal, colour string }{"M-1": {sealNew, ""}, "M-2": {"S-1001", "black"}} {
		got := items[mark]
		if got.seal != want.seal || got.colour != want.colour || got.status != "registered" || got.analyst != nil ||
			got.arrived != nil || got.lastBlock != b.N {
			t.Errorf("item %s = %+v, want seal %q colour %q, registered, no analyst, block %d", mark, got, want.seal, want.colour, b.N)
		}
	}
	q := e.queue("registered")
	if len(q) != 1 || q[0].CaseRef != recvA || q[0].PriorityRequested != "critical" {
		t.Errorf("queue = %+v, want the case with the latest requested priority", q)
	}
	e.rebuildsAsLive()
}

func TestCasesProject_GivesTheLatestVersionOfAResubmittedCase_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	b := e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) {
		itemOf(d, 0)["seal_no"] = sealNew
		d["items"] = d["items"].([]any)[:1]
	})))
	got, err := cases.Project(e.caseBlocks(recvA))
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if len(got.Cases) != 1 || got.Cases[0].LastBlock != b.N || len(got.Items) != 1 || got.Items[0].Item.SealNo != sealNew {
		t.Fatalf("Project = %+v, want the one case and the one item of block %d", got, b.N)
	}
}

// ---------- the item set ----------

func TestApply_ResubmissionAddsChangesAndRemovesItems_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	data := version(func(d map[string]any) {
		d["items"] = []any{itemOf(d, 0), newItem("M-3", "S-3003")} // M-2 removed, M-3 added
	})
	b := e.mustApply(resubmit(t, io, recvA, data))
	e.wantStates(recvA, workflow.CaseSubmitted, map[string]workflow.ItemState{
		"M-1": workflow.ItemRegistered, "M-3": workflow.ItemRegistered})
	items := e.items(recvA)
	if len(items) != 3 || items["M-2"].status != "removed" || items["M-2"].lastBlock != b.N ||
		items["M-3"].status != "registered" || items["M-3"].seal != "S-3003" || items["M-3"].lastBlock != b.N {
		t.Fatalf("items rows = %+v, want M-2 removed, M-3 registered by block %d", items, b.N)
	}

	// Acceptance takes exactly the items of the latest version.
	e.refusedRows(dsc(t, lm, recvA, "case.accepted", acceptData("M-1", "M-2")), workflow.ErrInvalid)
	e.mustApply(dsc(t, lm, recvA, "case.accepted", acceptData("M-1", "M-3")))
	// The removed item is no item of the case any more.
	e.refusedRows(dsc(t, tl, recvA, "items.assigned", assignData("M-2", an.ID)), workflow.ErrUnknownItem)
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-3", an.ID)))
	e.refusedRows(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-2"))), workflow.ErrUnknownItem)
	if got := e.items(recvA)["M-2"]; got.status != "removed" || got.analyst != nil || got.lastBlock != b.N {
		t.Errorf("removed item = %+v, want untouched after block %d", got, b.N)
	}
	e.rebuildsAsLive()
}

func TestApply_AnItemRemovedAndAddedBackIsRegisteredAgain_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) { d["items"] = d["items"].([]any)[:1] })))
	e.reject(recvA)
	b := e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) { itemOf(d, 1)["seal_no"] = "S-3002" })))
	e.wantStates(recvA, workflow.CaseSubmitted, map[string]workflow.ItemState{
		"M-1": workflow.ItemRegistered, "M-2": workflow.ItemRegistered})
	if got := e.items(recvA)["M-2"]; got.status != "registered" || got.seal != "S-3002" || got.lastBlock != b.N {
		t.Fatalf("M-2 = %+v, want registered with seal S-3002 at block %d", got, b.N)
	}
	e.rebuildsAsLive()
}

// A mark that differs from an earlier mark of the case only in letter case is refused, also when that item was removed.
func TestApply_AResubmittedMarkMayNotDifferOnlyInLetterCase_FR_ITEM_02(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	lower := version(func(d map[string]any) { itemOf(d, 1)["mark"] = "m-2" })
	e.refusedRows(resubmit(t, io, recvA, lower), workflow.ErrInvalid)
	e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) { d["items"] = d["items"].([]any)[:1] })))
	e.reject(recvA)
	e.refusedRows(resubmit(t, io, recvA, lower), workflow.ErrInvalid) // M-2 was a mark of an earlier version
	e.mustApply(resubmit(t, io, recvA, regReal("urgent")))            // the same spelling is fine
	e.rebuildsAsLive()
}

// case_files is add-only: the documents of the latest version are all listed, the earlier rows stay.
func TestApply_ResubmissionAddsTheRowsOfNewDocuments_FR_CASE_02(t *testing.T) {
	e := newEnv(t)
	e.storeNewEvidence()
	e.rejectedCase(recvA)
	e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) {
		d["documents"].([]any)[1].(map[string]any)["sha256"] = newListSHA
	})))
	want := []string{photoABC, photoABCDBC, newListSHA}
	slices.Sort(want)
	if got := e.documents(recvA); !reflect.DeepEqual(got, want) {
		t.Fatalf("case_files = %v, want %v", got, want)
	}
	e.rebuildsAsLive()
	if got := e.documents(recvA); !reflect.DeepEqual(got, want) {
		t.Fatalf("case_files after Rebuild = %v, want %v", got, want)
	}
}

// ---------- the latest version is what later steps compare with ----------

func TestApply_ReceiptComparesWithTheSealAndFingerprintOfTheLatestVersion_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.storeEvidenceFile()
	e.storeNewEvidence()
	e.registerRecv(recvA) // M-1 a device sealed S-1001, M-2 an uploaded file with fingerprint fileSHA
	e.reject(recvA)
	data := version(func(d map[string]any) {
		itemOf(d, 0)["seal_no"] = sealNew
		itemOf(d, 1)["type"] = "digital_files"
		d["documents"] = append(d["documents"].([]any), map[string]any{
			"kind": "other", "name": "Evidence files.bin", "sha256": newEvidenceSHA, "alg": "SHA-256", "mark": "M-2"})
	})
	e.mustApply(resubmit(t, io, recvA, data))
	e.accept(recvA, "urgent")
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))

	recv := func(upload bool, en map[string]any) ledger.Signed {
		return dsc(t, an, recvA, "items.received", recvData(upload, en))
	}
	seal := func(seen, registered string) map[string]any {
		return map[string]any{"mark": "M-1", "seal": map[string]any{"intact": true, "seen": seen, "registered": registered}}
	}
	file := func(computed, registered string) map[string]any {
		return map[string]any{"mark": "M-2", "seal": sealSeen(sealReg),
			"fingerprint": map[string]any{"computed": hashOf(computed), "registered": hashOf(registered)}}
	}
	e.refusedRows(recv(false, seal("S-1001", "S-1001")), workflow.ErrInvalid) // the old seal is no longer registered
	e.refusedRows(recv(false, seal("S-1001", sealNew)), workflow.ErrMismatch)
	e.refusedRows(recv(true, file(fileSHA, fileSHA)), workflow.ErrInvalid) // the old file is no longer registered
	e.refusedRows(recv(true, file(fileSHA, newEvidenceSHA)), workflow.ErrMismatch)
	e.mustApply(recv(false, seal(sealNew, sealNew)))
	e.mustApply(recv(true, file(newEvidenceSHA, newEvidenceSHA)))
	e.rebuildsAsLive()
}

func TestApply_AResubmittedCaseRunsToClosedWithTheNewSealAtReSealAndReturn_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) {
		itemOf(d, 0)["seal_no"] = sealNew
		d["items"] = d["items"].([]any)[:1]
	})))
	e.mustApply(dsc(t, lm, recvA, "case.accepted", acceptData("M-1")))
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID)))
	e.storeReportFiles()
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, map[string]any{
		"mark": "M-1", "seal": map[string]any{"intact": true, "seen": sealNew, "registered": sealNew}})))
	e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	only := releaseData(relEntry("M-1", repSHA1))
	e.mustApply(dsc(t, tl, recvA, "review.approved", only))
	e.mustApply(dsc(t, lm, recvA, "report.released", only))

	reseal := func(seal string) ledger.Signed {
		return dsc(t, an, recvA, "items.resealed", resealData(resealEntry("M-1", seal, photoABCDBC, photoABC)))
	}
	e.refusedRows(reseal(sealNew), workflow.ErrInvalid) // the registered seal of the latest version
	e.mustApply(reseal(newSeal1))
	e.refusedRows(dsc(t, io, recvA, "items.returned", giveBack(retEntry("M-1", sealNew))), workflow.ErrMismatch)
	e.mustApply(dsc(t, io, recvA, "items.returned", goodReturn1()))
	e.wantStates(recvA, workflow.CaseClosed, map[string]workflow.ItemState{"M-1": workflow.ItemReturned})
	e.rebuildsAsLive()
}

func TestApply_ASecondRejectionAndResubmissionWorksAndTheLastCounts_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) { itemOf(d, 0)["seal_no"] = "S-3009" })))
	e.reject(recvA)
	b := e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) { itemOf(d, 0)["seal_no"] = sealNew })))
	if got := e.items(recvA)["M-1"]; got.seal != sealNew || got.lastBlock != b.N {
		t.Fatalf("M-1 = %+v, want the seal of the second resubmission", got)
	}
	e.accept(recvA, "urgent")
	e.wantStates(recvA, workflow.CaseAccepted, map[string]workflow.ItemState{
		"M-1": workflow.ItemRegistered, "M-2": workflow.ItemRegistered})
	e.rebuildsAsLive()
}

// ---------- who ----------

func TestApply_OnlyThePresentIOOfTheCaseResubmits_FR_AUTH_03(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.rejectedCase(recvA)
	data := regReal("urgent")
	e.refusedRows(resubmit(t, io2, recvA, data), workflow.ErrNotIO)
	for _, a := range []actor{lm, tl, an, sa, au} {
		e.refusedRows(resubmit(t, a, recvA, data), workflow.ErrRole)
	}
	e.mustApply(ioChange(t, recvA, io2))
	e.refusedRows(resubmit(t, io, recvA, data), workflow.ErrNotIO)
	e.mustApply(resubmit(t, io2, recvA, data))
	var rowIO string
	if err := e.app.QueryRow(`SELECT io FROM cases WHERE case_ref = $1`, recvA).Scan(&rowIO); err != nil || rowIO != io2.ID {
		t.Fatalf("cases.io = %q, %v, want %q", rowIO, err, io2.ID)
	}
	e.rebuildsAsLive()
}

func TestApply_WhoResubmittedMayNotAcceptOrRejectEvenAfterARoleChange_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.rejectedCase(recvA)
	e.mustApply(ioChange(t, recvA, io2))
	e.mustApply(resubmit(t, io2, recvA, regReal("urgent")))
	io2LM := e.promote(io2, lm.Role, "Second IO")
	e.refusedRows(dsc(t, io2LM, recvA, "case.accepted", acceptData("M-1", "M-2")), workflow.ErrSelfReview)
	e.refusedRows(dsc(t, io2LM, recvA, "case.rejected", rejectData()), workflow.ErrSelfReview)
	e.accept(recvA, "urgent")
}

// ---------- state, kind, signature ----------

func TestApply_ResubmissionIsOnlyFromRejected_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	data := regReal("urgent")
	e.registerReal(recvA, "urgent")
	e.refusedRows(resubmit(t, io, recvA, data), workflow.ErrOutOfOrder) // submitted
	e.accept(recvA, "urgent")
	e.refusedRows(resubmit(t, io, recvA, data), workflow.ErrOutOfOrder)
	e.refusedRows(resubmit(t, io, recvB, data), workflow.ErrOutOfOrder) // never registered
	e.rejectedCase(recvB)
	e.mustApply(resubmit(t, io, recvB, data))
	e.refusedRows(resubmit(t, io, recvB, data), workflow.ErrOutOfOrder)
}

func TestApply_ResubmissionIsRefusedOnAHeldCase_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	e.place(recvA)
	e.refusedRows(resubmit(t, io, recvA, regReal("urgent")), workflow.ErrHeld)
}

func TestApply_ResubmissionNeedsOneValidDSCSignature_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	data := regReal("urgent")
	e.refusedRows(sess(t, io, recvA, "case.resubmitted", data), workflow.ErrWrongKind)
	e.refusedRows(jointly(t, recvA, "case.resubmitted", data, io, lm), workflow.ErrWrongKind)
	wrong := resubmit(t, io, recvA, data)
	wrong.Signatures = []ledger.Signature{sign(t, lm.Cert, io.ID, wrong.Content)} // the IO's name, another key
	e.refusedRows(wrong, cases.ErrRefused)
	changed := resubmit(t, io, recvA, data)
	changed.Content = []byte(strings.Replace(string(changed.Content), "Residence", "Office", 1))
	e.refusedRows(changed, cases.ErrRefused) // the signature does not cover the changed bytes
}

// ---------- the same checks as a registration ----------

func TestApply_ResubmissionPassesTheSameChecksAsARegistration_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	photo := func(sha string) []any { return []any{map[string]any{"alg": "SHA-256", "sha256": sha}} }
	for name, d := range map[string]map[string]any{
		"empty object":     {},
		"no items":         version(func(d map[string]any) { delete(d, "items") }),
		"empty item list":  version(func(d map[string]any) { d["items"] = []any{} }),
		"extra key":        version(func(d map[string]any) { d["note"] = "x" }),
		"same mark twice":  version(func(d map[string]any) { itemOf(d, 1)["mark"] = "m-1" }),
		"no legal number":  version(func(d map[string]any) { delete(caseOf(d), "fir") }),
		"unknown priority": version(func(d map[string]any) { caseOf(d)["priority_requested"] = "high" }),
		"document missing": version(func(d map[string]any) { d["documents"].([]any)[0].(map[string]any)["sha256"] = photoAbsent }),
		"photo not stored": version(func(d map[string]any) {
			itemOf(d, 0)["condition_seized"].(map[string]any)["photographs"] = photo(photoAbsent)
		}),
		"a lock PIN":        version(func(d map[string]any) { itemOf(d, 0)["type_fields"] = map[string]any{"pin": "1234"} }),
		"seal with a space": version(func(d map[string]any) { itemOf(d, 0)["seal_no"] = "S 1001" }),
		"seized in the future": version(func(d map[string]any) {
			itemOf(d, 0)["seized_at"] = now.Add(time.Hour).Format(time.RFC3339)
		}),
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(resubmit(t, io, recvA, d), workflow.ErrInvalid)
		})
	}
	e.t = t
	// The signed time is checked against the time of saving (SDS 3.6).
	e.staleAt(dscAt(t, io, recvA, "case.resubmitted", regReal("urgent"), now), now.Add(12*time.Minute))
	e.mustApply(resubmit(t, io, recvA, regReal("urgent")))
}

// ---------- rebuild refuses what Apply refuses ----------

func TestRebuild_RefusesAResubmissionThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	forged := func(e env) ledger.Signed {
		s := resubmit(e.t, io, recvA, regReal("urgent"))
		s.Signatures = []ledger.Signature{sign(e.t, lm.Cert, io.ID, s.Content)}
		return s
	}
	for _, c := range []struct {
		name string
		bad  func(e env) ledger.Signed
		want error
	}{
		{"by another IO", func(e env) ledger.Signed { return resubmit(e.t, io2, recvA, regReal("urgent")) }, workflow.ErrNotIO},
		{"by a lab manager", func(e env) ledger.Signed { return resubmit(e.t, lm, recvA, regReal("urgent")) }, workflow.ErrRole},
		{"with bad data", func(e env) ledger.Signed { return resubmit(e.t, io, recvA, map[string]any{"items": []any{}}) }, nil},
		{"with a file not stored", func(e env) ledger.Signed {
			return resubmit(e.t, io, recvA, version(func(d map[string]any) {
				d["documents"].([]any)[0].(map[string]any)["sha256"] = photoAbsent
			}))
		}, workflow.ErrInvalid},
		{"with a mark in another letter case", func(e env) ledger.Signed {
			return resubmit(e.t, io, recvA, version(func(d map[string]any) { itemOf(d, 1)["mark"] = "m-2" }))
		}, workflow.ErrInvalid},
		{"with a wrong signature", forged, cases.ErrRefused},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.addUser(io2, "Second IO")
			e.rejectedCase(recvA)
			e.rebuildsAsLive() // the control
			e.seedAssigned(c.bad(e))
			if c.want == nil {
				e.refusedRebuild(c.name)
				return
			}
			e.refusedRebuildIs(c.want, c.name)
		})
	}
}

// The stored form of the data is the registration's: a reader of the ledger parses both alike.
func TestApply_ResubmissionBlockHoldsTheDataInTheShapeOfARegistration_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	b := e.mustApply(resubmit(t, io, recvA, regReal("urgent")))
	keys := func(bl ledger.Block) []string {
		var got []string
		var m map[string]json.RawMessage
		env, err := ledger.ParseEnvelope(bl.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		var c struct{ Data json.RawMessage }
		if err := json.Unmarshal(env.Content, &c); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(c.Data, &m); err != nil {
			t.Fatal(err)
		}
		for k := range m {
			got = append(got, k)
		}
		slices.Sort(got)
		return got
	}
	if first, again := keys(e.caseBlocks(recvA)[0]), keys(b); !reflect.DeepEqual(first, again) {
		t.Fatalf("data keys %v, registration has %v", again, first)
	}
}
