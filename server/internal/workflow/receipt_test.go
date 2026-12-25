package workflow_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.5; FR-WF-05, FR-WF-09, FR-LED-04; SDS 10.1 and 10.3 rows items.received, item.imaged, item.mismatch; D-16).
//
// SRS FR-WF-05: the analyst confirms receipt and seal condition, and for an uploaded file the fingerprint, "with one
// signature". For a device a second signed block records the fingerprint taken when the image was made and again when it
// was verified. "A mismatch stops the step and is recorded as a signed block. Who handed the item over is recorded."
// SDS 10.3: items.received "If it differs, the step is refused and item.mismatch is signed instead"; item.imaged "the
// fingerprint at imaging = at verification. If not, item.mismatch is signed instead"; all three are the item's analyst.
//
// READING OF "REFUSED AND FLAGGED" (decision 1). Refused: Apply saves NO block and changes NO row and returns the new
// error workflow.ErrMismatch (not ErrInvalid: the data is well formed, the evidence does not match). Flagged: the analyst
// then signs the separate action item.mismatch, which is a block and puts the item in state "mismatch" (D-16). The refused
// receipt is never in the ledger; the mismatch block is the record. ErrMismatch is not ErrInvalid, and not ErrOutOfOrder.
//
// API assumed (package workflow, new):
//
//	var ErrMismatch    error // the seal number or fingerprint in a receipt, or the two image fingerprints, differ
//	var ErrNotAssigned error // the actor has the analyst role, but is not the analyst assigned to the item
//
// No other new exported name is needed: everything is tested through Apply and Rebuild.
//
// The check order inside Apply stays: state (ErrOutOfOrder), role (ErrRole), then the data: its shape (ErrInvalid), the
// analyst of the item (ErrNotAssigned), the registered values (ErrInvalid when the block claims a registered value that is
// not the one in the ledger), and last the comparison (ErrMismatch). Then the signature.
//
// DATA SHAPES (decision 2). "items" and "upload" keep the meaning F4.1 gave them (a list of marks; upload is a block-wide
// yes, left out for devices), so StateOf, Next and Action are unchanged. Every other key is strict, as in D-14/D-17/D-19:
// missing, unknown and repeated keys, nulls, wrong types, blank text, invalid UTF-8 are ErrInvalid. A hash is always
// {"alg":"SHA-256","sha256":"<64 lower-case hex>"}; any other alg, uppercase or short hex, or a bare string is ErrInvalid.
//
//	items.received
//	  {"items": ["M-1"], "upload": true,                      // upload only for uploaded files
//	   "handed_over_by": {"name": "...", "rank": "...", "id": "..."},   // name required; rank, id optional (as in acceptance)
//	   "receipts": [ one per mark, no more, no less:
//	     {"mark": "M-1",
//	      "seal": {"intact": true, "seen": "S-1001", "registered": "S-1001"},
//	      "fingerprint": {"computed": {alg, sha256}, "registered": {alg, sha256}}   // present exactly when upload is true
//	     }]}
//	item.imaged   (one item for each block; the imaging of one device)
//	  {"items": ["M-1"], "imaged": {alg, sha256}, "verified": {alg, sha256}}
//	  The SDS example shows one alg beside two hashes; CLAUDE.md 6 says "the algorithm name stored next to every hash", and
//	  documents and photographs are {alg, sha256}, so each hash carries its own alg. The SDS names no tool or version for
//	  imaging (tool and version are FR-WF-06, the report), so none is recorded here; a "tool" key is an unknown key.
//	item.mismatch
//	  {"items": ["M-1", "M-2"], "mismatches": [ at least one entry for each mark in items, none for another mark:
//	     {"mark": "M-1", "kind": "seal",        "registered": "S-1001", "seen": "S-9999"},
//	     {"mark": "M-2", "kind": "fingerprint", "registered": {alg, sha256}, "computed": {alg, sha256}},
//	     {"mark": "M-1", "kind": "image",       "imaged": {alg, sha256}, "verified": {alg, sha256}} ]}
//	  Each entry must really differ (equal values are ErrInvalid: not a mismatch), and a "registered" value must be the one
//	  in the ledger. kind "image" is for devices only; kind "fingerprint" is for uploaded files only.
//
// WHAT "REGISTERED" MEANS (decision 3). The registered values come from the case.registered block in the LEDGER (never
// from the working tables, which a table owner can change): the seal is the item's seal_no; the registered fingerprint of an
// uploaded file is the sha256 of the case document of kind "other" whose mark is the item's mark (FR-CASE-02: documents are
// fingerprinted at intake; kind "other" may carry a mark, and source_part_a is the source's letter, not the evidence). An
// item is an uploaded file exactly when its type is digital_files: upload=true on any other item, and a receipt without
// upload for a digital_files item, are ErrInvalid (otherwise an analyst could skip the fingerprint check by calling the item a device).
// The server does not compute the fingerprint here: the prepare step (a later feature) computes it from the stored file;
// Apply compares what the signed block says with the registered value.
//
// SEAL "NO" (decision 4, changed by D-77). A broken seal (intact=false) with the right seal number is RECORDED, not refused,
// with a note and a photograph; the item then waits for the Lab Manager (F4.21, sealbroken_test.go). A seal NUMBER that is not
// the registered one is a mismatch and is refused. Undo cost: low (one test).
//
// WHO (decision 5). Only the analyst assigned to the item may sign items.received, item.imaged and item.mismatch for it.
// The assigned analyst is read from the case's blocks (the latest items.assigned block that names the item), under the ledger
// lock, never from items.analyst, which is a working copy. Other analysts: ErrNotAssigned. Other roles: ErrRole as before.
// (item.reassigned is F4.13; until then the analyst of an item is the one of its items.assigned block.)
//
// WORKING ROWS. Through writeDecision (the F4.3/F4.4 hook), for each of the three actions: each named item gets
// status = the state Next gave and last_block = the block number; the case gets status = the state Next gave and
// last_block = the block number. Nothing else changes, items.analyst included. A refused action changes no row.
//
// workflow.Rebuild writes the same rows from the stored blocks and, for these three actions, repeats what Apply checked,
// with the users and the assigned analyst as at that block: DSC block, signed by an analyst active at that block, who is
// the analyst of the item by the earlier blocks, valid data, registered values as in the case.registered block, no
// mismatch, a valid signature. Nothing is written if one check fails.
//
// EXISTING TESTS CHANGED (setup only): apply_test.go TestApply_DSCActionAfterFullPathBuildsTheStateFromTheLedger_FR_LED_04.

