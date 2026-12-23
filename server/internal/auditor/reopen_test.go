package auditor_test

// F10.2 (FR-WF-16, FR-AUD-11, FR-AUD-12): the Auditor judges a reopening by the same rules, and tells the IO the
// last release: the earlier one while the case is reopened, the amended one after it.

import (
	"encoding/json"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestOfficers_AReopenedCaseGivesTheOldReleaseUntilTheAmendedOne_FR_WF_16_FR_AUD_11_FR_AUD_12(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	// printf '%s' 'Amended report of item M-1: adds the deleted messages.' | sha256sum
	const second = "4300261ea7d3fcd16b37c9d46532e99d5e2b662fd8bcf7d57a53141bd408020d"
	release := func() releasedBlock {
		t.Helper()
		status, body := d.releases(t, d.as(t, d.dsc(audittest.IO.Cert)), relCase, "n")
		var got releaseAnswer
		if status != 200 || json.Unmarshal(body, &got) != nil {
			t.Fatalf("status %d %s", status, body)
		}
		if len(got.Reports) != 2 {
			t.Errorf("%d report blocks with the release, want 2", len(got.Reports))
		}
		return got.Release
	}
	first := release()

	d.chain.Push(d.chain.DSC(audittest.LM, relCase, "case.reopened",
		map[string]any{"items": []any{"M-1"}, "reason": "The court asked for more."}))
	d.load(t, d.chain)

	report := map[string]any{"mark": "M-1", "report": map[string]any{"alg": "SHA-256", "sha256": second},
		"log": map[string]any{"alg": "SHA-256", "sha256": audittest.LogSHA1}, "tool": "Autopsy", "tool_version": "4.21.0"}
	data := map[string]any{"items": []any{"M-1"}, "reports": []any{report}}
	// Without a statement of what changed it is not stored.
	d.refused(t, d.chain.Make(d.chain.DSC(audittest.AN, relCase, "report.signed", data)).Envelope)

	report["changes"] = "Adds the deleted messages."
	d.chain.Push(d.chain.DSC(audittest.AN, relCase, "report.signed", data))
	d.load(t, d.chain)
	if got := release(); got.Receipt.N != first.Receipt.N {
		t.Errorf("while reopened the IO is given block %d, want the earlier release %d", got.Receipt.N, first.Receipt.N)
	}

	list := map[string]any{"items": []any{
		map[string]any{"mark": "M-1", "report": map[string]any{"alg": "SHA-256", "sha256": second}},
		map[string]any{"mark": "M-2", "report": map[string]any{"alg": "SHA-256", "sha256": audittest.RepSHA2}},
	}}
	d.chain.Push(d.chain.DSC(audittest.TL, relCase, "review.approved", list))
	d.chain.Push(d.chain.DSC(audittest.LM, relCase, "report.released", list))
	d.load(t, d.chain)
	if got := release(); got.Receipt.N != int64(len(d.chain.Blocks)) {
		t.Errorf("after the new release the IO is given block %d, want %d", got.Receipt.N, len(d.chain.Blocks))
	}
}
