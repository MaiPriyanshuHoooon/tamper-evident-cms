package api_test

import (
	"net/http"
	"testing"
)

// FR-AUD-05: a stored file that is not the signed one is refused AND an alert is raised, on each way a report
// or a court package leaves the system.

// alertFor wants one alert of the Auditor for the case, of the kind of a failed check.
func (w auditedWorld) alertFor(ref, what string) {
	w.t.Helper()
	var n int
	for _, a := range w.alerts().Alerts {
		if a.CaseRef == ref && a.Kind == "case_check" {
			n++
		}
	}
	if n != 1 {
		w.t.Errorf("%s: %d alerts of a failed check for case %s, want 1: %+v", what, n, ref, w.alerts().Alerts)
	}
}

const forgedReport = "The quick brown fox jumps over the lazy cog"

func TestReport_AChangedStoredFileRaisesAnAlert_FR_AUD_05(t *testing.T) {
	w := releasedAndReceipted(t)
	w.overwrite(shaReport, forgedReport)
	w.noBytes(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), http.StatusConflict, "check_failed",
		"changed file", forgedReport, textReport)
	w.alertFor(caseA, "report download")
}

func TestReviewFile_AChangedStoredFileRaisesAnAlert_FR_AUD_05(t *testing.T) {
	a := newWorld(t)
	a.toTechReview(caseTR, uIO)
	w := withAuditor(a)
	w.deliver()
	w.overwrite(shaReport, forgedReport)
	w.noBytes(w.call(uTL, "GET", filePath(caseTR, "M-1", "report"), nil), http.StatusConflict, "check_failed",
		"changed file", forgedReport)
	w.alertFor(caseTR, "opening at review")
}

func TestCourtPackage_AChangedStoredFileRaisesAnAlert_FR_AUD_05(t *testing.T) {
	t.Parallel()
	w := releasedCourt(t)
	w.overwrite(shaReport, forgedReport)
	w.refusedExport(uLM, caseD, http.StatusConflict, "check_failed", "did not pass its check")
	w.alertFor(caseD, "court package")
}
