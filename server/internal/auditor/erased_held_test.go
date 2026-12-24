package auditor_test

// F11.2 (FR-RET-02, FR-WF-10): an erasure order that arrives for a case on hold is kept without a receipt, and
// excuses no missing file.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestCheckFiles_AnOrderHeldWithoutAReceiptExcusesNothing_FR_RET_02_FR_WF_10(t *testing.T) {
	t.Parallel()
	s := twoReleased(t)
	s.c.Push(s.c.DSC(audittest.LM, caseB, "item.kept", keptBoth()))
	s.load(t, s.c)
	s.put(t, audittest.PhotoABC, "changed") // holds both cases
	s.clk.advance(31 * day)
	s.run(t)

	s.put(t, shaOrder, textOrder)
	for _, ref := range []string{caseA, caseB} {
		b := s.c.Push(s.c.DSC(audittest.LM, ref, "erasure.ordered", erasureData(), audittest.TL))
		s.a.Receive(context.Background(), b.Envelope, s.clock.T) // held: no receipt, or refused
	}
	var receipted int
	if err := s.admin.QueryRow(`SELECT count(*) FROM receipts WHERE n > $1`, len(s.c.Blocks)-2).Scan(&receipted); err != nil {
		t.Fatal(err)
	}
	if receipted != 0 {
		t.Fatalf("fixture: %d of the orders were receipted during the hold", receipted)
	}
	if err := os.Remove(filepath.Join(s.dir, audittest.FileSHA)); err != nil {
		t.Fatal(err)
	}
	s.clk.advance(31 * day)
	s.run(t)
	for _, ref := range []string{caseA, caseB} {
		if want := audittest.FileSHA + " " + ref + " missing"; !slices.Contains(s.fileAlerts(t), want) {
			t.Errorf("no alert %q among %q", want, s.fileAlerts(t))
		}
	}
}

func TestCheckFiles_ARunOverAStoreEmptiedByRightIsFinished_FR_RET_02_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := twoReleased(t)
	s.c.Push(s.c.DSC(audittest.LM, caseB, "item.kept", keptBoth()))
	s.erase(t, caseA)
	s.erase(t, caseB)
	s.removeAll(t, s.dir)
	s.clk.advance(31 * day)
	s.run(t)
	var state string
	if err := s.admin.QueryRow(`SELECT state FROM file_runs ORDER BY id DESC LIMIT 1`).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "finished" {
		t.Errorf("the run is %q, want finished", state)
	}
	s.wantAlerts(t)
}
