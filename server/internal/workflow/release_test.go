package workflow_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.9; FR-WF-08, FR-WF-09, FR-WF-11, FR-LED-04, FR-AUD-12; SDS 5.2 and 10.1 to 10.3 rows 9 and 10; D-16, D-22, D-23).
//
// SRS FR-WF-08: "Release the reports of all items to the IO as one case report (the court package is added in P2,
// FR-CRT-01)". SDS 10.3 row 9: report.released, DSC, Lab Manager, "Not an author, and not the step 8 reviewer. 5.2". SDS 5.2
// step 4: the IO's signing program "fetches the report.released block and the item report.signed blocks it names ...
// fingerprints each downloaded item report and compares it with the fingerprint named in the release block, so an older
// superseded version cannot pass". SDS 10.3 row 10: report.downloaded, session, IO, "No change of state". SDS 10.2:
// FinalReview --> Released (Lab Manager releases). Neither the SRS nor the SDS names a combined case-report file: the case
// report is the set of the item reports, and the release block names the fingerprint of each. So there is NO case_report
// field (a block that carries one is refused as an unknown key). Done when (phases/, M4 F4.9): "One release block".
//
// API (new): none. report.released is tested through Apply and Rebuild. What F4.9 adds is the data check (checkContent),
// the working rows (writeDecision, case status "released" with last_block) and the same two hooks in Rebuild.
//
// DATA SHAPE (strict, as D-14 and D-17 to D-23). Exactly one key, "items": one entry for every item of the case, no mark
// missing, none twice, none that is not an item of the case. Each entry has "mark" and then exactly one of:
//
//	"report": {"alg": "SHA-256", "sha256": "<hex>"}   for an item that is "reported": the fingerprint of the report file of the
//	                                                   item's LATEST report.signed entry of the case, read from the ledger
//	"not_examined": true                              for an item that is "not_examined": it has no report to release
//
// A report on a not-examined item, a marker on a reported item, both, neither, a marker of false, a wrong alg, a missing,
// null or unknown key (case_report included) and a hash that is not the item's latest signed report (an older report after a
// return and a new report, the report of another item, any other hash) are ErrInvalid. The release does not check that the
// report file is stored: report.signed already did, and an item's latest report is the only hash the block may name.
//
// WHO AND WHEN. Lab Manager only (ErrRole, also for the other roles and the admin and auditor roles). Only in final_review
// (ErrOutOfOrder: tech_review, in_examination, released again). A session block is ErrWrongKind. Self-review stays as F4.8
// (tested there, with the valid data below). Order: state, role, shape and content (ErrInvalid), self-review, signature.
//
// ROWS (writeDecision). cases.status = "released" and cases.last_block = the block number. Items are not touched: they stay
// "reported" (or "not_examined") with their last_block. Rebuild writes the same rows and repeats every check from the blocks
// before each block (latest report included); nothing is written if one fails.
//
// AFTER RELEASE. report.downloaded (session, IO, released or resealed) is saved as a block and changes no state and no row.
// The F4.1 rules already allow it; these tests only show that it works after a real release. Its data is not pinned here
// (SDS 5.2: the fingerprints the signing program computed); the test sends the items with the fingerprints and checks that
// the block holds them unchanged.
//
// EXISTING TESTS CHANGED (setup only): review_test.go TestApply_TheFinalReviewIsRefusedToAnAuthorAndToTheTechnicalReviewer_FR_WF_11,
// the two report.released lines that expect ErrSelfReview (tlLM on recvA, anLM on recvA); their data was approveData()
// ("{}"), now goodRelease(). The lines that expect ErrOutOfOrder keep "{}" because the state is checked first.

