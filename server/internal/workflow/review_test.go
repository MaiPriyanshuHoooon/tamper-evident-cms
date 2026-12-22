package workflow_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.8; FR-WF-07, FR-WF-11, FR-WF-12, FR-WF-09, FR-LED-04; SDS 10.1, 10.2 and 10.3 rows 8 and 9; D-16).
//
// SRS FR-WF-07: "Team Lead technical review and Lab Manager final review: approve or return with reason; every reason is
// kept". FR-WF-11: "Refuse a review by the person who wrote the report, and refuse the final review to the person who did
// the technical review". FR-WF-12: "Start the technical review only when every item of the case has a signed report" (an item
// signed "Not examined" counts, FR-WF-17). SDS 10.3 row 8: review.approved and review.returned, DSC, Team Lead, "Not an
// author. Return: items and reason". Row 9: report.released and final.returned, DSC, Lab Manager, "Not an author, and not the
// step 8 reviewer". SDS 10.2: TechReview --> FinalReview (Team Lead approves); TechReview --> InExamination and
// FinalReview --> InExamination (a return); FinalReview --> Released (report.released, whose data is F4.9). SDS 10.1:
// Reported --> Verified (returned by a reviewer). D-16: "returned items go back to verified, not beyond".
// "Done when" (phases/, M4 F4.8): "MVP scenario step 3 passes" (docs/05-delivery/mvp.md section 3).
//
// API (new): one exported name, `var ErrSelfReview = errors.New("workflow: ...")`, in package workflow. No other new
// exported name: the review actions are tested through Apply and Rebuild. The rules table rows already exist (F4.1). What
// F4.8 adds is the data check, the self-review check and the working rows, through the same hooks as F4.5 to F4.7
// (checkContent, hasContentCheck, writeDecision, Rebuild).
//
// DATA SHAPES (strict, as D-14 and D-17 to D-22).
//
//	review.approved  {"items": [...]}            the shape of report.released: every item once, with its latest signed
//	                                             report or the "not_examined" marker (changed by D-29, was {})
//	review.returned  {"items": ["M-1", ...],
//	final.returned    "reasons": [{"mark": "M-1", "reason": "text"}, ...]}
//
// The return shape is the shape of item.not_examined (D-21): "items" is one or more different marks, "reasons" holds one
// entry for each mark and none for another, each entry exactly {"mark", "reason"}, the reason as cases.Text reads it (not
// blank). One block may return several items, with one reason for each; every reason is kept in the signed block. A missing,
// unknown or repeated key, a null, a wrong type, a blank reason, a reason for a mark not in "items", a mark twice and a
// count that differs from "items" are ErrInvalid. A return names only items that are "reported" (ErrOutOfOrder from Next
// otherwise) and only marks of the case (ErrUnknownItem).
//
// STATES (SDS 10.2, already in state.go). review.approved and review.returned only in tech_review; final.returned (and
// report.released) only in final_review; any other case state is ErrOutOfOrder. So the technical review cannot start until
// every item is reported or "Not examined" (FR-WF-12): the case is not yet in tech_review. A return puts each named item back
// to "verified" and the case to in_examination; the analyst of the item then signs a new report (report.signed, F4.7) and
// when every item is finished the case is in tech_review again, so a technical review is done again after any return.
//
// NO SELF-REVIEW (FR-WF-11). New error `workflow.ErrSelfReview`. The check reads who signed from the blocks of the case (the
// ledger), never from a table, with the actor of each block as its content says (users.VerifiedHistory fixes that the actor
// held the role at that block). It is made on:
//   - review.approved and review.returned: refused when the actor signed a report.signed block of the case (any item, in any
//     round: "the person who wrote the report", SDS "Not an author");
//   - final.returned and report.released: refused when the actor signed a report.signed block of the case (author), or signed
//     a review.approved or review.returned block of the case (the person who did the technical review; a person who only
//     returned items did a technical review too).
// The rule is about the person, not the role: the roles of SDS 10.3 do not overlap (analyst writes, Team Lead reviews, Lab
// Manager gives the final review), so a person can be refused only after a role change (a two-person user change, FR-ADM-04)
// that leaves the old signed blocks in the case: a former analyst who is now Team Lead (MVP step 3), a former Team Lead or
// analyst who is now Lab Manager. Hence these tests promote a user between blocks (users.VerifiedHistory then holds both roles).
// The rule is per case: the same person may review another case that he did not write or review.
// Refusal saves no block and changes no row.
//
// CHECK ORDER. State (ErrOutOfOrder / ErrUnknownItem), role (ErrRole), shape (ErrInvalid), self-review (ErrSelfReview), then
// the signature. For report.released the shape is F4.9's; its self-review check is the same one, and the test below sends
// "{}" and must be updated, in its setup only, if F4.9 gives report.released a required shape.
//
// WORKING ROWS. Through writeDecision: review.approved sets cases.status = "final_review" and last_block = the block number,
// items untouched. review.returned and final.returned set each item named to status = "verified" with last_block = the block
// number and leave items.analyst alone, and set the case to "in_examination" with last_block. Nothing else is written.
//
// workflow.Rebuild writes the same rows and repeats every check, self-review included, from the blocks before each block:
// a DSC block signed by an actor active in that role at that block, the role allowed, valid data, no self-review, a valid
// signature. Nothing is written if one check fails.
//
// EXISTING TESTS CHANGED: none.

