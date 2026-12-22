package workflow_test

// RULES UNDER TEST (F4.15; FR-WF-04; SDS 10.1, 10.3).
//
// item.reassigned is saved by workflow.Apply. Data: {"items": marks, "analyst": new analyst}, plus
// "absent_reason": text only when the present analyst does not sign. The actor is the Team Lead.
//
//	item                                          signatures, in this order, over the same content
//	never received                                Team Lead                              (no "absent_reason")
//	received since the latest registration        Team Lead, present analyst, new analyst
//	received since the latest registration        Team Lead, new analyst                 (with "absent_reason")
//
// "Received" means an items.received block names it since the latest registration, also when an earlier change put its
// state back to "assigned": once the item has been handed over, the Team Lead never changes it alone again. The actor
// is the Team Lead; the rules row names no other role.
//
// The present analyst is the one of the ledger. The new one is an active analyst and not the present one. One block may
// name several items only if the signers are the same for all. Every named item goes to "assigned" (SDS 10.1), so after
// a change following receipt the new analyst signs the receipt and seal check (and the fingerprint) again. From the block
// on only the new analyst acts on the item. The items row gets the new analyst, status "assigned" and last_block.

import (
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const absentWhy = "The analyst is in hospital and cannot sign; the court date is close."

func reassignData(analyst string, marks ...string) map[string]any {
	d := itemsData(marks...)
	d["analyst"] = analyst
	return d
}

func absentData(analyst, why string, marks ...string) map[string]any {
	d := reassignData(analyst, marks...)
	d["absent_reason"] = why
	return d
}

func reassign(t testing.TB, ref string, data map[string]any, signers ...actor) ledger.Signed {
	t.Helper()
	return jointly(t, ref, "item.reassigned", data, signers...)
}

// signersIn returns who signed block b, in order.
func signersIn(t *testing.T, b ledger.Block) []string {
	t.Helper()
	env, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range env.Signatures {
		out = append(out, s.By)
	}
	return out
}

func recvM1(t testing.TB, a actor, ref string) ledger.Signed {
	t.Helper()
	return dsc(t, a, ref, "items.received", recvData(false, devEntry("M-1")))
}

func imageM1(t testing.TB, a actor, ref string) ledger.Signed {
	t.Helper()
	return dsc(t, a, ref, "item.imaged", imagedData("M-1", photoABC, photoABC))
}

func recvM2(t testing.TB, a actor, ref string) ledger.Signed {
	t.Helper()
	return dsc(t, a, ref, "items.received", recvData(true, fileEntry("M-2", fileSHA)))
}

// ---------- before receipt: the Team Lead alone ----------

func TestApply_TeamLeadAloneChangesTheAnalystBeforeReceipt_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	n := e.ready(recvA, an, an)
	data := reassignData(an2.ID, "M-1")
	b := e.applied(reassign(t, recvA, data, tl), data)

	if got := signersIn(t, b); !reflect.DeepEqual(got, []string{tl.ID}) {
		t.Fatalf("signed by %v, want the team lead alone", got)
	}
	e.wantItem(recvA, "M-1", "assigned", an2.ID, b.N)
	e.wantItem(recvA, "M-2", "assigned", an.ID, n)
	e.wantCaseState(recvA, workflow.CaseAssigned, workflow.ItemAssigned, workflow.ItemAssigned)
	e.wantCase(recvA, "assigned", b.N)
	e.refusedRows(recvM1(t, an, recvA), workflow.ErrNotAssigned)
	e.mustApply(recvM1(t, an2, recvA))
	e.rebuildsAsLive()
}

func TestApply_AChangeBeforeEveryItemIsAssignedKeepsTheCaseState_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(recvA)
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID)))
	b := e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl))
	e.wantCaseState(recvA, workflow.CaseAccepted, workflow.ItemAssigned, workflow.ItemRegistered)
	e.wantItem(recvA, "M-1", "assigned", an2.ID, b.N)
	e.rebuildsAsLive()
}