// The second version of the report of M-1, written after a return. Digest computed independently with GNU coreutils 9.4
// `printf '%s' "<text>" | sha256sum`, and checked against the store in storeReport1v2.
const (
	repText1v2 = "Examination report for item M-1, second version: seal photograph added, no anomalies recorded."
	repSHA1v2  = "55e08afa13ed8f0807da5c3e1e23ec8a5f27250a5c0cc48752f6da00eaf2073b"
	// A digest that no file of the fixture has (the SHA-256 of the empty text).
	noSuchSHA = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

func (e env) storeReport1v2() {
	e.t.Helper()
	f, err := e.store.Put(e.ctx, strings.NewReader(repText1v2), "application/pdf", 1<<20, now)
	if err != nil {
		e.t.Fatal(err)
	}
	if hexOf(f.SHA256) != repSHA1v2 {
		e.t.Fatalf("stored %s, want %s", hexOf(f.SHA256), repSHA1v2)
	}
}

// relEntry is the entry of a reported item; relNotExamined the entry of an item signed "Not examined".
func relEntry(mark, sha string) map[string]any {
	return map[string]any{"mark": mark, "report": hashOf(sha)}
}

func relNotExamined(mark string) map[string]any {
	return map[string]any{"mark": mark, "not_examined": true}
}

func releaseData(entries ...map[string]any) map[string]any {
	es := []any{}
	for _, en := range entries {
		es = append(es, en)
	}
	return map[string]any{"items": es}
}

// goodRelease is the release of a case whose items were reported once (repSHA1 for M-1, repSHA2 for M-2).
func goodRelease() map[string]any {
	return releaseData(relEntry("M-1", repSHA1), relEntry("M-2", repSHA2))
}

// finalReview readies case ref in final review: M-1 reported by an, M-2 by an2, technical review approved by tl.
func (e env) finalReview(ref string) {
	e.t.Helper()
	e.reported(ref, an, an2)
	e.mustApply(dsc(e.t, tl, ref, "review.approved", approveData()))
}

// finalReviewNotExamined readies case ref in final review with M-1 reported and M-2 signed "Not examined".
func (e env) finalReviewNotExamined(ref string) {
	e.t.Helper()
	e.ready(ref, an, an)
	e.m1Reported(ref)
	e.mustApply(dsc(e.t, an, ref, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	e.mustApply(dsc(e.t, lm, ref, "item.not_examined", notExaminedData(neReason("M-2", neWhy))))
	e.mustApply(dsc(e.t, tl, ref, "review.approved", releaseData(relEntry("M-1", repSHA1), relNotExamined("M-2"))))
}

// finalReviewReReported readies case ref in final review after M-1 was returned in the final review and reported again with a
// new file: the latest report of M-1 is repSHA1v2, the older one repSHA1; M-2 stays on repSHA2.
func (e env) finalReviewReReported(ref string) {
	e.t.Helper()
	e.finalReview(ref)
	e.mustApply(dsc(e.t, lm, ref, "final.returned", returnData(returnReason("M-1", retWhy1))))
	e.storeReport1v2()
	en := repEntry("M-1", tool1, ver1)
	en["report"] = hashOf(repSHA1v2)
	e.mustApply(dsc(e.t, an, ref, "report.signed", reportData(en)))
	e.mustApply(dsc(e.t, tl, ref, "review.approved", releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))))
	e.wantCaseState(ref, workflow.CaseFinalReview, workflow.ItemReported, workflow.ItemReported)
}

// ---------- the happy paths: one release block ----------

func TestApply_LabManagerReleasesTheReportsOfAllItemsInOneBlock_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	m1, m2 := e.itemRow(recvA, "M-1"), e.itemRow(recvA, "M-2")
	data := goodRelease()
	b := e.applied(dsc(t, lm, recvA, "report.released", data), data) // exactly one block, holding the data signed

	if env, _ := ledger.ParseEnvelope(b.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != lm.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the lab manager", env)
	}
	e.wantCase(recvA, "released", b.N)
	if e.itemRow(recvA, "M-1") != m1 || e.itemRow(recvA, "M-2") != m2 {
		t.Fatal("a release changed the rows of the items")
	}
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemReported, workflow.ItemReported)
}

// An item signed "Not examined" is listed, with the marker and no report (FR-WF-17 counts it as finished).
func TestApply_ReleaseListsAnItemNotExaminedWithAMarkerAndNoReport_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.finalReviewNotExamined(recvA)
	m2 := e.itemRow(recvA, "M-2")
	data := releaseData(relEntry("M-1", repSHA1), relNotExamined("M-2"))
	b := e.applied(dsc(t, lm, recvA, "report.released", data), data)
	e.wantCase(recvA, "released", b.N)
	if e.itemRow(recvA, "M-2") != m2 {
		t.Fatal("a release changed the row of the item not examined")
	}
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemReported, workflow.ItemNotExamined)
}

// After a return and a new report the release names the new report only; the old one cannot pass (SDS 5.2 step 4).
func TestApply_ReleaseNamesTheLatestSignedReportOfAnItemNotAnOlderOne_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.finalReviewReReported(recvA)
	old := releaseData(relEntry("M-1", repSHA1), relEntry("M-2", repSHA2))
	e.refusedRows(dsc(t, lm, recvA, "report.released", old), workflow.ErrInvalid)

	data := releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))
	b := e.applied(dsc(t, lm, recvA, "report.released", data), data)
	e.wantCase(recvA, "released", b.N)
}

// ---------- refusals (one database; a refusal changes nothing, which refusedRows checks) ----------

