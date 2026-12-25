package workflow_test

// D-76 (Q4; SDS 10.1, 10.3 row 9): uploaded files count as kept with the release of the case. The release block says
// so in the entry of each uploaded file ("kept": true), so the Lab Manager's signature covers it. A release signed
// before D-76 has no such mark: its files are kept by hand with item.kept, as before.

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// kept marks a release entry as an uploaded file that is kept with the release.
func kept(entry map[string]any) map[string]any {
	entry["kept"] = true
	return entry
}

// keptRelease is goodRelease with M-2, the uploaded file, kept.
func keptRelease() map[string]any {
	return releaseData(relEntry("M-1", repSHA1), kept(relEntry("M-2", repSHA2)))
}

// uploadsOnly readies case ref in final review with one item, M-2, an uploaded file.
func (e env) uploadsOnly(ref string) {
	e.t.Helper()
	e.storeEvidenceFile()
	d := regReal("urgent")
	m2 := d["items"].([]any)[1].(map[string]any)
	m2["type"] = "digital_files"
	d["items"] = []any{m2}
	d["documents"] = append(d["documents"].([]any),
		map[string]any{"kind": "other", "name": "Evidence files.bin", "sha256": fileSHA, "alg": "SHA-256", "mark": "M-2"})
	if _, err := cases.Register(e.ctx, e.app, dsc(e.t, io, ref, "case.registered", d), now, pki().pool, e.lists); err != nil {
		e.t.Fatal(err)
	}
	a := acceptData("M-2")
	a["priority"] = "urgent"
	e.mustApply(dsc(e.t, lm, ref, "case.accepted", a))
	e.mustApply(dsc(e.t, tl, ref, "items.assigned", assignData("M-2", an.ID)))
	e.storeReportFiles()
	e.mustApply(dsc(e.t, an, ref, "items.received", recvData(true, fileEntry("M-2", fileSHA))))
	e.mustApply(dsc(e.t, an, ref, "report.signed", goodReport("M-2")))
	e.mustApply(dsc(e.t, tl, ref, "review.approved", releaseData(relEntry("M-2", repSHA2))))
}

// prepare asks what the server asks before an officer signs.
func (e env) prepare(s ledger.Signed) error {
	e.t.Helper()
	tx, err := e.app.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = workflow.Check(e.ctx, tx, s.Content, func([]cases.Document) error { return nil })
	return err
}

func (e env) sameAfterRebuild() {
	e.t.Helper()
	live := e.dump()
	e.dropRows()
	if err := e.rebuild(); err != nil {
		e.t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		e.t.Fatalf("rebuilt rows differ\nlive:    %v\nrebuilt: %v", live, got)
	}
}

func TestApply_ACaseOfUploadedFilesOnlyClosesAtTheRelease_D76(t *testing.T) {
	e := newEnv(t)
	e.uploadsOnly(recvA)
	b := e.mustApply(dsc(t, lm, recvA, "report.released", releaseData(kept(relEntry("M-2", repSHA2)))))
	e.wantCase(recvA, "closed", b.N)
	e.wantItem(recvA, "M-2", "kept", an.ID, b.N)
	e.sameAfterRebuild()
}

func TestApply_AMixedCaseClosesWhenTheDeviceIsReturned_D76(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	b := e.mustApply(dsc(t, lm, recvA, "report.released", keptRelease()))
	e.wantCase(recvA, "released", b.N)
	e.wantItem(recvA, "M-2", "kept", an2.ID, b.N)
	e.refusedRows(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-2", keepWhy))), workflow.ErrOutOfOrder)
	b = e.mustApply(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-1", keepWhy))))
	e.wantCase(recvA, "closed", b.N)
	e.sameAfterRebuild()
}

// The release covers every uploaded file, and a device is never kept by it.
func TestApply_AReleaseMarksExactlyTheUploadedFilesAsKept_D76(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	// Refused before anybody signs: the server saves only what it prepared.
	if err := e.prepare(dsc(t, lm, recvA, "report.released", goodRelease())); !errors.Is(err, workflow.ErrInvalid) {
		t.Fatalf("prepare a release that leaves an uploaded file out: %v, want ErrInvalid", err)
	}
	if err := e.prepare(dsc(t, lm, recvA, "report.released", keptRelease())); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	for name, d := range map[string]map[string]any{
		"a device marked": releaseData(kept(relEntry("M-1", repSHA1)), kept(relEntry("M-2", repSHA2))),
		"a mark that is false": releaseData(relEntry("M-1", repSHA1), map[string]any{"mark": "M-2",
			"report": hashOf(repSHA2), "kept": false}),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, lm, recvA, "report.released", d), workflow.ErrInvalid)
		})
	}
	// Only a release keeps anything.
	e.mustApply(dsc(t, lm, recvA, "final.returned", returnData(returnReason("M-1", retWhy1))))
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	e.refusedRows(dsc(t, tl, recvA, "review.approved", keptRelease()), workflow.ErrInvalid)
}

// A ledger written before D-76: the release says nothing of the uploaded file and the Lab Manager kept it by hand.
func TestRebuild_AcceptsAFileKeptByHandAfterAnOlderRelease_D76(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	e.seedAssigned(dsc(t, lm, recvA, "report.released", goodRelease()))
	e.seedAssigned(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if r := e.itemRow(recvA, "M-2"); r.status != "kept" {
		t.Fatalf("M-2 = %+v, want kept", r)
	}
	if r := e.caseRow(recvA); r.status != "released" {
		t.Fatalf("case = %+v, want released", r)
	}
}

func TestApply_TheAmendedReportOfAnUploadedFileIsReleasedAndTheCaseClosesAgain_D76(t *testing.T) {
	e := newEnv(t)
	e.uploadsOnly(recvA)
	e.mustApply(dsc(t, lm, recvA, "report.released", releaseData(kept(relEntry("M-2", repSHA2)))))
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-2")))
	e.storeReport1v2()
	d := goodReport("M-2")
	rep := d["reports"].([]any)[0].(map[string]any)
	rep["report"], rep["changes"] = hashOf(repSHA1v2), "A wrong time was corrected."
	e.mustApply(dsc(t, an, recvA, "report.signed", d))
	e.mustApply(dsc(t, tl, recvA, "review.approved", releaseData(relEntry("M-2", repSHA1v2))))
	b := e.mustApply(dsc(t, lm, recvA, "report.released", releaseData(kept(relEntry("M-2", repSHA1v2)))))
	e.wantCase(recvA, "closed", b.N)
	e.wantItem(recvA, "M-2", "kept", an.ID, b.N)
	e.sameAfterRebuild()
}