// ---------- after receipt: three signatures ----------

func TestApply_AfterReceiptTheTeamLeadAndBothAnalystsSignAndTheNewOneStartsAgain_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.storeReportFiles()
	e.mustApply(recvM1(t, an, recvA))
	e.mustApply(recvM2(t, an, recvA))
	data := reassignData(an2.ID, "M-1")
	b := e.applied(reassign(t, recvA, data, tl, an, an2), data)

	if got := signersIn(t, b); !reflect.DeepEqual(got, []string{tl.ID, an.ID, an2.ID}) {
		t.Fatalf("signed by %v, want team lead, present analyst, new analyst", got)
	}
	e.wantItem(recvA, "M-1", "assigned", an2.ID, b.N)
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemAssigned, workflow.ItemVerified)
	e.wantCase(recvA, "in_examination", b.N)

	// The new analyst checks the seal again before anything else (SDS 10.1).
	e.refusedRows(imageM1(t, an2, recvA), workflow.ErrOutOfOrder)
	e.refusedRows(recvM1(t, an, recvA), workflow.ErrNotAssigned)
	e.refusedRows(dsc(t, an, recvA, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))), workflow.ErrNotAssigned)
	e.mustApply(recvM1(t, an2, recvA))
	e.refusedRows(imageM1(t, an, recvA), workflow.ErrNotAssigned)
	e.mustApply(imageM1(t, an2, recvA))
	e.refusedRows(dsc(t, an, recvA, "report.signed", goodReport("M-1")), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-1")))
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-2"))) // M-2 stayed with the first analyst

	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))
	e.refusedRows(dsc(t, an, recvA, "items.resealed", goodReseal1()), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, an2, recvA, "items.resealed", goodReseal1()))
	e.rebuildsAsLive()
}

func TestApply_AVerifiedUploadedFileIsChangedAndItsFingerprintCheckedAgain_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.mustApply(recvM2(t, an, recvA)) // verified
	b := e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-2"), tl, an, an2))
	e.wantItem(recvA, "M-2", "assigned", an2.ID, b.N)
	e.refusedRows(recvM2(t, an, recvA), workflow.ErrNotAssigned)
	e.refusedRows(dsc(t, an2, recvA, "items.received", recvData(true, fileEntry("M-2", photoABC))), workflow.ErrMismatch)
	e.mustApply(recvM2(t, an2, recvA))
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemAssigned, workflow.ItemVerified)
	e.rebuildsAsLive()
}

func TestApply_AfterAReviewReturnTheNewAnalystReportsAndTheReleaseNamesThatReport_FR_WF_07(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an)
	e.mustApply(dsc(t, tl, recvA, "review.returned", returnData(returnReason("M-1", retWhy1))))
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2))
	e.storeReport1v2()
	e.mustApply(recvM1(t, an2, recvA))
	e.mustApply(imageM1(t, an2, recvA))
	en := repEntry("M-1", tool1, ver1)
	en["report"] = hashOf(repSHA1v2)
	e.mustApply(dsc(t, an2, recvA, "report.signed", reportData(en)))
	latest := releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))
	e.refusedRows(dsc(t, tl, recvA, "review.approved", approveData()), workflow.ErrInvalid)
	e.mustApply(dsc(t, tl, recvA, "review.approved", latest))
	e.mustApply(dsc(t, lm, recvA, "report.released", latest))
	e.rebuildsAsLive()
}

func TestApply_TeamLeadAndNewAnalystSignWithTheReasonForTheAbsence_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.mustApply(recvM1(t, an, recvA))
	e.mustApply(imageM1(t, an, recvA))
	data := absentData(an2.ID, absentWhy, "M-1")
	b := e.applied(reassign(t, recvA, data, tl, an2), data) // the reason is in the signed data

	if got := signersIn(t, b); !reflect.DeepEqual(got, []string{tl.ID, an2.ID}) {
		t.Fatalf("signed by %v, want team lead and new analyst", got)
	}
	e.wantItem(recvA, "M-1", "assigned", an2.ID, b.N)
	e.refusedRows(recvM1(t, an, recvA), workflow.ErrNotAssigned)
	e.mustApply(recvM1(t, an2, recvA))
	e.rebuildsAsLive()
}