// Case A is in final review with two reported items, B in final review with M-2 "Not examined", C in technical review.
func TestApply_ReleaseIsRefusedForBadDataKindRoleAndState_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	e.finalReviewNotExamined(recvB)
	e.reported(recvC, an, an2)

	with := func(f func(m map[string]any)) map[string]any {
		m := goodRelease()
		f(m)
		return m
	}
	entry := func(f func(en map[string]any)) map[string]any {
		en := relEntry("M-1", repSHA1)
		f(en)
		return releaseData(en, relEntry("M-2", repSHA2))
	}
	bad := []struct {
		ref  string
		name string
		data map[string]any
	}{
		{recvA, "empty object", map[string]any{}},
		{recvA, "no item", releaseData()},
		{recvA, "item missing", releaseData(relEntry("M-1", repSHA1))},
		{recvA, "other item missing", releaseData(relEntry("M-2", repSHA2))},
		{recvA, "extra item", releaseData(relEntry("M-1", repSHA1), relEntry("M-2", repSHA2), relEntry("M-3", repSHA2))},
		{recvA, "mark not in the case in place of an item", releaseData(relEntry("M-1", repSHA1), relEntry("M-9", repSHA2))},
		{recvA, "mark twice", releaseData(relEntry("M-1", repSHA1), relEntry("M-1", repSHA1))},
		{recvA, "mark twice and the other missing", releaseData(relEntry("M-1", repSHA1), relEntry("M-1", repSHA1), relEntry("M-2", repSHA2))},
		{recvA, "mark in other capitals", releaseData(relEntry("m-1", repSHA1), relEntry("M-2", repSHA2))},
		{recvA, "report of another item", releaseData(relEntry("M-1", repSHA2), relEntry("M-2", repSHA1))},
		{recvA, "report that is no report of the case", releaseData(relEntry("M-1", noSuchSHA), relEntry("M-2", repSHA2))},
		{recvA, "the tool log in place of the report", releaseData(relEntry("M-1", logSHA1), relEntry("M-2", repSHA2))},
		{recvA, "wrong alg", entry(func(en map[string]any) { en["report"] = map[string]any{"alg": "SHA-512", "sha256": repSHA1} })},
		{recvA, "alg in lower case", entry(func(en map[string]any) { en["report"] = map[string]any{"alg": "sha-256", "sha256": repSHA1} })},
		{recvA, "alg missing", entry(func(en map[string]any) { en["report"] = map[string]any{"sha256": repSHA1} })},
		{recvA, "sha256 missing", entry(func(en map[string]any) { en["report"] = map[string]any{"alg": "SHA-256"} })},
		{recvA, "report is text", entry(func(en map[string]any) { en["report"] = repSHA1 })},
		{recvA, "report missing for a reported item", entry(func(en map[string]any) { delete(en, "report") })},
		{recvA, "marker on a reported item", releaseData(relNotExamined("M-1"), relEntry("M-2", repSHA2))},
		{recvA, "report and marker", entry(func(en map[string]any) { en["not_examined"] = true })},
		{recvA, "mark missing", entry(func(en map[string]any) { delete(en, "mark") })},
		{recvA, "entry key unknown", entry(func(en map[string]any) { en["tool"] = tool1 })},
		{recvA, "case_report is not a field", with(func(m map[string]any) { m["case_report"] = hashOf(repSHA1) })},
		{recvA, "key unknown", with(func(m map[string]any) { m["reason"] = "ok" })},
		{recvB, "report for an item not examined", releaseData(relEntry("M-1", repSHA1), relEntry("M-2", repSHA2))},
		{recvB, "no marker and no report for an item not examined", releaseData(relEntry("M-1", repSHA1), map[string]any{"mark": "M-2"})},
		{recvB, "marker of false", releaseData(relEntry("M-1", repSHA1), map[string]any{"mark": "M-2", "not_examined": false})},
		{recvB, "marker is text", releaseData(relEntry("M-1", repSHA1), map[string]any{"mark": "M-2", "not_examined": "true"})},
		{recvB, "item not examined left out", releaseData(relEntry("M-1", repSHA1))},
	}
	for _, b := range bad {
		ok := t.Run("bad data: "+b.name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, lm, b.ref, "report.released", b.data), workflow.ErrInvalid)
		})
		if !ok {
			// A release that was wrongly accepted has changed the case, so the rest would fail for another reason.
			return
		}
	}
	e.t = t

	e.refusedRows(sess(t, lm, recvA, "report.released", goodRelease()), workflow.ErrWrongKind)
	// Only the Lab Manager (SDS 10.3 row 9); the role is checked before the data.
	for _, a := range []actor{tl, an, an2, io, sa, au} {
		e.refusedRows(dsc(t, a, recvA, "report.released", goodRelease()), workflow.ErrRole)
		e.refusedRows(dsc(t, a, recvA, "report.released", map[string]any{}), workflow.ErrRole)
	}
	// Only in final review; the state is checked before the data.
	e.refusedRows(dsc(t, lm, recvC, "report.released", goodRelease()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, lm, recvC, "report.released", map[string]any{}), workflow.ErrOutOfOrder)
}

