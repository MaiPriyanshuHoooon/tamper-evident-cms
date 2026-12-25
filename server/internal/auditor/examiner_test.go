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
