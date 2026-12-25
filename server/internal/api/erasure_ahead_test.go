package api_test

// FR-RET-02 (M11 audit S5): with the clock of the main server ahead, an order on the ground of the period could be
// signed and saved although it never counts, and the case would be erased for good. It is refused at prepare and at
// saving unless the day by the Auditor's clock is after the last day kept. Without its answer there is no order.

import (
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestErasure_AnOrderAfterThePeriodNeedsTheAuditorsDayToo_FR_RET_02(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	for name, c := range map[string]struct {
		ahead bool // only the main server's clock says that the period is over
	}{
		"the main server's clock is ahead":  {ahead: true},
		"both clocks are past the last day": {},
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
			a.deliver()
			order := map[string]any{"ground": "period_over", "reason": "The period is over.", "method": "clear",
				"media_by": "Storage officer R. Singh", "team_lead": uTL}
			guard := workflow.Guard{DB: w.app, Auditor: feed.Offline(&w.auditor.PublicKey), Files: w.store, Roots: w.roots,
				Lists: w.lists, Now: func() time.Time { return w.now }}
			save := func() error {
				_, err := guard.Apply(w.ctx, w.signed(caseA, "erasure.ordered", order, uLM, uTL), w.now)
				return err
			}
			before := w.blocks()

			// No answer of the Auditor: no order.
			if err := save(); !errors.Is(err, workflow.ErrNoAuditor) {
				t.Errorf("saved without the Auditor: %v", err)
			}
			audited := w.h
			w.serve(w.config()) // a server that reaches no Auditor
			w.wantError(w.tryPrepare(uLM, "erasure.ordered", caseA, order), 409, "no_auditor", "prepare without the Auditor")
			w.h = audited

			guard.Auditor = a.sender
			rec := w.tryPrepare(uLM, "erasure.ordered", caseA, order)
			err := save()
			if c.ahead {
				w.wantError(rec, 409, "out_of_order", "prepare before the Auditor's day")
				if !errors.Is(err, workflow.ErrOutOfOrder) || w.blocks() != before {
					t.Errorf("saved before the Auditor's day: %v, %d blocks", err, w.blocks()-before)
				}
				return
			}
			if rec.Code != 200 || err != nil || w.blocks() != before+1 {
				t.Errorf("after the last day on both clocks: prepare %d %s; save %v, %d blocks", rec.Code, rec.Body, err,
					w.blocks()-before)
			}
		})
	}
}
