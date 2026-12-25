package auditor_test

// F4.21 (FR-WF-05, FR-AUD-11, D-77): the Auditor refuses an imaging before the Lab Manager has decided on a broken seal.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestReceive_RefusesImagingBeforeTheDecisionOnABrokenSeal_FR_WF_05_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Case(caseA, audittest.Assigned) // M-1 to AN
	hash := map[string]any{"alg": "SHA-256", "sha256": audittest.PhotoABC}
	c.Push(c.DSC(audittest.AN, caseA, "items.received", map[string]any{"items": []any{"M-1"},
		"handed_over_by": map[string]any{"name": "SI Ravi Kumar"}, "receipts": []any{map[string]any{"mark": "M-1",
			"seal": map[string]any{"intact": false, "seen": "S-1001", "registered": "S-1001", "note": "Cut",
				"photographs": []any{hash}}}}}))
	e.load(t, c)
	image := map[string]any{"items": []any{"M-1"}, "imaged": hash, "verified": hash}
	e.refused(t, c.Make(c.DSC(audittest.AN, caseA, "item.imaged", image)).Envelope)
	c.Push(c.DSC(audittest.LM, caseA, "item.seal_accepted", map[string]any{"items": []any{"M-1"},
		"reasons": []any{map[string]any{"mark": "M-1", "reason": "Confirmed by the IO"}}}))
	c.Push(c.DSC(audittest.AN, caseA, "item.imaged", image))
	e.load(t, c)
}