// ---------- after the release ----------

func TestApply_AReleaseCannotBeRepeatedAndTheIOCanDownloadAfterIt_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	dl := map[string]any{"items": []any{relEntry("M-1", repSHA1), relEntry("M-2", repSHA2)}}
	// Before the release there is nothing to download.
	e.refusedRows(sess(t, io, recvA, "report.downloaded", dl), workflow.ErrOutOfOrder)
	rel := e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))

	rows := e.dump()
	b := e.applied(sess(t, io, recvA, "report.downloaded", dl), dl) // a session block: no state, no row changes
	if env, _ := ledger.ParseEnvelope(b.Envelope); len(env.Signatures) != 0 || env.Session == 0 {
		t.Fatalf("envelope = %+v, want a session block with no signature", env)
	}
	if !reflect.DeepEqual(e.dump(), rows) {
		t.Fatal("a download changed working rows")
	}
	e.wantCase(recvA, "released", rel.N)
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemReported, workflow.ItemReported)

	e.refusedRows(dsc(t, lm, recvA, "report.released", goodRelease()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, io, recvA, "report.downloaded", dl), workflow.ErrWrongKind)
	e.refusedRows(sess(t, an, recvA, "report.downloaded", dl), workflow.ErrRole)
	e.refusedRows(sess(t, lm, recvA, "report.downloaded", dl), workflow.ErrRole)
}

// ---------- Rebuild ----------

func TestRebuild_GivesTheSameRowsAsTheLiveReleaseBlocks_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))
	e.mustApply(sess(t, io, recvA, "report.downloaded", goodRelease()))
	e.finalReviewNotExamined(recvB)
	e.mustApply(dsc(t, lm, recvB, "report.released", releaseData(relEntry("M-1", repSHA1), relNotExamined("M-2"))))
	e.finalReviewReReported(recvC)
	e.mustApply(dsc(t, lm, recvC, "report.released", releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))))
	e.finalReview(caseP) // stays in final review

	live := e.dump()
	// Without these the comparison would prove nothing.
	for _, ref := range []string{recvA, recvB, recvC} {
		if r := e.caseRow(ref); r.status != "released" {
			t.Fatalf("live case row %s = %+v, want released", ref, r)
		}
	}
	if r := e.caseRow(caseP); r.status != "final_review" {
		t.Fatalf("live case row %s = %+v", caseP, r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// Each block is seeded with no check, as someone with insert rights could; Rebuild must refuse it and write nothing.
func TestRebuild_RefusesAReleaseThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(e env) // ends with the bad block seeded
		want  error
	}{
		{"a report that is not the latest of its item", func(e env) {
			e.finalReviewReReported(recvA)
			e.seedAssigned(dsc(e.t, lm, recvA, "report.released", releaseData(relEntry("M-1", repSHA1), relEntry("M-2", repSHA2))))
		}, workflow.ErrInvalid},
		{"a release that leaves an item out", func(e env) {
			e.finalReview(recvA)
			e.seedAssigned(dsc(e.t, lm, recvA, "report.released", releaseData(relEntry("M-1", repSHA1))))
		}, workflow.ErrInvalid},
		{"a report for an item not examined", func(e env) {
			e.finalReviewNotExamined(recvA)
			e.seedAssigned(dsc(e.t, lm, recvA, "report.released", goodRelease()))
		}, workflow.ErrInvalid},
		{"a release by a Team Lead", func(e env) {
			e.finalReview(recvA)
			e.seedAssigned(dsc(e.t, tl, recvA, "report.released", goodRelease()))
		}, workflow.ErrRole},
		{"a release by the technical reviewer", func(e env) {
			e.finalReview(recvA)
			e.seedAssigned(dsc(e.t, e.promote(tl, auth.LabManager, "Team Lead"), recvA, "report.released", goodRelease()))
		}, workflow.ErrSelfReview},
		{"a release before the case is in final review", func(e env) {
			e.reported(recvA, an, an2)
			e.seedAssigned(dsc(e.t, lm, recvA, "report.released", goodRelease()))
		}, workflow.ErrOutOfOrder},
		{"a release signed as a session action", func(e env) {
			e.finalReview(recvA)
			e.seedAssigned(sess(e.t, lm, recvA, "report.released", goodRelease()))
		}, workflow.ErrWrongKind},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			e.refusedRebuildIs(c.want, c.name)
		})
	}
}
