package courtpkg_test

// D-76: the court package shows the old and the new value of a corrected legal detail, in the timeline and in the
// certificate. A package without such a correction reads as it did.

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestCourtPackage_ShowsTheOldAndTheNewValueOfACorrectedLegalDetail_D76(t *testing.T) {
	const ref = "318/2026"
	c := audittest.NewChain(t)
	reg := c.Push(c.DSC(audittest.IO, ref, "case.registered", audittest.RegData()))
	accepted := c.Push(c.DSC(audittest.LM, ref, "case.accepted", audittest.AcceptData()))
	before := []ledger.Block{reg, accepted}
	if strings.Contains(certificate(t, ref, before), "corrected") {
		t.Fatal("a certificate with no correction speaks of one")
	}
	blocks := append(before, c.Push(c.DSC(audittest.IO, ref, "record.corrected", map[string]any{
		"block": reg.N, "reason": "Typing mistake", "lab_manager": audittest.LM.ID, "changes": []any{
			map[string]any{"field": "fir_no", "value": "132/2026"},
			map[string]any{"field": "sections", "value": []any{"BNS 319", "IT Act 66D"}},
		}}, audittest.LM)))

	cert := certificate(t, ref, blocks)
	timeline, err := courtpkg.Timeline(ref, blocks, users.History{})
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"certificate": cert, "timeline": string(timeline)} {
		for _, want := range []string{"FIR number: was 123/2026, now 132/2026",
			"Sections of law: was BNS 318, now BNS 319; IT Act 66D", "Typing mistake"} {
			if !strings.Contains(text, want) {
				t.Errorf("the %s lacks %q:\n%s", name, want, text)
			}
		}
	}
}