const (
	recvA = "50/2026"
	recvB = "51/2026"
	// FIPS 180-2 Appendix A.3: SHA-256 of one million 'a'. The uploaded evidence file of the fixture.
	fileSHA = "cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0"
	sealReg = "S-1001" // seal_no of every item of regReal
)

// storeEvidenceFile puts the one-million-'a' file into the write-once store, as the intake stores an uploaded file.
func (e env) storeEvidenceFile() {
	e.t.Helper()
	f, err := e.store.Put(e.ctx, strings.NewReader(strings.Repeat("a", 1_000_000)), "application/octet-stream", 1<<21, now)
	if err != nil {
		e.t.Fatal(err)
	}
	if got := hexOf(f.SHA256); got != fileSHA {
		e.t.Fatalf("stored %s, want %s", got, fileSHA)
	}
}

func hexOf(b [32]byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 64)
	for i, x := range b {
		out[2*i], out[2*i+1] = digits[x>>4], digits[x&15]
	}
	return string(out)
}

// registerRecv registers case ref through cases.Register: regReal with M-1 a mobile and M-2 a digital_files item whose
// evidence file (fileSHA) is a document of kind "other" with mark M-2. The file must be stored (storeEvidenceFile).
func (e env) registerRecv(ref string) {
	e.t.Helper()
	d := regReal("urgent")
	m2 := d["items"].([]any)[1].(map[string]any)
	m2["type"] = "digital_files"
	d["documents"] = append(d["documents"].([]any),
		map[string]any{"kind": "other", "name": "Evidence files.bin", "sha256": fileSHA, "alg": "SHA-256", "mark": "M-2"})
	if _, err := cases.Register(e.ctx, e.app, dsc(e.t, io, ref, "case.registered", d), now, pki().pool, e.lists); err != nil {
		e.t.Fatalf("register %s: %v", ref, err)
	}
}

// ready registers and accepts case ref and assigns M-1 to a1 and M-2 to a2. It returns the number of the assignment block.
func (e env) ready(ref string, a1, a2 actor) int64 {
	e.t.Helper()
	e.storeEvidenceFile()
	e.registerRecv(ref)
	e.accept(ref, "urgent")
	return e.mustApply(dsc(e.t, tl, ref, "items.assigned", assignData("M-1", a1.ID, "M-2", a2.ID))).N
}

