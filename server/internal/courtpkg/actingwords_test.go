package courtpkg_test

// Finding E3 of the security audit of the whole system: the certificate says who accepted and who decided with the
// words of the block, so an acting officer is not passed off as the Lab Manager (FR-AUTH-06, FR-CRT-02).

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestCertificate_SaysWhenAnActingOfficerAcceptedAndDecided_FR_AUTH_06(t *testing.T) {
	const ref = "402/2026"
	c, blocks := registered(t, ref, func(_, _, _ map[string]any) {})
	marks := []any{"M-1"}
	const who = "The Lab Manager, "
	acting := ", acting for " + audittest.LM.ID + ","
	blocks = append(blocks, c.Push(c.Acting(audittest.TL, audittest.LM, ref, "case.accepted", map[string]any{})))
	broken := func() {
		blocks = append(blocks, c.Push(c.DSC(audittest.AN, ref, "items.received", map[string]any{"items": marks,
			"handed_over_by": map[string]any{"name": "SI Ravi Kumar"}, "receipts": []any{map[string]any{"mark": "M-1",
				"seal": map[string]any{"intact": false, "seen": "S-1001", "registered": "S-1001", "note": "The tape is cut",
					"photographs": []any{map[string]any{"alg": "SHA-256", "sha256": audittest.PhotoABC}}}}}})))
	}
	decide := func(action string) {
		blocks = append(blocks, c.Push(c.Acting(audittest.TL, audittest.LM, ref, action, map[string]any{"items": marks,
			"reasons": []any{map[string]any{"mark": "M-1", "reason": "Cut at the police station"}}})))
	}
	broken()
	decide("item.seal_accepted")
	broken()
	decide("item.not_examined")

	cert := certificate(t, ref, blocks)
	if strings.Contains(cert, "The Lab Manager accepted") || strings.Contains(cert, "The Lab Manager decided") {
		t.Errorf("an acting officer is written as the Lab Manager:\n%s", cert)
	}
	for _, sentence := range []struct{ start, end string }{
		{who, " accepted the case on this record."},
		{who, " decided that work on the item went on"},
		{who, " decided to send the item back"},
	} {
		found := false
		for _, line := range strings.Split(cert, "\n") {
			i := strings.Index(line, sentence.end)
			if i < 0 {
				continue
			}
			j := strings.LastIndex(line[:i], sentence.start)
			found = found || j >= 0 && strings.HasSuffix(line[j:i], acting) && strings.Contains(line[j:i], audittest.TL.ID)
		}
		if !found {
			t.Errorf("no sentence %q … %q … %q:\n%s", sentence.start, acting, sentence.end, cert)
		}
	}
}