// After a change the item is "assigned" again, but it has been handed over: the next change is not the Team Lead's alone.
func TestApply_ASecondChangeAfterReceiptStillNeedsBothAnalysts_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.ready(recvA, an, an)
	e.mustApply(recvM1(t, an, recvA))
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2))
	next := reassignData(an3.ID, "M-1")
	e.refusedRows(reassign(t, recvA, next, tl), workflow.ErrWrongKind)
	e.refusedRows(reassign(t, recvA, next, tl, an, an3), workflow.ErrInvalid) // the present analyst is the last named
	b := e.mustApply(reassign(t, recvA, next, tl, an2, an3))
	e.wantItem(recvA, "M-1", "assigned", an3.ID, b.N)

	// The third change, the present analyst absent.
	b = e.mustApply(reassign(t, recvA, absentData(an.ID, absentWhy, "M-1"), tl, an))
	e.wantItem(recvA, "M-1", "assigned", an.ID, b.N)
	e.refusedRows(recvM1(t, an3, recvA), workflow.ErrNotAssigned)
	e.mustApply(recvM1(t, an, recvA))
	e.rebuildsAsLive()
}

func TestApply_AnItemHandedOverAndOneNeverReceivedDoNotShareABlock_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.ready(recvA, an, an)
	e.mustApply(recvM1(t, an, recvA))
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2)) // M-1 is "assigned" again
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-2"), tl))          // M-2 never received
	both := reassignData(an3.ID, "M-1", "M-2")
	e.refusedBuilt(reassign(t, recvA, both, tl), workflow.ErrInvalid)
	e.refusedBuilt(reassign(t, recvA, both, tl, an2, an3), workflow.ErrInvalid)
	e.mustApply(reassign(t, recvA, reassignData(an3.ID, "M-2"), tl))
}

// ---------- several items in one block ----------

func TestApply_OneBlockChangesSeveralItemsWithTheSameSigners_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.mustApply(recvM1(t, an, recvA))
	e.mustApply(recvM2(t, an, recvA))
	b := e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1", "M-2"), tl, an, an2))
	e.wantItem(recvA, "M-1", "assigned", an2.ID, b.N)
	e.wantItem(recvA, "M-2", "assigned", an2.ID, b.N)
	e.rebuildsAsLive()
}

// Before receipt the Team Lead alone signs, so items of different present analysts may share a block.
func TestApply_OneBlockChangesItemsOfDifferentAnalystsBeforeReceipt_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.ready(recvA, an, an2)
	b := e.mustApply(reassign(t, recvA, reassignData(an3.ID, "M-1", "M-2"), tl))
	e.wantItem(recvA, "M-1", "assigned", an3.ID, b.N)
	e.wantItem(recvA, "M-2", "assigned", an3.ID, b.N)
	e.rebuildsAsLive()
}

func TestApply_OneBlockMayNotNameItemsWithDifferentSigners_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.ready(recvA, an, an2) // two present analysts, both items received
	e.mustApply(recvM1(t, an, recvA))
	e.mustApply(recvM2(t, an2, recvA))
	both := reassignData(an3.ID, "M-1", "M-2")
	e.refusedBuilt(reassign(t, recvA, both, tl, an, an3), workflow.ErrInvalid)
	e.refusedBuilt(reassign(t, recvA, both, tl, an2, an3), workflow.ErrInvalid)
	e.refusedBuilt(reassign(t, recvA, both, tl, an, an2, an3), workflow.ErrInvalid)

	e.ready(recvB, an, an) // M-1 received, M-2 not: one needs three signatures, the other one
	e.mustApply(recvM1(t, an, recvB))
	mixed := reassignData(an2.ID, "M-1", "M-2")
	e.refusedBuilt(reassign(t, recvB, mixed, tl, an, an2), workflow.ErrInvalid)
	e.refusedBuilt(reassign(t, recvB, mixed, tl), workflow.ErrInvalid)

	// The control: one item by itself, with its own signers, is accepted.
	e.mustApply(reassign(t, recvA, reassignData(an3.ID, "M-1"), tl, an, an3))
	e.mustApply(reassign(t, recvB, reassignData(an2.ID, "M-2"), tl))
}

