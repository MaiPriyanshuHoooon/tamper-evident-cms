package courtpkg_test

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// F4.21 (FR-WF-05, D-77): the timeline of the court package and the certificate say that a seal was broken at
// receipt, what the analyst noted, and what the Lab Manager decided.
func TestCertificate_SaysThatASealWasBrokenAndWhatWasDecided_FR_WF_05(t *testing.T) {
	c, blocks := registered(t, "402/2026", func(_, _, _ map[string]any) {})
	marks := []any{"M-1"}
	blocks = append(blocks, c.Push(c.DSC(audittest.AN, "402/2026", "items.received", map[string]any{"items": marks,
		"handed_over_by": map[string]any{"name": "SI Ravi Kumar"}, "receipts": []any{map[string]any{"mark": "M-1",
			"seal": map[string]any{"intact": false, "seen": "S-1001", "registered": "S-1001", "note": "The tape is cut",
				"photographs": []any{map[string]any{"alg": "SHA-256", "sha256": audittest.PhotoABC}}}}}})))
	blocks = append(blocks, c.Push(c.DSC(audittest.LM, "402/2026", "item.seal_accepted", map[string]any{"items": marks,
		"reasons": []any{map[string]any{"mark": "M-1", "reason": "Cut at the police station"}}})))

	part := section(t, certificate(t, "402/2026", blocks), "Part B, item M-1")
	for _, want := range []string{"Seal found broken at receipt", "The tape is cut", "work on the item went on"} {
		if !strings.Contains(part, want) {
			t.Errorf("the certificate does not say %q\n%s", want, part)
		}
	}
	text, err := courtpkg.Timeline("402/2026", blocks, users.History{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Seal of item M-1 found broken", "The tape is cut", audittest.PhotoABC,
		"work on an item with a broken seal", "Cut at the police station"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the timeline does not say %q\n%s", want, text)
		}
	}
}

// A second broken seal of the same item, found by the next analyst, takes nothing from the first finding.
func TestCertificate_KeepsBothBrokenSealsOfOneItemInTheOrderOfTheBlocks_FR_WF_05(t *testing.T) {
	c, blocks := registered(t, "402/2026", func(_, _, _ map[string]any) {})
	marks := []any{"M-1"}
	for _, f := range []struct {
		analyst   audittest.Actor
		note, why string
	}{
		{audittest.AN, "The tape is cut", "Cut at the police station"},
		{audittest.AN2, "The bag is torn", "Torn in the store room"},
	} {
		blocks = append(blocks, c.Push(c.DSC(f.analyst, "402/2026", "items.received", map[string]any{"items": marks,
			"handed_over_by": map[string]any{"name": "SI Ravi Kumar"}, "receipts": []any{map[string]any{"mark": "M-1",
				"seal": map[string]any{"intact": false, "seen": "S-1001", "registered": "S-1001", "note": f.note,
					"photographs": []any{map[string]any{"alg": "SHA-256", "sha256": audittest.PhotoABC}}}}}})))
		blocks = append(blocks, c.Push(c.DSC(audittest.LM, "402/2026", "item.seal_accepted", map[string]any{"items": marks,
			"reasons": []any{map[string]any{"mark": "M-1", "reason": f.why}}})))
	}

	part := section(t, certificate(t, "402/2026", blocks), "Part B, item M-1")
	at := 0
	for _, want := range []string{"The tape is cut", "work on the item went on (block 3", "The bag is torn",
		"work on the item went on (block 5"} {
		i := strings.Index(part[at:], want)
		if i < 0 {
			t.Fatalf("the certificate does not say %q after what came before\n%s", want, part)
		}
		at += i
	}
}
