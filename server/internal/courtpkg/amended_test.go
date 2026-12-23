package courtpkg_test

// F10.2 (FR-WF-16, FR-CRT-01, FR-CRT-02): every released version of a report is in the court package, with its
// version; a report that is signed and not released is not.

import (
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestExport_WhileReopenedHoldsOnlyTheReleasedReports_FR_WF_16_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.Reopen(t, caseA)
	f := courttest.Unzip(t, s.Export(t, caseA))
	want := []string{"files/" + audittest.RepSHA1, "files/" + audittest.RepSHA2}
	slices.Sort(want)
	if got := f.Names("files/"); !slices.Equal(got, want) {
		t.Errorf("files/ = %v, want %v: the new report is not released", got, want)
	}
	if strings.Contains(string(f["certificate.txt"]), courttest.AmendedSHA) {
		t.Error("the certificate names a report that is not released")
	}
}

func TestExport_HasEveryReleasedVersionWithItsVersionAndWhatChanged_FR_WF_16_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.Reopen(t, caseA)
	s.ReleaseAmended(t, caseA)
	f := courttest.Unzip(t, s.Export(t, caseA))
	want := []string{"files/" + audittest.RepSHA1, "files/" + audittest.RepSHA2, "files/" + courttest.AmendedSHA}
	slices.Sort(want)
	if got := f.Names("files/"); !slices.Equal(got, want) {
		t.Errorf("files/ = %v, want the three released reports %v", got, want)
	}
	certificate := strings.ToLower(string(f["certificate.txt"]))
	for _, part := range []string{audittest.RepSHA1, courttest.AmendedSHA, "version 1", "version 2"} {
		if !strings.Contains(certificate, part) {
			t.Errorf("certificate.txt lacks %q", part)
		}
	}
	timeline := string(f["timeline.txt"])
	for _, part := range []string{courttest.ReopenReason, courttest.ChangedText} {
		if !strings.Contains(timeline, part) {
			t.Errorf("timeline.txt lacks %q", part)
		}
	}
}