func hashOf(h string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": h} }

func sealSeen(seen string) map[string]any {
	return map[string]any{"intact": true, "seen": seen, "registered": sealReg}
}

// devEntry is the receipt of a device whose seal is as registered.
func devEntry(mark string) map[string]any {
	return map[string]any{"mark": mark, "seal": sealSeen(sealReg)}
}

// fileEntry is the receipt of an uploaded file with the fingerprint computed on receipt.
func fileEntry(mark, computed string) map[string]any {
	return map[string]any{"mark": mark, "seal": sealSeen(sealReg),
		"fingerprint": map[string]any{"computed": hashOf(computed), "registered": hashOf(fileSHA)}}
}

func marksOf(entries []map[string]any) []any {
	out, seen := []any{}, map[string]bool{}
	for _, en := range entries {
		m := en["mark"].(string)
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

func recvData(upload bool, entries ...map[string]any) map[string]any {
	rs := []any{}
	for _, en := range entries {
		rs = append(rs, en)
	}
	d := map[string]any{
		"items":          marksOf(entries),
		"handed_over_by": map[string]any{"name": "SI Ravi Kumar", "rank": "Sub-Inspector", "id": "PS-4471"},
		"receipts":       rs,
	}
	if upload {
		d["upload"] = true
	}
	return d
}

func imagedData(mark, imaged, verified string) map[string]any {
	return map[string]any{"items": []any{mark}, "imaged": hashOf(imaged), "verified": hashOf(verified)}
}

func mismatchData(entries ...map[string]any) map[string]any {
	ms := []any{}
	for _, en := range entries {
		ms = append(ms, en)
	}
	return map[string]any{"items": marksOf(entries), "mismatches": ms}
}

func sealMis(mark, seen string) map[string]any {
	return map[string]any{"mark": mark, "kind": "seal", "registered": sealReg, "seen": seen}
}

func fileMis(mark, computed string) map[string]any {
	return map[string]any{"mark": mark, "kind": "fingerprint", "registered": hashOf(fileSHA), "computed": hashOf(computed)}
}

func imageMis(mark, imaged, verified string) map[string]any {
	return map[string]any{"mark": mark, "kind": "image", "imaged": hashOf(imaged), "verified": hashOf(verified)}
}

// signedData reads the data of the content the analyst signed, as stored in the block.
func signedData(t *testing.T, b ledger.Block) map[string]any {
	t.Helper()
	env, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(env.Content, &c); err != nil {
		t.Fatal(err)
	}
	return c.Data
}

// asJSON is what a map becomes after one trip through JSON, to compare with a stored block.
func asJSON(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// applied applies s and checks that the stored block holds exactly the data the analyst signed.
func (e env) applied(s ledger.Signed, data map[string]any) ledger.Block {
	e.t.Helper()
	before := e.countBlocks()
	b := e.mustApply(s)
	if got := e.countBlocks(); got != before+1 {
		e.t.Fatalf("one action saved %d blocks, want exactly 1", got-before)
	}
	if got, want := signedData(e.t, b), asJSON(e.t, data); !reflect.DeepEqual(got, want) {
		e.t.Fatalf("stored data = %v, want %v", got, want)
	}
	return b
}

// ---------- the receipt: device ----------

func TestApply_DeviceReceiptIsOneBlockAndTheItemIsReceived_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	assign := e.ready(recvA, an, an)
	data := recvData(false, devEntry("M-1"))
	b := e.applied(dsc(t, an, recvA, "items.received", data), data)

	e.wantItem(recvA, "M-1", "received", an.ID, b.N)
	e.wantItem(recvA, "M-2", "assigned", an.ID, assign) // not named: untouched
	if r := e.caseRow(recvA); r.status != "in_examination" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want in_examination at block %d", r, b.N)
	}
	if got := e.stateOf(recvA); got.Case != workflow.CaseInExamination || got.Items["M-1"] != workflow.ItemReceived {
		t.Fatalf("state = %+v", got)
	}
}

// Who handed the item over is recorded (FR-WF-05): it is in the signed block, and a block without it is refused (below).
func TestApply_ReceiptRecordsWhoHandedTheItemOverAndTheSealSeen_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	b := e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	d := signedData(t, b)
	who, _ := d["handed_over_by"].(map[string]any)
	if who["name"] != "SI Ravi Kumar" || who["rank"] != "Sub-Inspector" || who["id"] != "PS-4471" {
		t.Errorf("handed_over_by = %v", who)
	}
	rs, _ := d["receipts"].([]any)
	seal, _ := rs[0].(map[string]any)["seal"].(map[string]any)
	if len(rs) != 1 || seal["intact"] != true || seal["seen"] != sealReg || seal["registered"] != sealReg {
		t.Errorf("seal in the block = %v", seal)
	}
}

// ---------- the receipt: uploaded file, one signature for receipt, seal and fingerprint ----------

func TestApply_UploadReceiptIsOneBlockAndTheItemIsVerified_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	data := recvData(true, fileEntry("M-2", fileSHA))
	b := e.applied(dsc(t, an, recvA, "items.received", data), data) // seal and fingerprint: ONE block, ONE signature
	if env, _ := ledger.ParseEnvelope(b.Envelope); len(env.Signatures) != 1 {
		t.Fatalf("%d signatures, want 1", len(env.Signatures))
	}
	e.wantItem(recvA, "M-2", "verified", an.ID, b.N)
	if r := e.itemRow(recvA, "M-1"); r.status != "assigned" {
		t.Fatalf("M-1 = %+v, want assigned", r)
	}
	if r := e.caseRow(recvA); r.status != "in_examination" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v", r)
	}
	// The block holds the registered fingerprint and the one computed, each with its algorithm name (CLAUDE.md 6).
	fp := signedData(t, b)["receipts"].([]any)[0].(map[string]any)["fingerprint"].(map[string]any)
	if !reflect.DeepEqual(fp["computed"], map[string]any{"alg": "SHA-256", "sha256": fileSHA}) ||
		!reflect.DeepEqual(fp["registered"], map[string]any{"alg": "SHA-256", "sha256": fileSHA}) {
		t.Errorf("fingerprint in the block = %v", fp)
	}
}

