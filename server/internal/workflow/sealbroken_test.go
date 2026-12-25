package workflow_test

// F4.21 (FR-WF-05, FR-WF-05, D-77): a seal with the right number that is broken is recorded by the analyst with a note
// and a photograph. Work on the item waits until the Lab Manager signs, with a reason, that it goes on
// (item.seal_accepted) or that the item goes back (item.not_examined, as for a wrong seal).

import (
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	brokenNote = "The tape is cut along one side of the bag."
	goOnWhy    = "The IO confirms the bag was cut at the police station; see the seizure memo."
)

// brokenEntry is the receipt of a device whose seal is broken and has the right number.
func brokenEntry(mark string) map[string]any {
	return map[string]any{"mark": mark, "seal": map[string]any{"intact": false, "seen": sealReg, "registered": sealReg,
		"note": brokenNote, "photographs": []any{hashOf(photoABC)}}}
}

// brokenFile is the same for the uploaded file.
func brokenFile() map[string]any {
	e := fileEntry("M-2", fileSHA)
	e["seal"] = brokenEntry("M-2")["seal"]
	return e
}

func goOnData(mark string, upload bool) map[string]any {
	d := notExaminedData(neReason(mark, goOnWhy))
	if upload {
		d["upload"] = true
	}
	return d
}

// waiting readies case recvA with a broken seal recorded for M-1.
func (e env) waiting() ledger.Block {
	e.t.Helper()
	e.ready(recvA, an, an2)
	return e.mustApply(dsc(e.t, an, recvA, "items.received", recvData(false, brokenEntry("M-1"))))
}

func TestApply_ABrokenSealIsRecordedWithANoteAndAPhotographAndTheItemWaits_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	b := e.waiting()
	e.wantItem(recvA, "M-1", "seal_broken", an.ID, b.N)
	e.wantCase(recvA, "in_examination", b.N)
	e.storeReportFiles()
	for _, s := range []ledger.Signed{
		imageM1(t, an, recvA),
		dsc(t, an, recvA, "report.signed", goodReport("M-1")),
		reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2),
		dsc(t, an, recvA, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))),
		recvM1(t, an, recvA),
	} {
		e.refusedRows(s, workflow.ErrOutOfOrder)
	}
	named, err := workflow.NamedFiles(e.caseBlocks(recvA))
	if err != nil || !slices.ContainsFunc(named, func(sha [32]byte) bool { return hexOf(sha) == photoABC }) {
		t.Errorf("the photograph is not among the files of the case: %v", err)
	}
}

func TestApply_ABrokenSealWithoutNoteOrStoredPhotographIsRefused_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an2)
	for name, change := range map[string]func(seal map[string]any){
		"no note":                 func(s map[string]any) { delete(s, "note") },
		"blank note":              func(s map[string]any) { s["note"] = "  " },
		"no photographs":          func(s map[string]any) { delete(s, "photographs") },
		"an empty list":           func(s map[string]any) { s["photographs"] = []any{} },
		"a photo not stored":      func(s map[string]any) { s["photographs"] = []any{hashOf(fileSHA[:63] + "1")} },
		"a note on an intact one": func(s map[string]any) { s["intact"] = true; delete(s, "photographs") },
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			entry := brokenEntry("M-1")
			change(entry["seal"].(map[string]any))
			e.refusedRows(dsc(t, an, recvA, "items.received", recvData(false, entry)), workflow.ErrInvalid)
		})
	}
}

func TestApply_TheLabManagerLetsWorkGoOnAfterABrokenSeal_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.waiting()
	data := goOnData("M-1", false)
	e.refusedRows(dsc(t, tl, recvA, "item.seal_accepted", data), workflow.ErrRole)
	noReason := itemsData("M-1")
	noReason["reasons"] = []any{}
	e.refusedRows(dsc(t, lm, recvA, "item.seal_accepted", noReason), workflow.ErrInvalid)
	e.refusedRows(dsc(t, lm, recvA, "item.seal_accepted", goOnData("M-1", true)), workflow.ErrInvalid)

	b := e.applied(dsc(t, lm, recvA, "item.seal_accepted", data), data)
	e.wantItem(recvA, "M-1", "received", an.ID, b.N)
	e.mustApply(imageM1(t, an, recvA))
	e.rebuildsAsLive()
}

func TestApply_AnUploadedFileWithABrokenSealIsVerifiedOnceWorkGoesOn_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an2)
	b := e.mustApply(dsc(t, an2, recvA, "items.received", recvData(true, brokenFile())))
	e.wantItem(recvA, "M-2", "seal_broken", an2.ID, b.N)
	e.refusedRows(dsc(t, lm, recvA, "item.seal_accepted", goOnData("M-2", false)), workflow.ErrInvalid)
	data := goOnData("M-2", true)
	b = e.applied(dsc(t, lm, recvA, "item.seal_accepted", data), data)
	e.wantItem(recvA, "M-2", "verified", an2.ID, b.N)
}

func TestApply_TheLabManagerSendsAnItemWithABrokenSealBack_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.waiting()
	b := e.mustApply(dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-1", neWhy))))
	e.wantItem(recvA, "M-1", "not_examined", an.ID, b.N)
	e.refusedRows(imageM1(t, an, recvA), workflow.ErrOutOfOrder)
	e.rebuildsAsLive()
}

// Two different persons: who recorded the broken seal does not decide on it, also after a change of role.
func TestApply_WhoRecordedTheBrokenSealDoesNotDecideOnIt_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.waiting()
	anLM := e.promote(an, auth.LabManager, "Analyst")
	e.refusedRows(dsc(t, anLM, recvA, "item.seal_accepted", goOnData("M-1", false)), workflow.ErrSelfReview)
	e.refusedRows(dsc(t, anLM, recvA, "item.not_examined", notExaminedData(neReason("M-1", neWhy))), workflow.ErrSelfReview)
}
