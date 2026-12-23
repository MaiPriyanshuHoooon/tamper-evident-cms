package auditor_test

// The findings of the code review of M6 (docs/08-reviews/M6-auditor.md). Each test is named after its finding.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// B1: one incident holds two cases. After the first release the page must offer the second case for signature:
// only the signatures of the hold shown count.
func TestM6B1_AnIncidentOfTwoCasesShowsOnlyTheSignaturesOfTheHoldShown_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	s.tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE mark = 'M-1'`)
	s.compare(t)
	s.wantHeld(t, caseA, caseB)
	alert := s.holds(t)[0].Alert
	restore()
	s.clean(t)
	s.check(t)
	s.writeRecord(t, alert)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)

	first := s.release(t, alert)
	released, err := contentOf(first)
	if err != nil {
		t.Fatal(err)
	}
	second := caseB
	if released.Case == caseB {
		second = caseA
	}
	s.wantHeld(t, second)
	got := p.incident(v, alert)
	if got.CaseRef != second || got.Released {
		t.Fatalf("the page shows case %q (released %v), want %q still held", got.CaseRef, got.Released, second)
	}
	if len(got.Signatures) != 0 {
		t.Fatalf("signatures %+v: those of the released case are shown for case %q", got.Signatures, second)
	}
	content := s.prepare(t, alert, "hold.released")
	if code := p.signAs(v, alert, audittest.AU, content); code != 204 {
		t.Fatalf("sign the second case: %d", code)
	}
	if got := p.incident(v, alert); len(got.Signatures) != 1 || got.CaseRef != second {
		t.Fatalf("after the signature: case %q, signatures %+v", got.CaseRef, got.Signatures)
	}
}