// ---------- mismatch is refused ----------

func TestApply_UploadReceiptWithAnotherFingerprintIsRefusedAndSavesNothing_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.refusedRows(dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", photoABC))), workflow.ErrMismatch)
	if got := e.stateOf(recvA); got.Items["M-2"] != workflow.ItemAssigned {
		t.Fatalf("a refused receipt moved the item: %+v", got)
	}
}

func TestApply_ReceiptWithAnotherSealNumberIsRefusedAndSavesNothing_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	for name, seal := range map[string]map[string]any{
		"seal intact, other number": {"intact": true, "seen": "S-9999", "registered": sealReg},
		"seal broken, other number": {"intact": false, "seen": "S-9999", "registered": sealReg},
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			entry := map[string]any{"mark": "M-1", "seal": seal}
			e.refusedRows(dsc(t, an, recvA, "items.received", recvData(false, entry)), workflow.ErrMismatch)
		})
	}
	// An uploaded file whose fingerprint is right but whose seal number is wrong is refused too.
	bad := fileEntry("M-2", fileSHA)
	bad["seal"] = sealSeen("S-9999")
	e.refusedRows(dsc(t, an, recvA, "items.received", recvData(true, bad)), workflow.ErrMismatch)
}

func TestApply_MismatchIsNotAnInvalidDataError_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	_, err := e.apply(dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", photoABC))))
	if !errors.Is(err, workflow.ErrMismatch) || errors.Is(err, workflow.ErrInvalid) || errors.Is(err, workflow.ErrOutOfOrder) {
		t.Fatalf("err = %v, want ErrMismatch alone", err)
	}
}

// A broken seal with the right number is recorded, not refused (decision 4).
func TestApply_BrokenSealWithTheRightNumberIsRecordedNotRefused_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	entry := map[string]any{"mark": "M-1", "seal": map[string]any{"intact": false, "seen": sealReg, "registered": sealReg,
		"note": "Tape cut", "photographs": []any{hashOf(photoABC)}}}
	data := recvData(false, entry)
	b := e.applied(dsc(t, an, recvA, "items.received", data), data)
	e.wantItem(recvA, "M-1", "seal_broken", an.ID, b.N)
	seal := signedData(t, b)["receipts"].([]any)[0].(map[string]any)["seal"].(map[string]any)
	if seal["intact"] != false {
		t.Errorf("the block does not say the seal was broken: %v", seal)
	}
}

// ---------- the registered values are the ledger's ----------

// A block cannot name a "registered" value of its own: that would make any seal or file match.
func TestApply_ReceiptThatNamesAnotherRegisteredValueIsInvalid_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	t.Run("seal", func(t *testing.T) {
		e := e
		e.t = t
		entry := map[string]any{"mark": "M-1", "seal": map[string]any{"intact": true, "seen": "S-7777", "registered": "S-7777"}}
		e.refusedRows(dsc(t, an, recvA, "items.received", recvData(false, entry)), workflow.ErrInvalid)
	})
	t.Run("fingerprint", func(t *testing.T) {
		e := e
		e.t = t
		entry := fileEntry("M-2", photoABC)
		entry["fingerprint"] = map[string]any{"computed": hashOf(photoABC), "registered": hashOf(photoABC)}
		e.refusedRows(dsc(t, an, recvA, "items.received", recvData(true, entry)), workflow.ErrInvalid)
	})
}

