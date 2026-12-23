package api_test

// The bytes of reports and tool logs (F6.15 and F5.3; FR-AUD-12, FR-AUD-06, FR-WF-07, FR-WF-10, FR-LOG-01).
//
// THE INTERFACE UNDER TEST
//
//	GET /api/cases/report?case=&mark=            the IO of the case only: the released report, for the CMS page to
//	    hand to the signing program. All the checks of a download (workflow.Guard.CheckDownload) are made first.
//	    404 not their case or no such report · 409 out_of_order (not released), no_auditor, awaiting_auditor,
//	    held, check_failed
//	GET /api/cases/file?case=&mark=&kind=report|log   the Team Lead while the case is in technical review, the Lab
//	    Manager while it is in final review
//	    404 no such item or file · 409 out_of_order (another step), held, check_failed
//
// Both: the stored file is compared with the signed fingerprint before the first byte; the answer is a download
// that the browser may neither run nor re-type nor keep; no ledger block; one audit entry for each call, whose
// action names the item (and the kind).

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const caseTR, caseFR = "601/2026", "602/2026"

// toTechReview registers, accepts, assigns both items to u-an and has both reports signed.
func (w *world) toTechReview(ref, io string) {
	w.t.Helper()
	w.register(ref, io, caseOpts{})
	w.accept(ref, "urgent")
	w.assign(ref, uAN, uAN)
	w.examine(ref, "M-1", uAN)
	w.examine(ref, "M-2", uAN)
}

func reportPath(ref, mark string) string { return "/api/cases/report" + q(ref) + "&mark=" + mark }

func filePath(ref, mark, kind string) string {
	return "/api/cases/file" + q(ref) + "&mark=" + mark + "&kind=" + kind
}

// storedPath is the place of the stored file with this fingerprint.
func (w *world) storedPath(sha string) string {
	w.t.Helper()
	var p string
	if err := w.super.QueryRow(`SELECT path FROM files WHERE sha256 = decode($1, 'hex')`, sha).Scan(&p); err != nil {
		w.t.Fatal(err)
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(w.dir, p)
	}
	return p
}

// overwrite changes the bytes of a stored file, as somebody with the disk could.
func (w *world) overwrite(sha, text string) {
	w.t.Helper()
	p := w.storedPath(sha)
	if err := os.Chmod(p, 0o600); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// fileAnswer wants exactly these bytes, served so that a browser cannot run or re-type them.
func (w *world) fileAnswer(rec *httptest.ResponseRecorder, want, what string) {
	w.t.Helper()
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		w.t.Fatalf("%s: status %d %q (%s)", what, rec.Code, rec.Body, rec.Header().Get("Cms-Error"))
	}
	h := rec.Header()
	for name, part := range map[string]string{
		"Content-Disposition":     "attachment",
		"X-Content-Type-Options":  "nosniff",
		"Cache-Control":           "no-store",
		"Content-Security-Policy": "sandbox",
	} {
		if !strings.Contains(h.Get(name), part) {
			w.t.Errorf("%s: %s %q, want it to hold %q", what, name, h.Get(name), part)
		}
	}
	if ct := h.Get("Content-Type"); ct != "application/pdf" && ct != "application/octet-stream" {
		w.t.Errorf("%s: Content-Type %q", what, ct)
	}
}

// noBytes wants the refusal and none of the file.
func (w *world) noBytes(rec *httptest.ResponseRecorder, status int, code, what string, secrets ...string) {
	w.t.Helper()
	w.wantError(rec, status, code, what)
	for _, s := range secrets {
		if strings.Contains(rec.Body.String(), s) {
			w.t.Errorf("%s: the answer holds the file", what)
		}
	}
}

// openings lists the audit entries of calls to this route.
func (w *world) openings(route string) (out []map[string]string) {
	w.t.Helper()
	for _, e := range w.audit() {
		if strings.HasPrefix(e["action"], "GET "+route) {
			out = append(out, e)
		}
	}
	return out
}

// releasedAndReceipted is a released case whose every block the Auditor has.
func releasedAndReceipted(t *testing.T) auditedWorld {
	t.Helper()
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	a := withAuditor(w)
	a.deliver()
	return a
}

func TestReport_TheIOGetsTheReleasedBytesAndTheCallIsRecorded_FR_AUD_12_FR_LOG_01(t *testing.T) {
	w := releasedAndReceipted(t)
	n := w.blocks()
	w.fileAnswer(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), textReport, "report")
	w.fileAnswer(w.call(uIO, "GET", reportPath(caseA, "M-2"), nil), textReport, "report")
	got := w.openings("/api/cases/report")
	if len(got) != 2 || got[0]["target"] != caseA || got[0]["result"] != "ok" ||
		!strings.Contains(got[0]["action"], "M-1") || !strings.Contains(got[1]["action"], "M-2") {
		t.Errorf("audit entries %v", got)
	}
	if w.blocks() != n {
		t.Error("handing over the bytes saved a block; report.downloaded is saved after the check")
	}
}

func TestReport_AnotherOfficerOrNoSuchReportGetsNothing_FR_AUD_12_FR_AUTH_04(t *testing.T) {
	w := releasedAndReceipted(t)
	w.noBytes(w.call(uIO2, "GET", reportPath(caseA, "M-1"), nil), 404, "not_found", "another IO", textReport)
	w.noBytes(w.call(uIO, "GET", reportPath(caseA, "M-9"), nil), 404, "not_found", "no such item", textReport)
	for _, who := range []string{uLM, uTL, uAN} {
		if rec := w.call(who, "GET", reportPath(caseA, "M-1"), nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", who, rec.Code)
		}
	}
}

