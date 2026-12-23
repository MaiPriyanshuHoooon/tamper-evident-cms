package courtpkg_test

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// An analyst signed a report, the item went to another analyst, and that one did not examine it. No report of the
// item was released, so the certificate names no expert for it.
func TestCertificate_NamesNoExpertForAnItemThatWasNotExamined_FR_CRT_02(t *testing.T) {
	c, blocks := registered(t, "401/2026", func(_, _, _ map[string]any) {})
	marks := []any{"M-1"}
	for _, b := range []struct {
		by     audittest.Actor
		action string
		data   map[string]any
	}{
		{audittest.AN, "report.signed", map[string]any{"items": marks, "reports": []any{map[string]any{"mark": "M-1",
			"report": map[string]any{"alg": "SHA-256", "sha256": audittest.RepSHA1},
			"log":    map[string]any{"alg": "SHA-256", "sha256": audittest.LogSHA1}, "tool": "Autopsy", "tool_version": "4.21.0"}}}},
		{audittest.TL, "item.reassigned", map[string]any{"items": marks, "analyst": audittest.AN2.ID}},
		{audittest.AN2, "item.not_examined", map[string]any{"items": marks,
			"reasons": []any{map[string]any{"mark": "M-1", "reason": "The item is broken"}}}},
		{audittest.LM, "report.released", map[string]any{"items": []any{map[string]any{"mark": "M-1", "not_examined": true}}}},
	} {
		blocks = append(blocks, c.Push(c.DSC(b.by, "401/2026", b.action, b.data)))
	}
	cert := certificate(t, "401/2026", blocks)
	part := section(t, cert, "Part B, item M-1")
	if got := value(t, part, "To be signed by"); got != "The expert" || strings.Contains(part, audittest.AN.ID) {
		t.Errorf("the expert of an item that was not examined: %q\n%s", got, part)
	}
}