// A table owner can change the working copy of an item. The registered values are read from the case.registered block.
func TestApply_RegisteredSealIsReadFromTheLedgerNotTheWorkingTable_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	if _, err := e.super.Exec(`UPDATE items SET seal_no = 'S-FORGED' WHERE case_ref = $1`, recvA); err != nil {
		t.Fatal(err)
	}
	forged := map[string]any{"mark": "M-1", "seal": map[string]any{"intact": true, "seen": "S-FORGED", "registered": "S-FORGED"}}
	e.refused(dsc(t, an, recvA, "items.received", recvData(false, forged)), workflow.ErrInvalid)
	e.refusedRows(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE items SET seal_no = $2 WHERE case_ref = $1`, recvA, sealReg); err != nil {
		t.Fatal(err)
	}
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
}

// ---------- the mismatch is recorded as its own signed block ----------

func TestApply_FileMismatchIsRecordedAsASignedBlockAndTheItemIsInMismatch_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.refused(dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", photoABC))), workflow.ErrMismatch)
	data := mismatchData(fileMis("M-2", photoABC))
	b := e.applied(dsc(t, an, recvA, "item.mismatch", data), data)
	e.wantItem(recvA, "M-2", "mismatch", an.ID, b.N)
	if r := e.itemRow(recvA, "M-1"); r.status != "assigned" {
		t.Fatalf("M-1 = %+v", r)
	}
	if r := e.caseRow(recvA); r.status != "assigned" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want assigned (the other item is not finished) at block %d", r, b.N)
	}
	// Both fingerprints that differ are in the signed block, each with its algorithm.
	m := signedData(t, b)["mismatches"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(m["registered"], hashOf(fileSHA)) || !reflect.DeepEqual(m["computed"], hashOf(photoABC)) {
		t.Errorf("mismatch entry = %v", m)
	}
	// The item is out of the receipt step now: a second receipt is out of order.
	e.refusedRows(dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))), workflow.ErrOutOfOrder)
}

func TestApply_SealMismatchOfADeviceIsRecordedFromAssigned_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	data := mismatchData(sealMis("M-1", "S-9999"))
	b := e.applied(dsc(t, an, recvA, "item.mismatch", data), data)
	e.wantItem(recvA, "M-1", "mismatch", an.ID, b.N)
}

func TestApply_ImageMismatchIsRefusedThenRecordedAndTheItemIsInMismatch_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	r := e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	e.refusedRows(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABCDBC)), workflow.ErrMismatch)
	e.wantItem(recvA, "M-1", "received", an.ID, r.N) // still received, as before
	data := mismatchData(imageMis("M-1", photoABC, photoABCDBC))
	b := e.applied(dsc(t, an, recvA, "item.mismatch", data), data)
	e.wantItem(recvA, "M-1", "mismatch", an.ID, b.N)
	if r := e.caseRow(recvA); r.status != "in_examination" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v", r)
	}
}

func TestApply_MismatchWithDataThatIsNotAMismatchIsInvalid_FR_WF_05(t *testing.T) {
	other := fileMis("M-2", photoABC)
	for name, d := range map[string]map[string]any{
		"seals are equal":                           mismatchData(sealMis("M-1", sealReg)),
		"fingerprints are equal":                    mismatchData(fileMis("M-2", fileSHA)),
		"image fingerprints are equal":              mismatchData(imageMis("M-1", photoABC, photoABC)),
		"registered seal is not the registered one": mismatchData(map[string]any{"mark": "M-1", "kind": "seal", "registered": "S-7777", "seen": "S-9999"}),
		"registered fingerprint is not the registered one": mismatchData(map[string]any{"mark": "M-2", "kind": "fingerprint",
			"registered": hashOf(photoABC), "computed": hashOf(photoABCDBC)}),
		"fingerprint kind on a device":   mismatchData(map[string]any{"mark": "M-1", "kind": "fingerprint", "registered": hashOf(fileSHA), "computed": hashOf(photoABC)}),
		"image kind on an uploaded file": mismatchData(imageMis("M-2", photoABC, photoABCDBC)),
		"unknown kind":                   mismatchData(map[string]any{"mark": "M-1", "kind": "colour", "registered": "a", "seen": "b"}),
		"no entry for an item":           {"items": []any{"M-1", "M-2"}, "mismatches": []any{sealMis("M-1", "S-9999")}},
		"entry for a mark not in items":  {"items": []any{"M-1"}, "mismatches": []any{sealMis("M-1", "S-9999"), other}},
		"no mismatches key":              {"items": []any{"M-1"}},
		"empty mismatches":               {"items": []any{"M-1"}, "mismatches": []any{}},
		"unknown key":                    {"items": []any{"M-1"}, "mismatches": []any{sealMis("M-1", "S-9999")}, "reason": "x"},
		"unknown key in an entry":        mismatchData(map[string]any{"mark": "M-1", "kind": "seal", "registered": sealReg, "seen": "S-9999", "note": "x"}),
		"seal seen is blank":             mismatchData(sealMis("M-1", " ")),
		"fingerprint alg is not SHA-256": mismatchData(map[string]any{"mark": "M-2", "kind": "fingerprint", "registered": hashOf(fileSHA), "computed": map[string]any{"alg": "SHA-1", "sha256": photoABC}}),
		"fingerprint is a bare string":   mismatchData(map[string]any{"mark": "M-2", "kind": "fingerprint", "registered": hashOf(fileSHA), "computed": photoABC}),
		"fingerprint is in upper case":   mismatchData(map[string]any{"mark": "M-2", "kind": "fingerprint", "registered": hashOf(fileSHA), "computed": hashOf(strings.ToUpper(photoABC))}),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t) // one database each, so a wrongly accepted block does not change the next case
			e.ready(recvA, an, an)
			e.refusedRows(dsc(t, an, recvA, "item.mismatch", d), workflow.ErrInvalid)
		})
	}
}

// ---------- imaging: the second block of a device ----------

func TestApply_ImagingWithEqualFingerprintsVerifiesTheDevice_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	data := imagedData("M-1", photoABC, photoABC)
	b := e.applied(dsc(t, an, recvA, "item.imaged", data), data)
	e.wantItem(recvA, "M-1", "verified", an.ID, b.N)
	if r := e.caseRow(recvA); r.status != "in_examination" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v", r)
	}
	// The algorithm name is stored next to each of the two fingerprints (CLAUDE.md 6).
	d := signedData(t, b)
	for _, k := range []string{"imaged", "verified"} {
		if !reflect.DeepEqual(d[k], map[string]any{"alg": "SHA-256", "sha256": photoABC}) {
			t.Errorf("%s in the block = %v", k, d[k])
		}
	}
}

func TestApply_ImagingBeforeReceiptOrOfAnUploadedFileIsOutOfOrder_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.refusedRows(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)), workflow.ErrOutOfOrder) // assigned, not received
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))))
	e.refusedRows(dsc(t, an, recvA, "item.imaged", imagedData("M-2", photoABC, photoABC)), workflow.ErrOutOfOrder) // already verified
}

func TestApply_ImagingWithBadDataIsInvalid_FR_WF_05(t *testing.T) {
	good := func() map[string]any { return imagedData("M-1", photoABC, photoABC) }
	without := func(k string) map[string]any { d := good(); delete(d, k); return d }
	with := func(k string, v any) map[string]any { d := good(); d[k] = v; return d }
	for name, d := range map[string]map[string]any{
		"no imaged":                 without("imaged"),
		"no verified":               without("verified"),
		"verified is a bare string": with("verified", photoABC),
		"alg SHA-1":                 with("imaged", map[string]any{"alg": "SHA-1", "sha256": photoABC}),
		"alg in lower case":         with("imaged", map[string]any{"alg": "sha-256", "sha256": photoABC}),
		"no alg":                    with("verified", map[string]any{"sha256": photoABC}),
		"hash in upper case":        with("imaged", hashOf(strings.ToUpper(photoABC))),
		"hash too short":            with("verified", hashOf(photoABC[:63])),
		"hash is not hex":           with("verified", hashOf(strings.Repeat("g", 64))),
		"unknown key tool":          with("tool", "FTK Imager 4.7"),
		"unknown key in a hash":     with("imaged", map[string]any{"alg": "SHA-256", "sha256": photoABC, "tool": "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.ready(recvA, an, an)
			e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
			e.refusedRows(dsc(t, an, recvA, "item.imaged", d), workflow.ErrInvalid)
			e.mustApply(dsc(t, an, recvA, "item.imaged", good())) // after the refusal the good block is accepted
		})
	}
}

// ---------- bad receipt data ----------

func TestApply_ReceiptWithBadDataIsInvalidAndSavesNothing_FR_WF_05(t *testing.T) {
	dev := func(f func(d map[string]any)) map[string]any { d := recvData(false, devEntry("M-1")); f(d); return d }
	devEntryOf := func(d map[string]any) map[string]any { return d["receipts"].([]any)[0].(map[string]any) }
	up := func(f func(d map[string]any)) map[string]any {
		d := recvData(true, fileEntry("M-2", fileSHA))
		f(d)
		return d
	}
	upEntryOf := devEntryOf
	fpOf := func(d map[string]any) map[string]any { return upEntryOf(d)["fingerprint"].(map[string]any) }
	cases := map[string]map[string]any{
		"no handed_over_by":       dev(func(d map[string]any) { delete(d, "handed_over_by") }),
		"handed_over_by is blank": dev(func(d map[string]any) { d["handed_over_by"] = map[string]any{"name": " "} }),
		"handed_over_by unknown key": dev(func(d map[string]any) {
			d["handed_over_by"] = map[string]any{"name": "SI R", "phone": "1"}
		}),
		"no receipts":              dev(func(d map[string]any) { delete(d, "receipts") }),
		"empty receipts":           dev(func(d map[string]any) { d["receipts"] = []any{} }),
		"receipt for another mark": dev(func(d map[string]any) { d["receipts"] = []any{devEntry("M-2")} }),
		"mark twice in receipts": dev(func(d map[string]any) {
			d["receipts"] = []any{devEntry("M-1"), devEntry("M-1")}
		}),
		"no seal":                dev(func(d map[string]any) { delete(devEntryOf(d), "seal") }),
		"seal intact not a bool": dev(func(d map[string]any) { devEntryOf(d)["seal"].(map[string]any)["intact"] = "yes" }),
		"seal intact missing":    dev(func(d map[string]any) { delete(devEntryOf(d)["seal"].(map[string]any), "intact") }),
		"seal seen blank":        dev(func(d map[string]any) { devEntryOf(d)["seal"].(map[string]any)["seen"] = "" }),
		"seal registered missing": dev(func(d map[string]any) {
			delete(devEntryOf(d)["seal"].(map[string]any), "registered")
		}),
		"seal unknown key":  dev(func(d map[string]any) { devEntryOf(d)["seal"].(map[string]any)["colour"] = "red" }),
		"entry unknown key": dev(func(d map[string]any) { devEntryOf(d)["note"] = "x" }),
		"top-level unknown": dev(func(d map[string]any) { d["tool"] = "x" }),
		"fingerprint on a device receipt": dev(func(d map[string]any) {
			devEntryOf(d)["fingerprint"] = fileEntry("M-1", fileSHA)["fingerprint"]
		}),
		"upload on a device": {"items": []any{"M-1"}, "upload": true, "handed_over_by": map[string]any{"name": "SI R"},
			"receipts": []any{fileEntry("M-1", fileSHA)}},
		"upload file received as a device": recvData(false, devEntry("M-2")),
		"upload with no fingerprint":       up(func(d map[string]any) { delete(upEntryOf(d), "fingerprint") }),
		"fingerprint computed missing":     up(func(d map[string]any) { delete(fpOf(d), "computed") }),
		"fingerprint registered missing":   up(func(d map[string]any) { delete(fpOf(d), "registered") }),
		"fingerprint unknown key":          up(func(d map[string]any) { fpOf(d)["salt"] = "x" }),
		"computed alg SHA-1":               up(func(d map[string]any) { fpOf(d)["computed"] = map[string]any{"alg": "SHA-1", "sha256": fileSHA} }),
		"computed has no alg":              up(func(d map[string]any) { fpOf(d)["computed"] = map[string]any{"sha256": fileSHA} }),
		"computed in upper case":           up(func(d map[string]any) { fpOf(d)["computed"] = hashOf(strings.ToUpper(fileSHA)) }),
		"computed too short":               up(func(d map[string]any) { fpOf(d)["computed"] = hashOf(fileSHA[:60]) }),
		"computed is a bare string":        up(func(d map[string]any) { fpOf(d)["computed"] = fileSHA }),
	}
	for name, d := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.ready(recvA, an, an)
			e.refusedRows(dsc(t, an, recvA, "items.received", d), workflow.ErrInvalid)
			e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1")))) // the good block, after the refusal
		})
	}
}

func TestApply_ReceiptTwiceIsOutOfOrder_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	e.refusedRows(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))), workflow.ErrOutOfOrder)
}

// ---------- only the assigned analyst ----------

func TestApply_OnlyTheAnalystAssignedToTheItemMayReceiveImageOrFlagIt_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an2) // M-1 is an's, M-2 is an2's
	t.Run("another analyst receives a device", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, an2, recvA, "items.received", recvData(false, devEntry("M-1"))), workflow.ErrNotAssigned)
	})
	t.Run("another analyst receives an uploaded file", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))), workflow.ErrNotAssigned)
	})
	t.Run("another analyst flags a mismatch", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, an2, recvA, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))), workflow.ErrNotAssigned)
	})
	t.Run("another role", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, tl, recvA, "items.received", recvData(false, devEntry("M-1"))), workflow.ErrRole)
	})
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	t.Run("another analyst images", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, an2, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)), workflow.ErrNotAssigned)
	})
	// Each analyst can do the step of their own item.
	e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(t, an2, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))))
}

// The analyst of an item is the one the ledger names. items.analyst is a working copy: changing it changes nobody's right.
func TestApply_TheAssignedAnalystIsReadFromTheLedgerNotTheWorkingTable_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	for _, set := range []string{`'u-an2'`, `NULL`} {
		if _, err := e.super.Exec(`UPDATE items SET analyst = `+set+` WHERE case_ref = $1 AND mark = 'M-1'`, recvA); err != nil {
			t.Fatal(err)
		}
		e.refused(dsc(t, an2, recvA, "items.received", recvData(false, devEntry("M-1"))), workflow.ErrNotAssigned)
	}
	e.refusedRows(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE items SET analyst = $2 WHERE case_ref = $1 AND mark = 'M-1'`, recvA, an.ID); err != nil {
		t.Fatal(err)
	}
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1")))) // the ledger says an
	if r := e.itemRow(recvA, "M-1"); r.status != "received" {
		t.Fatalf("M-1 = %+v", r)
	}
}

