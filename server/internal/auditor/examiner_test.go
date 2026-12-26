package auditor_test

// F4.20 (FR-WF-11, FR-AUD-11, D-77): the Auditor refuses a technical review by whoever was the analyst of an item
// before a change of analyst.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestReceive_RefusesAReviewByAnEarlierAnalystOfAnItem_FR_WF_11_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.Assigned) // M-1 to AN, M-2 to AN2
	seal := map[string]any{"intact": true, "seen": "S-1001", "registered": "S-1001"}
	hash := func(h string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": h} }
	receipt := func(a audittest.Actor, mark string, upload bool) {
		r := map[string]any{"mark": mark, "seal": seal}
		data := map[string]any{"items": []any{mark}, "handed_over_by": map[string]any{"name": "SI Ravi Kumar"}, "receipts": []any{r}}
		if upload {
			data["upload"] = true
			r["fingerprint"] = map[string]any{"computed": hash(audittest.FileSHA), "registered": hash(audittest.FileSHA)}
		}
		c.Push(c.DSC(a, caseA, "items.received", data))
	}
	receipt(audittest.AN, "M-1", false)
	c.Push(c.DSC(audittest.TL, caseA, "item.reassigned", map[string]any{"items": []any{"M-1"}, "analyst": audittest.AN2.ID},
		audittest.AN, audittest.AN2))
	receipt(audittest.AN2, "M-1", false)
	c.Push(c.DSC(audittest.AN2, caseA, "item.imaged", map[string]any{"items": []any{"M-1"},
		"imaged": hash(audittest.PhotoABC), "verified": hash(audittest.PhotoABC)}))
	receipt(audittest.AN2, "M-2", true)
	report := func(mark, rep, log string) map[string]any {
		return map[string]any{"mark": mark, "report": hash(rep), "log": hash(log), "tool": "Autopsy", "tool_version": "4.21.0"}
	}
	c.Push(c.DSC(audittest.AN2, caseA, "report.signed", map[string]any{"items": []any{"M-1", "M-2"}, "reports": []any{
		report("M-1", audittest.RepSHA1, audittest.LogSHA1), report("M-2", audittest.RepSHA2, audittest.LogSHA2)}}))
	anTL := audittest.Actor{ID: audittest.AN.ID, Role: audittest.TL.Role, Cert: audittest.AN.Cert}
	c.Confirm(audittest.LM, c.Propose(audittest.SA, anTL, anTL.ID, true))
	e.load(t, c)

	e.refused(t, c.Make(c.DSC(anTL, caseA, "review.approved", audittest.ReleaseData())).Envelope)
	c.Push(c.DSC(audittest.TL, caseA, "review.approved", audittest.ReleaseData()))
	e.load(t, c)
}

// In a reopened case the new analyst signs no receipt: whoever a change of analyst named reviews nothing, also when
// replaced again.
func TestReceive_RefusesAReviewByAnAnalystOfAReopenedItem_FR_WF_11_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	third := audittest.Actor{ID: "u-an3", Role: audittest.AN.Role, Cert: 36}
	c.AddUser(third)
	c.Case(caseA, audittest.Released)
	c.Push(c.DSC(audittest.LM, caseA, "case.reopened", map[string]any{"items": []any{"M-1"}, "reason": "The court asked for more."}))
	for _, p := range [][2]audittest.Actor{{audittest.AN, third}, {third, audittest.AN2}} {
		c.Push(c.DSC(audittest.TL, caseA, "item.reassigned", map[string]any{"items": []any{"M-1"}, "analyst": p[1].ID},
			p[0], p[1]))
	}
	hash := func(h string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": h} }
	const second = "4300261ea7d3fcd16b37c9d46532e99d5e2b662fd8bcf7d57a53141bd408020d"
	c.Push(c.DSC(audittest.AN2, caseA, "report.signed", map[string]any{"items": []any{"M-1"}, "reports": []any{map[string]any{
		"mark": "M-1", "report": hash(second), "log": hash(audittest.LogSHA1), "tool": "Autopsy", "tool_version": "4.21.0",
		"changes": "Adds the deleted messages."}}}))
	thirdTL := audittest.Actor{ID: third.ID, Role: audittest.TL.Role, Cert: third.Cert}
	c.Confirm(audittest.LM, c.Propose(audittest.SA, thirdTL, thirdTL.ID, true))
	e.load(t, c)

	list := map[string]any{"items": []any{map[string]any{"mark": "M-1", "report": hash(second)},
		map[string]any{"mark": "M-2", "report": hash(audittest.RepSHA2)}}}
	e.refused(t, c.Make(c.DSC(thirdTL, caseA, "review.approved", list)).Envelope)
	c.Push(c.DSC(audittest.TL, caseA, "review.approved", list))
	e.load(t, c)
}