const (
	recvC   = "52/2026"
	retWhy1 = "Seal photograph missing from the report; add it and sign again."
	retWhy2 = "The hash list does not match the log; check the tool output."
)

// tl2 is a second Team Lead; a test adds the user with addUser.
var tl2 = actor{"u-tl2", auth.TeamLead, 34}

// approveData names the latest report of both items, when each was reported once (D-29: the same shape as report.released).
func approveData() map[string]any { return goodRelease() }

func returnReason(mark, reason string) map[string]any { return neReason(mark, reason) }

func returnData(entries ...map[string]any) map[string]any { return notExaminedData(entries...) }

// reported readies case ref until every item is reported: M-1 by a1 and M-2 by a2 (one block when they are the same person).
// The case is then in technical review.
func (e env) reported(ref string, a1, a2 actor) {
	e.t.Helper()
	e.verified(ref, a1, a2)
	if a1 == a2 {
		e.mustApply(dsc(e.t, a1, ref, "report.signed", goodReport("M-1", "M-2")))
		return
	}
	e.mustApply(dsc(e.t, a1, ref, "report.signed", goodReport("M-1")))
	e.mustApply(dsc(e.t, a2, ref, "report.signed", goodReport("M-2")))
}

// promote changes the role of u by the two-person user change (the super admin proposes; the lab manager confirms, or the
// auditor when the new role is Lab Manager, FR-ADM-04) and returns the same person with the new role and the same certificate.
func (e env) promote(u actor, to auth.Role, name string) actor {
	e.t.Helper()
	n := actor{u.ID, to, u.Cert}
	confirmer := lm
	if to == auth.LabManager {
		confirmer = au
	}
	p := e.userBlock("user.proposed", sa, userRec(n, name))
	e.userBlock("user.confirmed", confirmer, map[string]any{"proposal": p})
	return n
}

// addUser adds a new user by the two-person user change.
func (e env) addUser(u actor, name string) {
	e.t.Helper()
	p := e.userBlock("user.proposed", sa, userRec(u, name))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p})
}

func (e env) wantCase(ref, status string, lastBlock int64) {
	e.t.Helper()
	if r := e.caseRow(ref); r.status != status || r.lastBlock != lastBlock {
		e.t.Errorf("case row %s = %+v, want %s at block %d", ref, r, status, lastBlock)
	}
}

func (e env) wantCaseState(ref string, c workflow.CaseState, m1, m2 workflow.ItemState) {
	e.t.Helper()
	if got := e.stateOf(ref); got.Case != c || got.Items["M-1"] != m1 || got.Items["M-2"] != m2 {
		e.t.Errorf("state of %s = %+v, want %s %s/%s", ref, got, c, m1, m2)
	}
}

// ---------- technical review: approve ----------

func TestApply_TeamLeadApprovesTheTechnicalReviewAndTheCaseGoesToFinalReview_FR_WF_07(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	m1, m2 := e.itemRow(recvA, "M-1"), e.itemRow(recvA, "M-2")
	data := approveData()
	b := e.applied(dsc(t, tl, recvA, "review.approved", data), data)

	if env, _ := ledger.ParseEnvelope(b.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != tl.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the team lead", env)
	}
	e.wantCase(recvA, "final_review", b.N)
	if e.itemRow(recvA, "M-1") != m1 || e.itemRow(recvA, "M-2") != m2 {
		t.Fatal("an approval changed the rows of the items")
	}
	e.wantCaseState(recvA, workflow.CaseFinalReview, workflow.ItemReported, workflow.ItemReported)
}

// ---------- FR-WF-12: only when every item is finished ----------