// ---------- the full path of a device and the rebuild ----------

func TestRebuild_GivesTheSameRowsAsTheLiveReceiptsImagingsAndMismatches_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeEvidenceFile()
	e.recvPaths()
	live := e.dump()
	// Without this the comparison would prove nothing.
	if r := e.itemRow(recvA, "M-1"); r.status != "verified" {
		t.Fatalf("live rows do not hold the steps: %+v", r)
	}
	if r := e.itemRow(recvA, "M-2"); r.status != "verified" {
		t.Fatalf("live rows do not hold the steps: %+v", r)
	}
	if r := e.itemRow(recvB, "M-1"); r.status != "mismatch" {
		t.Fatalf("live rows do not hold the steps: %+v", r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// recvPaths makes three cases: A has a device received and imaged and a file received; B has a device whose image
// fingerprints differ and a file whose fingerprint differs, each recorded as item.mismatch; C stays registered.
// The evidence file must be stored first.
func (e env) recvPaths() {
	e.t.Helper()
	e.registerRecv(recvA)
	e.accept(recvA, "urgent")
	e.mustApply(dsc(e.t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.registerRecv(recvB)
	e.accept(recvB, "routine")
	e.mustApply(dsc(e.t, tl, recvB, "items.assigned", assignData("M-1", an2.ID, "M-2", an2.ID)))
	e.registerReal("52/2026", "routine")

	e.mustApply(dsc(e.t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	e.mustApply(dsc(e.t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(e.t, an, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))))

	e.mustApply(dsc(e.t, an2, recvB, "items.received", recvData(false, devEntry("M-1"))))
	e.mustApply(dsc(e.t, an2, recvB, "item.mismatch", mismatchData(imageMis("M-1", photoABC, photoABCDBC))))
	e.mustApply(dsc(e.t, an2, recvB, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
}

// The analyst is judged as at the block: deactivated later, a receipt that was valid stays valid.
func TestRebuild_AcceptsAReceiptByAnAnalystDeactivatedLater_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an2)
	e.mustApply(dsc(t, an2, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))))
	e.deactivate(an2, "Analyst Two")
	live := e.dump()
	if r := e.itemRow(recvA, "M-2"); r.status != "verified" { // without this the comparison would prove nothing
		t.Fatalf("live rows do not hold the receipt: %+v", r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild refused a receipt made while the analyst was active: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

func TestRebuild_RefusesAReceiptByAnAnalystWhoWasNotTheItemsAnalystAtTheBlock_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an) // both items are an's
	e.seedAssigned(dsc(t, an2, recvA, "items.received", recvData(false, devEntry("M-1"))))
	e.refusedRebuild("a receipt by an analyst the item was not assigned to")
}

func TestRebuild_RefusesAnImagingAndAMismatchByAnAnalystWhoWasNotTheItemsAnalyst_FR_LED_04(t *testing.T) {
	t.Run("imaging", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
		e.seedAssigned(dsc(t, an2, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
		e.refusedRebuild("an imaging by another analyst")
	})
	t.Run("mismatch", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.seedAssigned(dsc(t, an2, recvA, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))))
		e.refusedRebuild("a mismatch by another analyst")
	})
}

func TestRebuild_RefusesAReceiptThatRecordsAMismatch_FR_LED_04(t *testing.T) {
	t.Run("fingerprint", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.seedAssigned(dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", photoABC))))
		e.refusedRebuild("an upload receipt whose fingerprint differs")
	})
	t.Run("seal number", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		entry := map[string]any{"mark": "M-1", "seal": map[string]any{"intact": true, "seen": "S-9999", "registered": sealReg}}
		e.seedAssigned(dsc(t, an, recvA, "items.received", recvData(false, entry)))
		e.refusedRebuild("a receipt whose seal number differs")
	})
	t.Run("image fingerprints", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
		e.seedAssigned(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABCDBC)))
		e.refusedRebuild("an imaging whose fingerprints differ")
	})
}