// ---------- refusals ----------

func TestApply_ChangeOfAnalystAfterReceiptNeedsExactlyTheRightSigners_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.ready(recvA, an, an)
	e.mustApply(recvM1(t, an, recvA))
	good := reassignData(an2.ID, "M-1")
	absent := absentData(an2.ID, absentWhy, "M-1")
	for _, c := range []struct {
		name    string
		data    map[string]any
		signers []actor
		want    error
	}{
		{"team lead alone", good, []actor{tl}, workflow.ErrWrongKind},
		{"new analyst missing", good, []actor{tl, an}, workflow.ErrWrongKind},
		{"present analyst missing, no reason", good, []actor{tl, an2}, workflow.ErrWrongKind},
		{"one signature too many", good, []actor{tl, an, an2, an3}, workflow.ErrWrongKind},
		{"wrong order", good, []actor{tl, an2, an}, workflow.ErrInvalid},
		{"another analyst for the present one", good, []actor{tl, an3, an2}, workflow.ErrInvalid},
		{"another analyst for the new one", good, []actor{tl, an, an3}, workflow.ErrInvalid},
		{"present analyst signs twice", good, []actor{tl, an, an}, workflow.ErrInvalid},
		{"absence claimed but all three sign", absent, []actor{tl, an, an2}, workflow.ErrWrongKind},
		{"absence claimed, team lead alone", absent, []actor{tl}, workflow.ErrWrongKind},
		{"absence claimed, present analyst signs instead of the new one", absent, []actor{tl, an}, workflow.ErrInvalid},
		{"blank reason", absentData(an2.ID, "  ", "M-1"), []actor{tl, an2}, workflow.ErrInvalid},
		{"reason that is not text", map[string]any{"items": []any{"M-1"}, "analyst": an2.ID, "absent_reason": true}, []actor{tl, an2}, workflow.ErrInvalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			e.t = t
			e.refusedRows(reassign(t, recvA, c.data, c.signers...), c.want)
		})
	}
	e.t = t

	// An analyst alone, as the actor, is refused.
	e.refusedBuilt(reassign(t, recvA, good, an), workflow.ErrRole)
	e.refusedBuilt(reassign(t, recvA, good, an2), workflow.ErrRole)
	e.refusedBuilt(reassign(t, recvA, good, an, an2), workflow.ErrRole)
	e.refusedRows(reassign(t, recvA, good, an, an, an2), workflow.ErrRole)
	e.refusedRows(reassign(t, recvA, good, lm, an, an2), workflow.ErrRole)
	e.refusedRows(sess(t, tl, recvA, "item.reassigned", good), workflow.ErrWrongKind)

	// Each signature is checked: the second and the third by another key.
	for i := 1; i < 3; i++ {
		s := reassign(t, recvA, good, tl, an, an2)
		s.Signatures[i] = sign(t, io.Cert, s.Signatures[i].By, s.Content)
		e.refusedRows(s, cases.ErrRefused)
	}
	// Signed over other bytes than the Team Lead's.
	s := reassign(t, recvA, good, tl, an, an2)
	s.Signatures[2] = reassign(t, recvA, good, tl, an, an2).Signatures[2]
	e.refusedRows(s, cases.ErrRefused)

	// The working row is not trusted: the present analyst is the ledger's.
	if _, err := e.super.Exec(`UPDATE items SET analyst = $1 WHERE case_ref = $2 AND mark = 'M-1'`, an3.ID, recvA); err != nil {
		t.Fatal(err)
	}
	e.refusedRows(reassign(t, recvA, good, tl, an3, an2), workflow.ErrInvalid)
	e.refusedRows(reassign(t, recvA, good, tl, an, an2), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE items SET analyst = $1 WHERE case_ref = $2 AND mark = 'M-1'`, an.ID, recvA); err != nil {
		t.Fatal(err)
	}
	e.mustApply(reassign(t, recvA, good, tl, an, an2))
}

func TestApply_ChangeOfAnalystBeforeReceiptTakesTheTeamLeadOnly_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.refusedRows(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2), workflow.ErrWrongKind)
	e.refusedRows(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an2), workflow.ErrWrongKind)
	e.refusedRows(reassign(t, recvA, absentData(an2.ID, absentWhy, "M-1"), tl), workflow.ErrInvalid) // nothing to excuse
	e.refusedRows(reassign(t, recvA, reassignData(an2.ID, "M-1"), an), workflow.ErrRole)
}

func TestApply_ChangeOfAnalystNeedsAnotherActiveAnalystAndExactData_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.deactivate(an3, "Third Analyst")
	e.ready(recvA, an, an)
	for name, c := range map[string]struct {
		data map[string]any
		want error
	}{
		"the present analyst":     {reassignData(an.ID, "M-1"), workflow.ErrInvalid},
		"a team lead":             {reassignData(tl.ID, "M-1"), workflow.ErrInvalid},
		"an inactive analyst":     {reassignData(an3.ID, "M-1"), workflow.ErrInvalid},
		"an unknown user":         {reassignData("u-none", "M-1"), workflow.ErrInvalid},
		"no analyst":              {itemsData("M-1"), workflow.ErrInvalid},
		"an extra key":            {map[string]any{"items": []any{"M-1"}, "analyst": an2.ID, "note": "x"}, workflow.ErrInvalid},
		"a mark twice":            {reassignData(an2.ID, "M-1", "M-1"), workflow.ErrInvalid},
		"no item":                 {reassignData(an2.ID), workflow.ErrUnknownItem},
		"an item not in the case": {reassignData(an2.ID, "M-9"), workflow.ErrUnknownItem},
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(reassign(t, recvA, c.data, tl), c.want)
		})
	}
}

func TestApply_ChangeOfAnalystIsOutOfOrderOutsideAssignedReceivedAndVerified_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(recvB) // items registered, not assigned
	e.refusedRows(reassign(t, recvB, reassignData(an2.ID, "M-1"), tl), workflow.ErrOutOfOrder)

	e.verified(recvA, an, an)
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	three := reassignData(an2.ID, "M-1")
	e.refusedRows(reassign(t, recvA, three, tl, an, an2), workflow.ErrOutOfOrder) // reported
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-2")))
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))
	e.refusedRows(reassign(t, recvA, three, tl, an, an2), workflow.ErrOutOfOrder) // released
}

func TestApply_ChangeOfAnalystIsRefusedOnAHeldCase_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.place(recvA)
	e.refusedRows(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl), workflow.ErrHeld)
}

func TestApply_TheFormerAnalystWithNoItemLeftMayNoLongerComment_FR_AUTH_03(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1", "M-2"), tl))
	e.refusedRows(sess(t, an, recvA, "comment.added", comment("x")), workflow.ErrNotAssigned)
	e.mustApply(sess(t, an2, recvA, "comment.added", comment("x")))
}

// ---------- rebuild refuses what Apply refuses ----------

func TestRebuild_RefusesAChangeOfAnalystThatApplyWouldRefuse_FR_LED_04(t *testing.T) {
	good := reassignData(an2.ID, "M-1")
	for _, c := range []struct {
		name string
		bad  func(e env) ledger.Signed
		want error
	}{
		{"by the team lead alone after receipt", func(e env) ledger.Signed { return reassign(e.t, recvA, good, tl) }, workflow.ErrWrongKind},
		{"without the new analyst", func(e env) ledger.Signed { return reassign(e.t, recvA, good, tl, an) }, workflow.ErrWrongKind},
		{"signed in the wrong order", func(e env) ledger.Signed { return reassign(e.t, recvA, good, tl, an2, an) }, workflow.ErrInvalid},
		{"to someone who is not an analyst", func(e env) ledger.Signed {
			return reassign(e.t, recvA, reassignData(io.ID, "M-1"), tl, an, io)
		}, workflow.ErrInvalid},
		{"with a wrong third signature", func(e env) ledger.Signed {
			s := reassign(e.t, recvA, good, tl, an, an2)
			s.Signatures[2] = sign(e.t, io.Cert, an2.ID, s.Content)
			return s
		}, cases.ErrRefused},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.ready(recvA, an, an)
			e.mustApply(recvM1(t, an, recvA))
			e.rebuildsAsLive() // the control
			e.seedAssigned(c.bad(e))
			e.refusedRebuildIs(c.want, c.name)
		})
	}
	t.Run("a second change by the team lead alone", func(t *testing.T) {
		e := newEnv(t)
		e.addUser(an3, "Third Analyst")
		e.ready(recvA, an, an)
		e.mustApply(recvM1(t, an, recvA))
		e.mustApply(reassign(t, recvA, good, tl, an, an2))
		e.rebuildsAsLive() // the control
		e.seedAssigned(reassign(t, recvA, reassignData(an3.ID, "M-1"), tl))
		e.refusedRebuildIs(workflow.ErrWrongKind, "a second change by the team lead alone")
	})
}

// changeRole gives a user another role by two signed user blocks.
func (e env) changeRole(u actor, name string, role auth.Role) {
	e.t.Helper()
	u.Role = role
	proposer, confirmer := sa, lm
	switch role {
	case auth.SuperAdmin:
		proposer, confirmer = lm, au
	case auth.LabManager:
		confirmer = au
	}
	p := e.userBlock("user.proposed", proposer, userRec(u, name))
	e.userBlock("user.confirmed", confirmer, map[string]any{"proposal": p})
}

// The present analyst signs as an analyst. Someone who has another role by now does not sign: an administrator
// never signs a case record, and one person never signs twice. The Team Lead gives the reason instead.
func TestApply_APresentAnalystWhoHasAnotherRoleNowDoesNotSignTheChange_FR_WF_04(t *testing.T) {
	for _, role := range []auth.Role{auth.SuperAdmin, auth.Auditor, auth.IO, auth.LabManager, auth.TeamLead} {
		t.Run(string(role), func(t *testing.T) {
			e := newEnv(t)
			e.ready(recvA, an, an)
			e.mustApply(recvM1(t, an, recvA))
			e.changeRole(an, "Analyst One", role)
			bad := reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2)
			e.refusedRows(bad, workflow.ErrInvalid)
			e.mustApply(reassign(t, recvA, absentData(an2.ID, "He is no longer an analyst.", "M-1"), tl, an2))
			e.rebuildsAsLive()
		})
	}
	t.Run("rebuild", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.mustApply(recvM1(t, an, recvA))
		e.changeRole(an, "Analyst One", auth.SuperAdmin)
		e.seedAssigned(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2))
		e.refusedRebuildIs(workflow.ErrInvalid, "a change signed by a former analyst")
	})
	t.Run("the present analyst is the acting team lead", func(t *testing.T) {
		e := newEnv(t)
		e.ready(recvA, an, an)
		e.mustApply(recvM1(t, an, recvA))
		e.changeRole(an, "Analyst One", auth.TeamLead)
		both := an
		both.Role = auth.TeamLead
		e.refusedRows(reassign(t, recvA, reassignData(an2.ID, "M-1"), both, both, an2), workflow.ErrInvalid)
	})
}
