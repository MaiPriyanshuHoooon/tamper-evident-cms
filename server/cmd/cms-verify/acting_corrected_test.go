package main

// Q28 (d) (FR-AUTH-06, FR-LED-05, FR-VER-01): a package of a case whose acting acceptance the Lab Manager corrected.
// Also when the appointment stopped before its last day, because the account of the officer acted for was closed
// and another Lab Manager is in office: the package must show that.

import (
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestVerify_AnActingAcceptanceCorrectedByTheLabManager_FR_AUTH_06_FR_LED_05_FR_VER_01(t *testing.T) {
	second := audittest.Actor{ID: "u-lm2", Role: audittest.LM.Role, Cert: 36}
	for name, closed := range map[string]bool{"after the dates": false, "the officer away left": true} {
		t.Run(name, func(t *testing.T) {
			s := courttest.New(t, func(c *audittest.Chain) {
				const ref = "77/2026"
				c.AddUser(audittest.TL2)
				c.Confirm(audittest.AU, c.Propose(audittest.SA, second, "Second Manager", true))
				until := c.At.Add(48 * time.Hour)
				c.Appoint(audittest.AU, audittest.TL2, audittest.LM, c.At.Add(time.Second), until)
				c.At = c.At.Add(time.Second)
				c.Case(ref, audittest.Registered)
				data := audittest.AcceptData()
				data["checks"].(map[string]any)["notes"] = "Box dented"
				accept := c.Push(c.Acting(audittest.TL2, audittest.LM, ref, "case.accepted", data))
				// The second Lab Manager corrects in both: the fixture lets the certificate of the first run out soon.
				by := second
				if closed {
					c.Confirm(audittest.AU, c.Propose(audittest.SA, audittest.LM, "Lab Manager", false))
				} else {
					c.At = until
				}
				c.Push(c.DSC(by, ref, "record.corrected", map[string]any{"block": accept.N, "reason": "Typing mistake",
					"changes": []any{map[string]any{"field": "notes", "value": "Box torn"}}}))
				releaseCase(c, ref, by)
			})
			x := fixtureOf(t, s)
			x.f = courttest.Unzip(t, s.Export(t, "77/2026"))
			blocks := x.f.Names("blocks/")
			x.codes, x.last = s.Codes(t), strings.TrimPrefix(blocks[len(blocks)-1], "blocks/")
			code, out := x.check(x.f.Folder(t))
			passed(t, code, out, name)
		})
	}
}

// releaseCase takes an accepted case of RegData to its release by by.
func releaseCase(c *audittest.Chain, ref string, by audittest.Actor) {
	hash := func(h string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": h} }
	seal := map[string]any{"intact": true, "seen": "S-1001", "registered": "S-1001"}
	from := map[string]any{"name": "SI Ravi Kumar"}
	both := []any{"M-1", "M-2"}
	c.Push(c.DSC(audittest.TL, ref, "items.assigned", map[string]any{"items": both, "assignments": []any{
		map[string]any{"mark": "M-1", "analyst": audittest.AN.ID}, map[string]any{"mark": "M-2", "analyst": audittest.AN2.ID}}}))
	c.Push(c.DSC(audittest.AN, ref, "items.received", map[string]any{"items": []any{"M-1"}, "handed_over_by": from,
		"receipts": []any{map[string]any{"mark": "M-1", "seal": seal}}}))
	c.Push(c.DSC(audittest.AN, ref, "item.imaged", map[string]any{"items": []any{"M-1"},
		"imaged": hash(audittest.PhotoABC), "verified": hash(audittest.PhotoABC)}))
	c.Push(c.DSC(audittest.AN2, ref, "items.received", map[string]any{"items": []any{"M-2"}, "upload": true, "handed_over_by": from,
		"receipts": []any{map[string]any{"mark": "M-2", "seal": seal,
			"fingerprint": map[string]any{"computed": hash(audittest.FileSHA), "registered": hash(audittest.FileSHA)}}}}))
	for _, r := range []struct {
		a              audittest.Actor
		mark, rep, log string
	}{{audittest.AN, "M-1", audittest.RepSHA1, audittest.LogSHA1}, {audittest.AN2, "M-2", audittest.RepSHA2, audittest.LogSHA2}} {
		c.Push(c.DSC(r.a, ref, "report.signed", map[string]any{"items": []any{r.mark}, "reports": []any{map[string]any{
			"mark": r.mark, "report": hash(r.rep), "log": hash(r.log), "tool": "Autopsy", "tool_version": "4.21.0"}}}))
	}
	c.Push(c.DSC(audittest.TL, ref, "review.approved", audittest.ReleaseData()))
	c.Push(c.DSC(by, ref, "report.released", audittest.ReleaseData()))
}