func TestApply_TechnicalReviewWaitsForEveryItemAndNotExaminedCounts_FR_WF_12(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.m1Reported(recvA) // M-1 reported; M-2 is still only assigned
	for _, s := range []ledger.Signed{
		dsc(t, tl, recvA, "review.approved", approveData()),
		dsc(t, tl, recvA, "review.returned", returnData(returnReason("M-1", retWhy1))),
	} {
		e.refusedRows(s, workflow.ErrOutOfOrder)
	}
	// M-2 fails its fingerprint and the lab manager signs it "Not examined" (FR-WF-17): the case is now in technical review.
	e.mustApply(dsc(t, an, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	e.mustApply(dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-2", neWhy))))
	e.wantCaseState(recvA, workflow.CaseTechReview, workflow.ItemReported, workflow.ItemNotExamined)
	data := releaseData(relEntry("M-1", repSHA1), relNotExamined("M-2"))
	b := e.applied(dsc(t, tl, recvA, "review.approved", data), data)
	e.wantCase(recvA, "final_review", b.N)
	e.wantItem(recvA, "M-2", "not_examined", an.ID, e.itemRow(recvA, "M-2").lastBlock)
}

// ---------- technical review: return, re-report, approve ----------

func TestApply_TechnicalReviewReturnKeepsEveryReasonAndTheAnalystsReportAgain_FR_WF_07(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	data := returnData(returnReason("M-1", retWhy1), returnReason("M-2", retWhy2))
	b := e.applied(dsc(t, tl, recvA, "review.returned", data), data) // the stored block holds both reasons

	rs := signedData(t, b)["reasons"].([]any)
	if len(rs) != 2 || rs[0].(map[string]any)["reason"] != retWhy1 || rs[1].(map[string]any)["reason"] != retWhy2 {
		t.Fatalf("reasons in the block = %v", rs)
	}
	e.wantItem(recvA, "M-1", "verified", an.ID, b.N)
	e.wantItem(recvA, "M-2", "verified", an2.ID, b.N)
	e.wantCase(recvA, "in_examination", b.N)
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemVerified, workflow.ItemVerified)

	// Only the analyst of the item signs the new report; the review stays closed until every item is reported again.
	e.refusedRows(dsc(t, an, recvA, "report.signed", goodReport("M-2")), workflow.ErrNotAssigned)
	r1 := e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	e.wantItem(recvA, "M-1", "reported", an.ID, r1.N)
	e.wantCase(recvA, "in_examination", r1.N)
	e.refusedRows(dsc(t, tl, recvA, "review.approved", approveData()), workflow.ErrOutOfOrder)
	r2 := e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-2")))
	e.wantCase(recvA, "tech_review", r2.N)

	ap := e.applied(dsc(t, tl, recvA, "review.approved", approveData()), approveData())
	e.wantCase(recvA, "final_review", ap.N)
	e.wantCaseState(recvA, workflow.CaseFinalReview, workflow.ItemReported, workflow.ItemReported)
}

func TestApply_TechnicalReviewReturnOfOneItemLeavesTheOtherReported_FR_WF_07(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	m1 := e.itemRow(recvA, "M-1")
	data := returnData(returnReason("M-2", retWhy2))
	b := e.applied(dsc(t, tl, recvA, "review.returned", data), data)
	e.wantItem(recvA, "M-2", "verified", an2.ID, b.N)
	if e.itemRow(recvA, "M-1") != m1 {
		t.Fatal("a return changed an item it does not name")
	}
	e.wantCase(recvA, "in_examination", b.N)
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemReported, workflow.ItemVerified)
}

// ---------- final review: return ----------

func TestApply_LabManagerReturnsItemsFromFinalReviewAndTechnicalReviewIsDoneAgain_FR_WF_07(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	m2 := e.itemRow(recvA, "M-2")
	data := returnData(returnReason("M-1", retWhy1))
	b := e.applied(dsc(t, lm, recvA, "final.returned", data), data)

	if env, _ := ledger.ParseEnvelope(b.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != lm.ID {
		t.Fatalf("signatures = %+v, want one, by the lab manager", env.Signatures)
	}
	if rs := signedData(t, b)["reasons"].([]any); len(rs) != 1 || rs[0].(map[string]any)["reason"] != retWhy1 {
		t.Fatalf("reasons in the block = %v", rs)
	}
	e.wantItem(recvA, "M-1", "verified", an.ID, b.N)
	if e.itemRow(recvA, "M-2") != m2 {
		t.Fatal("a return changed an item it does not name")
	}
	e.wantCase(recvA, "in_examination", b.N)
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemVerified, workflow.ItemReported)

	// The analyst reports again; the case is back in technical review, so it cannot be released until it is approved again.
	r := e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	e.wantCase(recvA, "tech_review", r.N)
	e.refusedRows(dsc(t, lm, recvA, "report.released", approveData()), workflow.ErrOutOfOrder)
	ap := e.applied(dsc(t, tl, recvA, "review.approved", approveData()), approveData())
	e.wantCase(recvA, "final_review", ap.N)
}

// ---------- refusals (one database; a refusal changes nothing, which refusedRows checks) ----------

// Case A is in technical review and case B in final review, both with every item reported.
func TestApply_ReviewActionsAreRefusedForBadDataStateKindAndRole_FR_WF_07(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	e.reported(recvB, an, an2)
	e.mustApply(dsc(t, tl, recvB, "review.approved", approveData()))

	good := returnData(returnReason("M-1", retWhy1))
	with := func(f func(m map[string]any)) map[string]any {
		m := returnData(returnReason("M-1", retWhy1))
		f(m)
		return m
	}
	bad := []struct {
		name string
		data map[string]any
		want error
	}{
		{"no reasons key", map[string]any{"items": []any{"M-1"}}, workflow.ErrInvalid},
		{"no items key", map[string]any{"reasons": []any{returnReason("M-1", retWhy1)}}, workflow.ErrUnknownItem},
		{"reason missing", map[string]any{"items": []any{"M-1"}, "reasons": []any{map[string]any{"mark": "M-1"}}}, workflow.ErrInvalid},
		{"blank reason", returnData(returnReason("M-1", "  ")), workflow.ErrInvalid},
		{"reason is not text", map[string]any{"items": []any{"M-1"}, "reasons": []any{map[string]any{"mark": "M-1", "reason": true}}}, workflow.ErrInvalid},
		{"reason for another mark", map[string]any{"items": []any{"M-1"}, "reasons": []any{returnReason("M-2", retWhy1)}}, workflow.ErrInvalid},
		{"one reason for two items", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{returnReason("M-1", retWhy1)}}, workflow.ErrInvalid},
		{"mark twice", map[string]any{"items": []any{"M-1", "M-1"}, "reasons": []any{returnReason("M-1", retWhy1), returnReason("M-1", retWhy2)}}, workflow.ErrInvalid},
		{"unknown key", with(func(m map[string]any) { m["summary"] = "ok" }), workflow.ErrInvalid},
		{"upload key", with(func(m map[string]any) { m["upload"] = true }), workflow.ErrInvalid},
		{"no item", map[string]any{"items": []any{}, "reasons": []any{}}, workflow.ErrUnknownItem},
		{"item not in the case", returnData(returnReason("M-9", retWhy1)), workflow.ErrUnknownItem},
	}
	for _, c := range []struct {
		action, ref string
		by          actor
	}{{"review.returned", recvA, tl}, {"final.returned", recvB, lm}} {
		for _, b := range bad {
			ok := t.Run(c.action+": "+b.name, func(t *testing.T) {
				e.t = t
				e.refusedRows(dsc(t, c.by, c.ref, c.action, b.data), b.want)
			})
			if !ok {
				// An action that was wrongly accepted has changed the case, so the rest would fail for another reason.
				return
			}
		}
		e.t = t
		e.refusedRows(sess(t, c.by, c.ref, c.action, good), workflow.ErrWrongKind)
	}
	e.t = t
	// An approval carries no data at all.
	for _, d := range []map[string]any{{"reason": retWhy1}, {"items": []any{"M-1"}}} {
		e.refusedRows(dsc(t, tl, recvA, "review.approved", d), workflow.ErrInvalid)
	}
	e.refusedRows(sess(t, tl, recvA, "review.approved", approveData()), workflow.ErrWrongKind)

	// Each action is allowed in one state only.
	e.refusedRows(dsc(t, lm, recvA, "final.returned", good), workflow.ErrOutOfOrder)  // A is in technical review
	e.refusedRows(dsc(t, tl, recvB, "review.returned", good), workflow.ErrOutOfOrder) // B is in final review
	e.refusedRows(dsc(t, tl, recvB, "review.approved", approveData()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, lm, recvA, "report.released", approveData()), workflow.ErrOutOfOrder)
	// Roles (SDS 10.3): the analyst, the other reviewer and the investigating officer may not take a review action.
	e.refusedRows(dsc(t, lm, recvA, "review.returned", good), workflow.ErrRole)
	e.refusedRows(dsc(t, an, recvA, "review.approved", approveData()), workflow.ErrRole)
	e.refusedRows(dsc(t, io, recvA, "review.approved", approveData()), workflow.ErrRole)
	e.refusedRows(dsc(t, tl, recvB, "final.returned", good), workflow.ErrRole)
	e.refusedRows(dsc(t, an, recvB, "final.returned", good), workflow.ErrRole)
}

