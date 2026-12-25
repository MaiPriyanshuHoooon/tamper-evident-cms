package workflow_test

// F10.6 (FR-WF-16, FR-ITEM-05, D-77): in a reopened case the Team Lead names another analyst when the first has
// left, the new analyst signs the amended report, and the lock secret can be shown again to the present analyst.

import (
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestApply_AnotherAnalystAmendsAReopenedItemWithoutAReceipt_FR_WF_04_FR_WF_16(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.refusedRows(reassign(t, recvA, absentData(an.ID, "On leave", "M-2"), tl, an), workflow.ErrOutOfOrder) // not reopened

	b := e.mustApply(reassign(t, recvA, absentData(an2.ID, "Has left the laboratory", "M-1"), tl, an2))
	e.wantItem(recvA, "M-1", "verified", an2.ID, b.N) // the stored image is used: nothing to receive
	e.storeReport1v2()
	e.refusedRows(dsc(t, an, recvA, "report.signed", amended(changed)), workflow.ErrNotAssigned)
	without := amended(changed)
	delete(without["reports"].([]any)[0].(map[string]any), "changes")
	e.refusedRows(dsc(t, an2, recvA, "report.signed", without), workflow.ErrInvalid)
	e.mustApply(dsc(t, an2, recvA, "report.signed", amended(changed)))
	e.mustApply(dsc(t, tl, recvA, "review.approved", amendedRelease()))
	e.mustApply(dsc(t, lm, recvA, "report.released", amendedRelease()))
	e.wantCaseState(recvA, workflow.CaseClosed, workflow.ItemReturned, workflow.ItemReturned)

	// Only the latest release can be recorded as downloaded.
	e.refusedRows(sess(t, io, recvA, "report.downloaded", goodRelease()), workflow.ErrMismatch)
	e.rebuildsAsLive()
}

func TestRevealSecret_ShownAgainToThePresentAnalystOfAReopenedItem_FR_WF_16_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.storeReportFiles()
	e.registerLocked(k, recvA)
	e.examine(recvA)
	for _, m := range []string{"M-1", "M-2"} {
		e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData(m, photoABC, photoABC)))
		e.mustApply(dsc(t, an, recvA, "report.signed", goodReport(m)))
	}
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))

	for i, who := range []actor{an, an2} {
		if i == 1 {
			e.mustApply(reassign(t, recvA, absentData(an2.ID, "On leave", "M-1"), tl, an2))
			e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrNotAssigned)
		}
		got, b, err := e.reveal(k, revealBlock(t, who, recvA, "M-1"))
		if err != nil || !slices.Equal(got, []byte(lockPIN)) || b.N == 0 {
			t.Fatalf("reveal to %s: block %d, %v", who.ID, b.N, err)
		}
	}
}
