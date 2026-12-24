package api_test

// F11.2 (FR-RET-02, ADR-037): the retention period is over by the Auditor's clock, not only by the main server's.

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestErasure_AfterThePeriodOnlyWhenTheAuditorReceivedTheOrderAfterTheLastDay_FR_RET_02_FR_AUD_08(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	for name, c := range map[string]struct {
		ahead   bool // only the main server's clock says that the period is over
		removed bool
	}{
		"the main server's clock is ahead":  {ahead: true},
		"both clocks are past the last day": {removed: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.toFinalReview(caseA, uIO)
			w.release(caseA)
			w.apply(caseA, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
				map[string]any{"mark": "M-1", "reason": "Kept by the unit."},
				map[string]any{"mark": "M-2", "reason": "Kept by the unit."}}}, uLM)
			keepUntil := w.now.In(ist).AddDate(0, 0, 1).Format(time.DateOnly)
			w.apply(caseA, "case.retention_set", map[string]any{"keep_until": keepUntil, "reason": "The rules of the laboratory."}, uLM)
			var a auditedWorld
			if c.ahead {
				a = w.oneAuditor() // its clock stays at the present time
			}
			w.now = w.now.AddDate(0, 0, 3)
			if !c.ahead {
				a = w.oneAuditor()
			}
			w.apply(caseA, "erasure.ordered", map[string]any{"ground": "period_over", "reason": "The period is over.",
				"method": "clear", "media_by": "Storage officer R. Singh", "team_lead": uTL}, uLM, uTL)
			a.deliver()
			guard := workflow.Guard{DB: w.app, Auditor: a.sender, Files: w.store, Roots: w.roots, Lists: w.lists,
				Now: func() time.Time { return w.now }}
			_, err := guard.Erase(w.ctx, "")
			_, stat := os.Lstat(filepath.Join(w.dir, shaABC))
			if removed := os.IsNotExist(stat); removed != c.removed || (err == nil) != c.removed {
				t.Errorf("removed %v, err %v; want removed %v", removed, err, c.removed)
			}
		})
	}
}