// ---------- FR-WF-11: no self-review ----------

// The roles do not overlap, so self-review can only follow a role change. A former analyst who is now Team Lead
// may not review a case in which he signed a report, in either review action, but may review one he did not write.
func TestApply_ATeamLeadWhoWroteAReportOfTheCaseMayNotReviewIt_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2) // an wrote M-1, an2 wrote M-2
	e.reported(recvB, an2, an2)
	anTL := e.promote(an, auth.TeamLead, "Analyst")

	e.refusedRows(dsc(t, anTL, recvA, "review.approved", approveData()), workflow.ErrSelfReview)
	e.refusedRows(dsc(t, anTL, recvA, "review.returned", returnData(returnReason("M-1", retWhy1))), workflow.ErrSelfReview)
	// The rule is for the case, not for the item: he wrote M-1 and may not return M-2 either.
	e.refusedRows(dsc(t, anTL, recvA, "review.returned", returnData(returnReason("M-2", retWhy2))), workflow.ErrSelfReview)

	// Another case, where he wrote nothing, he may review.
	ap := e.applied(dsc(t, anTL, recvB, "review.approved", approveData()), approveData())
	e.wantCase(recvB, "final_review", ap.N)
	// A Team Lead who wrote nothing reviews case A.
	ap = e.applied(dsc(t, tl, recvA, "review.approved", approveData()), approveData())
	e.wantCase(recvA, "final_review", ap.N)
}

