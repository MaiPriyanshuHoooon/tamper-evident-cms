package auditor_test

// FR-RET-02, FR-WF-10, FR-AUD-07 (M11 audit S3): no file of a held case is erased. One that is read as good after
// the hold began, and is then gone, was not removed by cms-server erase. Files erased before the hold are not
// reported.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestCheckFiles_AnErasedFileRemovedWhileItsCaseIsOnHoldIsReported_FR_RET_02_FR_WF_10(t *testing.T) {
	for name, before := range map[string]bool{"removed during the hold": false, "erased before the hold": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := twoReleased(t)
			s.c.Push(s.c.DSC(audittest.LM, caseB, "item.kept", keptBoth()))
			s.erase(t, caseA)
			s.erase(t, caseB)
			second := t.TempDir()
			putIn(t, second, shaOrder, textOrder)
			for sha, body := range released {
				putIn(t, second, sha, body)
			}
			s.aud.SecondDir = second
			remove := func() {
				s.removeAll(t, s.dir)
				s.removeAll(t, second)
			}
			if before {
				remove()
			}
			s.clk.advance(time.Hour)
			if err := s.aud.Restored(context.Background()); err != nil { // holds the whole ledger
				t.Fatal(err)
			}
			s.clk.advance(day)
			s.run(t)
			if !before {
				s.wantAlerts(t)
				remove()
			}
			for range 2 {
				s.clk.advance(day)
				s.run(t)
			}
			if before {
				s.wantAlerts(t)
				if got := s.secondAlerts(t); len(got) != 0 {
					t.Errorf("second store: %q", got)
				}
				return
			}
			s.wantAlertsOfFirstStore(t, missingIn(caseA, caseB)...)
			if got := s.secondAlerts(t); len(got) != 2*len(released) {
				t.Errorf("second store: %d alerted, want %d: %q", len(got), 2*len(released), slices.Sorted(slices.Values(got)))
			}
		})
	}
}