func TestReport_NotBeforeReleaseNorAheadOfTheAuditor_FR_AUD_12_FR_AUD_06(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	a := withAuditor(w)
	a.deliver()
	w.noBytes(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), 409, "out_of_order", "not released", textReport)
	w.release(caseA)
	w.noBytes(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), 409, "awaiting_auditor", "release not receipted", textReport)
}

func TestReport_NotWithoutTheAuditor_FR_AUD_12_FR_AUD_06(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.noBytes(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), 409, "no_auditor", "no Auditor", textReport)
}

func TestReport_NotFromAHeldCase_FR_AUD_12_FR_WF_10(t *testing.T) {
	w := releasedAndReceipted(t)
	w.holdCase(caseA)
	w.noBytes(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), 409, "held", "held", textReport)
}

func TestReport_AChangedStoredFileIsNotSent_FR_AUD_12(t *testing.T) {
	w := releasedAndReceipted(t)
	const forged = "The quick brown fox jumps over the lazy cog"
	w.overwrite(shaReport, forged)
	w.noBytes(w.call(uIO, "GET", reportPath(caseA, "M-1"), nil), 409, "check_failed", "changed file", forged, textReport)
}

func TestReviewFile_TheTeamLeadAndTheLabManagerOpenAtTheirStep_FR_WF_07(t *testing.T) {
	w := newWorld(t)
	w.toTechReview(caseTR, uIO)
	w.toFinalReview(caseFR, uIO)
	n := w.blocks()
	for who, ref := range map[string]string{uTL: caseTR, uLM: caseFR} {
		for _, mark := range []string{"M-1", "M-2"} {
			w.fileAnswer(w.call(who, "GET", filePath(ref, mark, "report"), nil), textReport, who+" report")
			w.fileAnswer(w.call(who, "GET", filePath(ref, mark, "log"), nil), textABCD, who+" log")
		}
	}
	if w.blocks() != n {
		t.Error("an opening saved a block")
	}
	got := w.openings("/api/cases/file")
	if len(got) != 8 {
		t.Fatalf("%d audit entries of 8 openings: %v", len(got), got)
	}
	for _, e := range got {
		if e["result"] != "ok" || e["target"] != caseTR && e["target"] != caseFR || !strings.Contains(e["action"], "M-") ||
			!strings.Contains(e["action"], "report") && !strings.Contains(e["action"], "log") {
			t.Errorf("audit entry %v", e)
		}
	}
}

func TestReviewFile_NotAtAnotherStepNorByAnotherRole_FR_WF_07_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	w.toTechReview(caseTR, uIO)
	w.toFinalReview(caseFR, uIO)
	for what, c := range map[string][2]string{
		"Team Lead in final review":       {uTL, caseFR},
		"Lab Manager in technical review": {uLM, caseTR},
	} {
		w.noBytes(w.call(c[0], "GET", filePath(c[1], "M-1", "report"), nil), 409, "out_of_order", what, textReport)
	}
	w.release(caseFR)
	w.noBytes(w.call(uLM, "GET", filePath(caseFR, "M-1", "report"), nil), 409, "out_of_order", "after release", textReport)
	for _, who := range []string{uIO, uAN, uAU, uSA} {
		if rec := w.call(who, "GET", filePath(caseTR, "M-1", "report"), nil); rec.Code != http.StatusForbidden ||
			strings.Contains(rec.Body.String(), textReport) {
			t.Errorf("%s: %d, want 403", who, rec.Code)
		}
	}
}

func TestReviewFile_OnlyAFileOfAnItemOfTheCase_FR_WF_07(t *testing.T) {
	w := newWorld(t)
	w.toTechReview(caseTR, uIO)
	for what, path := range map[string]string{
		"no such item": filePath(caseTR, "M-9", "report"),
		"no such kind": filePath(caseTR, "M-1", "photo"),
		"no kind":      "/api/cases/file" + q(caseTR) + "&mark=M-1",
		"no such case": filePath("999/2026", "M-1", "report"),
	} {
		w.noBytes(w.call(uTL, "GET", path, nil), 404, "not_found", what, textReport)
	}
}

func TestReviewFile_NotFromAHeldCase_FR_WF_10(t *testing.T) {
	w := newWorld(t)
	w.toTechReview(caseTR, uIO)
	a := withAuditor(w)
	a.deliver()
	w.fileAnswer(w.call(uTL, "GET", filePath(caseTR, "M-1", "report"), nil), textReport, "before the hold")
	a.holdCase(caseTR)
	w.noBytes(w.call(uTL, "GET", filePath(caseTR, "M-1", "report"), nil), 409, "held", "held", textReport)
}

func TestReviewFile_AChangedStoredFileIsNotSent_FR_WF_07_FR_AUD_12(t *testing.T) {
	const forged = "The quick brown fox jumps over the lazy cog"
	for name, c := range map[string]struct{ sha, kind, text string }{
		"report changed": {shaReport, "report", forged},
		"report cut":     {shaReport, "report", textReport[:10]},
		"log changed":    {shaABCD, "log", forged},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.toTechReview(caseTR, uIO)
			w.overwrite(c.sha, c.text)
			rec := w.call(uTL, "GET", filePath(caseTR, "M-1", c.kind), nil)
			w.noBytes(rec, 409, "check_failed", name, c.text)
			if got := w.openings("/api/cases/file"); len(got) != 1 || got[0]["result"] != "refused:check_failed" {
				t.Errorf("audit entries %v", got)
			}
		})
	}
}