// The final reviewer may not be an author, nor the person who did the technical review (approved or returned).
func TestApply_TheFinalReviewIsRefusedToAnAuthorAndToTheTechnicalReviewer_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.addUser(tl2, "Team Lead Two")
	e.reported(recvA, an, an2)
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData())) // tl does the technical review of A
	e.reported(recvB, an2, an2)
	e.mustApply(dsc(t, tl, recvB, "review.returned", returnData(returnReason("M-1", retWhy1)))) // tl only returns in B
	e.mustApply(dsc(t, an2, recvB, "report.signed", goodReport("M-1")))
	e.mustApply(dsc(t, tl2, recvB, "review.approved", approveData())) // tl2 approves B
	tlLM := e.promote(tl, auth.LabManager, "Team Lead")
	anLM := e.promote(an, auth.LabManager, "Analyst")

	ret := returnData(returnReason("M-1", retWhy1))
	e.refusedRows(dsc(t, tlLM, recvA, "final.returned", ret), workflow.ErrSelfReview)            // did the technical review
	e.refusedRows(dsc(t, tlLM, recvA, "report.released", goodRelease()), workflow.ErrSelfReview) // the same rule for release
	e.refusedRows(dsc(t, tlLM, recvB, "final.returned", ret), workflow.ErrSelfReview)            // only returned items in B: still a technical reviewer
	e.refusedRows(dsc(t, anLM, recvA, "final.returned", ret), workflow.ErrSelfReview)            // wrote the report of M-1
	e.refusedRows(dsc(t, anLM, recvA, "report.released", goodRelease()), workflow.ErrSelfReview)
	// The Lab Manager who did neither takes the final review.
	b := e.applied(dsc(t, lm, recvA, "final.returned", ret), ret)
	e.wantCase(recvA, "in_examination", b.N)
}

// ---------- MVP scenario step 3 ----------

