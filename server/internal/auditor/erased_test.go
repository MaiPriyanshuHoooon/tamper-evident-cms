package auditor_test

// F11.2 (FR-RET-02, FR-AUD-07, FR-AUD-11, SDS §5.4): the nightly file check after an erasure order.
//
// RULES UNDER TEST
//   - A file raises no alert for being missing when EVERY case that names it has an erasure order in the Auditor's
//     own blocks. A file that another case still names is looked for as before, and that case is named.
//   - The file of the court order is kept and looked for.
//   - An order with one signature is refused, so it excuses nothing.
//   - The same holds for the second store.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

const (
	textOrder = "Court order: erase the files of the case."
	// printf '%s' 'Court order: erase the files of the case.' | sha256sum
	shaOrder = "3524a60ed168f6e6626c6f2ef5b0a302fe81af0660b9c4056ca444abcb6a62dd"
)

// released are the files of a released case of audittest, with their bytes.
var released = map[string]string{
	audittest.PhotoABC: "abc", audittest.PhotoABCDBC: textABCDBC, audittest.FileSHA: strings.Repeat("a", 1000000),
	audittest.RepSHA1: courttest.ReportM1, audittest.RepSHA2: courttest.ReportM2,
	audittest.LogSHA1: "Tool log for item M-1: acquisition started; acquisition finished; hashes verified.",
	audittest.LogSHA2: "Tool log for item M-2: files enumerated; hashes computed; report generated.",
}

// keptBoth closes a released case: the Lab Manager keeps both items.
func keptBoth() map[string]any {
	return map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
		map[string]any{"mark": "M-1", "reason": "Kept by court order."},
		map[string]any{"mark": "M-2", "reason": "Kept by court order."}}}
}

func erasureData() map[string]any {
	return map[string]any{"ground": "court_order", "reason": "The court ordered it.", "method": "destroy",
		"media_by": "Storage officer R. Singh", "team_lead": audittest.TL.ID, "order_no": "CJM/45/2027",
		"order": map[string]any{"alg": "SHA-256", "sha256": shaOrder}}
}

// twoReleased has the closed case A and the released case 9/2026, which name the same files, and all files stored.
func twoReleased(t *testing.T) *fileSite {
	t.Helper()
	s := newFileSite(t)
	s.c.Case(caseA, audittest.Released)
	s.c.Case(caseB, audittest.Released)
	s.c.Push(s.c.DSC(audittest.LM, caseA, "item.kept", keptBoth()))
	s.load(t, s.c)
	for sha, body := range released {
		s.put(t, sha, body)
	}
	return s
}

func (s *fileSite) erase(t *testing.T, ref string) {
	t.Helper()
	s.put(t, shaOrder, textOrder)
	s.c.Push(s.c.DSC(audittest.LM, ref, "erasure.ordered", erasureData(), audittest.TL))
	s.load(t, s.c)
}

func (s *fileSite) removeAll(t *testing.T, dir string) {
	t.Helper()
	for sha := range released {
		if err := os.Remove(filepath.Join(dir, sha)); err != nil {
			t.Fatal(err)
		}
	}
}

func missingIn(refs ...string) (out []string) {
	for sha := range released {
		for _, ref := range refs {
			out = append(out, sha+" "+ref+" missing")
		}
	}
	return out
}

func TestCheckFiles_AnErasedFileIsNotMissingButOneThatAnotherCaseNamesIs_FR_RET_02_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := twoReleased(t)
	s.erase(t, caseA)
	s.removeAll(t, s.dir)
	s.clk.advance(31 * day)
	s.run(t)
	s.wantAlerts(t, missingIn(caseB)...) // case A is erased; 9/2026 still needs every file
}

func TestCheckFiles_AFileOfOnlyErasedCasesRaisesNothingAndTheOrderFileIsStillLookedFor_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := twoReleased(t)
	s.c.Push(s.c.DSC(audittest.LM, caseB, "item.kept", keptBoth()))
	s.erase(t, caseA)
	s.erase(t, caseB)
	s.removeAll(t, s.dir)
	for range 2 {
		s.clk.advance(31 * day)
		s.run(t)
	}
	s.wantAlerts(t)

	if err := os.Remove(filepath.Join(s.dir, shaOrder)); err != nil {
		t.Fatal(err)
	}
	s.clk.advance(31 * day)
	s.run(t)
	s.wantAlerts(t, shaOrder+" "+caseA+" missing", shaOrder+" "+caseB+" missing")
}

// The main server's account can delete files and write its own database, but it has no officer's DSC: the Auditor
// refuses its order of one signature, and the deleted files are alerted.
func TestCheckFiles_AnOrderWithOneSignatureExcusesNothing_FR_RET_02_FR_AUD_11(t *testing.T) {
	t.Parallel()
	s := twoReleased(t)
	s.c.Push(s.c.DSC(audittest.LM, caseB, "item.kept", keptBoth()))
	s.erase(t, caseB) // an order with both signatures is accepted
	forged := s.c.Make(s.c.DSC(audittest.LM, caseA, "erasure.ordered", erasureData()))
	if _, err := s.a.Receive(context.Background(), forged.Envelope, s.clock.T); err == nil {
		t.Error("the Auditor accepted an erasure order with one signature")
	}
	s.removeAll(t, s.dir)
	s.clk.advance(31 * day)
	s.run(t)
	s.wantAlerts(t, missingIn(caseA)...)
}

func TestSecondStore_AnErasedFileIsNotExpected_FR_RET_02_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s := twoReleased(t)
	s.c.Push(s.c.DSC(audittest.LM, caseB, "item.kept", keptBoth()))
	s.erase(t, caseA)
	s.erase(t, caseB)
	s.removeAll(t, s.dir)
	second := t.TempDir()
	putIn(t, second, shaOrder, textOrder)
	s.aud.SecondDir = second
	s.clk.advance(31 * day)
	s.run(t)
	s.wantAlerts(t)
	if got := s.secondAlerts(t); len(got) != 0 {
		t.Errorf("second store: %q", got)
	}
}
