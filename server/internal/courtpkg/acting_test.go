package courtpkg_test

// F10.1 (FR-AUTH-06, FR-CRT-01, FR-CRT-02): the timeline and the certificate of a court package show who acted
// for whom, and the package holds what shows the appointment.

import (
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestCertificateAndTimeline_SayWhoActedForWhom_FR_AUTH_06(t *testing.T) {
	t.Parallel()
	c := audittest.NewChain(t)
	c.Case(caseA, audittest.FinalReview)
	c.AddUser(audittest.TL2)
	c.Appoint(audittest.AU, audittest.TL2, audittest.LM, c.At.Add(time.Hour), c.At.Add(48*time.Hour))
	c.At = c.At.Add(2 * time.Hour)
	c.Push(c.Acting(audittest.TL2, audittest.LM, caseA, "report.released", audittest.ReleaseData()))

	var of, noCase []ledger.Block
	for _, b := range c.Blocks {
		if b.CaseRef == caseA {
			of = append(of, b)
		} else if b.CaseRef == "" {
			noCase = append(noCase, b)
		}
	}
	h, err := users.HistoryOf(noCase)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := courtpkg.Certificate(caseA, of, h)
	if err != nil {
		t.Fatal(err)
	}
	by := value(t, section(t, string(cert), "Part A, this system's own records"), "To be signed by")
	if !strings.Contains(by, "u-tl2") || !strings.Contains(by, "acting for "+audittest.LM.ID) {
		t.Errorf("To be signed by: %q, want u-tl2 acting for u-lm", by)
	}
	timeline, err := courtpkg.Timeline(caseA, of, h)
	if err != nil {
		t.Fatal(err)
	}
	entries := strings.Split(strings.TrimSpace(string(timeline)), "\n\n")
	last := entries[len(entries)-1]
	if !strings.Contains(last, "u-tl2") || !strings.Contains(last, "acting for u-lm") {
		t.Errorf("the entry of the release:\n%s", last)
	}
	if n := strings.Count(string(timeline), "acting for"); n != 1 {
		t.Errorf("%d entries say acting for, want 1", n)
	}
}
