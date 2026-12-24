package api_test

// M10 review C4 (FR-DASH-02, FR-WF-16): the download stays a step still to do while the latest release was not
// downloaded, also when the case is re-sealed or, after an amended release, closed.

import (
	"slices"
	"testing"
)

func TestTimeline_TheLatestReleaseIsStillToBeDownloaded_FR_DASH_02_FR_WF_16(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.reseal(caseA, "M-1", "R-2001", uAN)
	w.reseal(caseA, "M-2", "R-2002", uAN)
	want := func(what string, steps ...int) {
		t.Helper()
		if got := w.timeline(uIO, caseA).remaining(t); !slices.Equal(got, steps) {
			t.Errorf("%s: steps ahead %v, want %v", what, got, steps)
		}
	}
	want("re-sealed, not downloaded", 10, 12)
	w.sessionBlock(caseA, "report.downloaded", uIO, releaseList())
	want("re-sealed and downloaded", 12)

	w.apply(caseA, "items.returned", map[string]any{"items": []any{"M-1", "M-2"}, "handed_over_by": map[string]any{"name": custodian},
		"returns": []any{map[string]any{"mark": "M-1", "seal_no": "R-2001"}, map[string]any{"mark": "M-2", "seal_no": "R-2002"}}}, uIO)
	want("closed and downloaded")

	w.reopen(caseA)
	w.sessionBlock(caseA, "report.downloaded", uIO, releaseList()) // the earlier release, while the case is reopened
	if got := w.timeline(uIO, caseA).remaining(t); !slices.Contains(got, 10) {
		t.Errorf("while reopened: steps ahead %v lack the download of the report to come", got)
	}
	w.amendReport(caseA)
	w.releaseAmended(caseA)
	want("closed again, the amended release not downloaded", 10)
	w.sessionBlock(caseA, "report.downloaded", uIO, amendedList())
	want("the amended release downloaded")
}
