package auditor_test

// An order "after the period" that the Auditor received too early removes no file (FR-RET-02, ADR-037). Putting
// records back must not take a file that is gone for one that such an order removed.

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestPutBack_AnOrderReceivedBeforeThePeriodEndedExplainsNoLoss_FR_RET_02_NFR_AVL_01(t *testing.T) {
	for name, c := range map[string]struct {
		received time.Time // the Auditor's clock at the order
		erasure  bool      // the files that are gone are those the order removed
	}{
		"received after the last day":  {received: audittest.Time.Add(40 * time.Hour), erasure: true},
		"received before the last day": {received: audittest.Time},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newUnloadedSite(t)
			s.c.Case(caseA, audittest.Released)
			s.c.Push(s.c.DSC(audittest.LM, caseA, "item.kept", keptBoth()))
			s.c.Push(s.c.DSC(audittest.LM, caseA, "case.retention_set",
				map[string]any{"keep_until": "2026-12-16", "reason": "The rules of the laboratory."}))
			before := len(s.c.Blocks)
			s.c.At = audittest.Time.Add(40 * time.Hour) // the day by the main server's clock
			s.c.Push(s.c.DSC(audittest.LM, caseA, "erasure.ordered", map[string]any{"ground": "period_over",
				"reason": "The period is over.", "method": "clear", "media_by": "Storage officer R. Singh",
				"team_lead": audittest.TL.ID}, audittest.TL))
			s.loadMain(t)
			// The blocks before the order are received when they are saved, the order at the time of this case.
			s.deliverFirst(t, before)
			s.clock.T = c.received
			s.receive(t, s.c.Blocks[before])
			s.keepReceipts(t)
			r := s.restoreTo(t, before)
			for sha := range released {
				if err := os.Remove(filepath.Join(r.files, sha)); err != nil {
					t.Fatal(err)
				}
			}
			done := r.mustPutBack(t, s.copyOut(t))
			var erased int
			if err := r.db.QueryRow(`SELECT count(*) FROM erased_files`).Scan(&erased); err != nil {
				t.Fatal(err)
			}
			if c.erasure && (erased != len(released) || len(done.MissingFiles) != 0) {
				t.Errorf("%d files recorded as erased, missing %q; want %d and none", erased, done.MissingFiles, len(released))
			}
			// Not noted as erased, so the nightly copy and the Auditor's check can still report the loss. Put-back names
			// only the files of the blocks that it puts back, and the order names none.
			if !c.erasure && erased != 0 {
				t.Errorf("%d files recorded as erased, want none", erased)
			}
		})
	}
}