// docs/05-delivery/mvp.md section 3, step 3: "P. Rao, who wrote item C's report, is made a Team Lead (a two-person change) and
// opens that report's technical review. Expected: refused, and the technical review cannot start until every item has a
// signed report." The fixture case has two items: M-1 is A. Khan's (an) and M-2 is P. Rao's (an2, the story's item C). The case
// is registered, accepted and assigned as in steps 1 and 2 (the intake and the Lab Manager's priority are the earlier features).
func TestMVPStep3_SelfReviewIsRefusedAndTheReviewWaitsForEveryReport_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an2) // steps 1-2: intake, acceptance, assignment; both items received and verified
	e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-2")))
	rao := e.promote(an2, auth.TeamLead, "P. Rao") // a two-person change: proposed by the super admin, confirmed by the lab manager

	// A. Khan's item has no signed report yet: the technical review cannot start.
	e.refusedRows(dsc(t, rao, recvA, "review.approved", approveData()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, tl, recvA, "review.approved", approveData()), workflow.ErrOutOfOrder)
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemVerified, workflow.ItemReported)

	// Every item now has a signed report: the review can start, but not for the person who wrote item C's report.
	r := e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	e.wantCase(recvA, "tech_review", r.N)
	e.refusedRows(dsc(t, rao, recvA, "review.approved", approveData()), workflow.ErrSelfReview)
	e.refusedRows(dsc(t, rao, recvA, "review.returned", returnData(returnReason("M-2", retWhy2))), workflow.ErrSelfReview)
	e.wantCase(recvA, "tech_review", r.N)

	// The Team Lead A. Verma takes the review.
	ap := e.applied(dsc(t, tl, recvA, "review.approved", approveData()), approveData())
	e.wantCase(recvA, "final_review", ap.N)
}

// ---------- Rebuild ----------

func TestRebuild_GivesTheSameRowsAsTheLiveReviewBlocks_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an2, an2)
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData())) // A: final review
	e.reported(recvB, an2, an2)
	anTL := e.promote(an, auth.TeamLead, "Analyst")                                               // never wrote a report: may review B
	e.mustApply(dsc(t, anTL, recvB, "review.returned", returnData(returnReason("M-1", retWhy1)))) // B: in examination
	e.reported(recvC, an2, an2)
	e.mustApply(dsc(t, tl, recvC, "review.approved", approveData()))
	e.mustApply(dsc(t, lm, recvC, "final.returned", returnData(returnReason("M-2", retWhy2))))
	e.mustApply(dsc(t, an2, recvC, "report.signed", goodReport("M-2"))) // C: technical review again

	live := e.dump()
	// Without these the comparison would prove nothing.
	e.wantCaseState(recvA, workflow.CaseFinalReview, workflow.ItemReported, workflow.ItemReported)
	e.wantCaseState(recvB, workflow.CaseInExamination, workflow.ItemVerified, workflow.ItemReported)
	e.wantCaseState(recvC, workflow.CaseTechReview, workflow.ItemReported, workflow.ItemReported)
	if r := e.itemRow(recvB, "M-1"); r.status != "verified" {
		t.Fatalf("live rows do not hold the return: %+v", r)
	}
	if r := e.caseRow(recvA); r.status != "final_review" {
		t.Fatalf("live case row = %+v", r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// refusedRebuildIs is refusedRebuild that also checks the reason of the refusal.
func (e env) refusedRebuildIs(want error, why string) {
	e.t.Helper()
	e.dropRows()
	if err := e.rebuild(); !errors.Is(err, want) {
		e.t.Fatalf("Rebuild of %s: err = %v, want %v", why, err, want)
	}
	e.refusedRebuild(why)
}

func TestRebuild_RefusesATechnicalReviewByAnAuthorOfTheCase_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	anTL := e.promote(an, auth.TeamLead, "Analyst")
	e.seedAssigned(dsc(t, anTL, recvA, "review.approved", approveData())) // as someone with insert rights could
	e.refusedRebuildIs(workflow.ErrSelfReview, "a technical review by the author of a report")
}

func TestRebuild_RefusesAFinalReviewByTheTechnicalReviewer_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	tlLM := e.promote(tl, auth.LabManager, "Team Lead")
	e.seedAssigned(dsc(t, tlLM, recvA, "final.returned", returnData(returnReason("M-1", retWhy1))))
	e.refusedRebuildIs(workflow.ErrSelfReview, "a final review by the technical reviewer")
}

func TestRebuild_RefusesAReturnWithNoReason_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	e.seedAssigned(dsc(t, tl, recvA, "review.returned", map[string]any{"items": []any{"M-1"}, "reasons": []any{map[string]any{"mark": "M-1"}}}))
	e.refusedRebuildIs(workflow.ErrInvalid, "a return with no reason")
}

func TestRebuild_RefusesATechnicalReviewBeforeEveryItemIsReported_FR_WF_12(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.m1Reported(recvA) // M-2 is not reported
	e.seedAssigned(dsc(t, tl, recvA, "review.approved", approveData()))
	e.refusedRebuildIs(workflow.ErrOutOfOrder, "a technical review before every item is reported")
}