func TestRebuild_RefusesAReceiptWithAFalseRegisteredValueOrBadData_FR_LED_04(t *testing.T) {
	t.Run("registered seal is not the registered one", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		entry := map[string]any{"mark": "M-1", "seal": map[string]any{"intact": true, "seen": "S-7777", "registered": "S-7777"}}
		e.seedAssigned(dsc(t, an, recvA, "items.received", recvData(false, entry)))
		e.refusedRebuild("a receipt with a false registered seal")
	})
	t.Run("no handed_over_by", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		d := recvData(false, devEntry("M-1"))
		delete(d, "handed_over_by")
		e.seedAssigned(dsc(t, an, recvA, "items.received", d))
		e.refusedRebuild("a receipt that does not say who handed the item over")
	})
	t.Run("a mismatch that is not one", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.seedAssigned(dsc(t, an, recvA, "item.mismatch", mismatchData(sealMis("M-1", sealReg))))
		e.refusedRebuild("an item.mismatch of equal values")
	})
}

func TestRebuild_RefusesAReceiptWithAWrongSignatureOrAsASessionBlock_FR_LED_04(t *testing.T) {
	t.Run("wrong signature", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		s := dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1")))
		s.Signatures = []ledger.Signature{sign(t, an2.Cert, an.ID, s.Content)} // the analyst's name, another key
		e.seedAssigned(s)
		e.refusedRebuild("a receipt with a wrong signature")
	})
	t.Run("session block", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.seedAssigned(sess(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
		e.refusedRebuild("a receipt saved as a session block")
	})
	t.Run("wrong role", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.seedAssigned(dsc(t, tl, recvA, "items.received", recvData(false, devEntry("M-1"))))
		e.refusedRebuild("a receipt by a team lead")
	})
}
