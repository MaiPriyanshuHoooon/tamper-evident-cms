package workflow_test

// Second code review of M4, R4: an earlier block that cannot be read is a damaged record, not wrong data typed by
// the officer who acts now. It has its own error:
//
//	ledger.ErrDamagedBlock: in the error (errors.Is) of an action that is refused because an earlier block of the
//	case cannot be read. The error names that block ("block <n>"). It does not carry workflow.ErrInvalid,
//	cases.ErrInvalid or another refusal of the officer's own data.
//
// A damaged block is put into the ledger here with a check that lets everything pass, as a changed database would
// hold it.

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// seedDamaged puts s into the ledger unchecked and returns its number.
func (e env) seedDamaged(s ledger.Signed) int64 {
	e.t.Helper()
	e.seedAt(s, now)
	return int64(e.countBlocks())
}

// damaged applies s and expects it refused for the damaged block n.
func (e env) damaged(s ledger.Signed, n int64) {
	e.t.Helper()
	blocks, rows := e.countBlocks(), e.dump()
	_, err := e.apply(s)
	if !errors.Is(err, ledger.ErrDamagedBlock) {
		e.t.Fatalf("err = %v, want ledger.ErrDamagedBlock", err)
	}
	for _, not := range []error{workflow.ErrInvalid, cases.ErrInvalid, workflow.ErrNotAssigned, workflow.ErrNotIO,
		workflow.ErrMismatch, workflow.ErrOutOfOrder} {
		if errors.Is(err, not) {
			e.t.Fatalf("a damaged record is reported as the officer's own fault (%v): %v", not, err)
		}
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("block %d", n)) {
		e.t.Fatalf("err %q does not name the damaged block %d", err, n)
	}
	if e.countBlocks() != blocks || !reflect.DeepEqual(e.dump(), rows) {
		e.t.Fatal("a refused action saved a block or changed rows")
	}
}

func junkData(key string) map[string]any {
	return map[string]any{"items": []any{"M-1", "M-2"}, key: "junk"}
}

func TestApply_ADamagedReportBlockIsNotTheReviewersFault_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	n := e.seedDamaged(dsc(t, an, recvA, "report.signed", junkData("reports")))
	e.damaged(dsc(t, tl, recvA, "review.approved", approveData()), n)
}

func TestApply_ADamagedReleaseBlockIsNotTheIOsFault_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.finalReview(recvA)
	n := e.seedDamaged(dsc(t, lm, recvA, "report.released", map[string]any{"items": []any{map[string]any{"mark": "M-1"}}}))
	e.damaged(sess(t, io, recvA, "report.downloaded", goodRelease()), n)
}

func TestApply_ADamagedChangeOfIOIsNotTheCommentersFault_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	n := e.seedDamaged(dsc(t, lm, recvA, "case.io_changed", map[string]any{"new_io": int64(1)}))
	e.damaged(sess(t, io, recvA, "comment.added", comment("note")), n)
}

func TestApply_ADamagedAssignmentIsNotTheAnalystsFault_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeEvidenceFile()
	e.registerRecv(recvA)
	e.accept(recvA, "urgent")
	n := e.seedDamaged(dsc(t, tl, recvA, "items.assigned", junkData("assignments")))
	e.damaged(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))), n)
}

func TestApply_ADamagedReSealIsNotTheIOsFault_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	n := e.seedDamaged(dsc(t, an, recvA, "items.resealed", junkData("reseals")))
	e.damaged(dsc(t, io, recvA, "items.returned", goodReturn1()), n)
}

// A block whose list of items cannot be read at all: the state of the case cannot be worked out.
func TestApply_ABlockThatCannotBeReplayedIsDamaged_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	e.accept(recvA, "urgent")
	n := e.seedDamaged(dsc(t, tl, recvA, "items.assigned", map[string]any{"items": "junk"}))
	e.damaged(sess(t, io, recvA, "comment.added", comment("note")), n)
}

func TestApply_ADamagedRegistrationIsNotTheAnalystsFault_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	d := regReal("urgent")
	caseOf(d)["unknown_key"] = "x"
	n := e.seedDamaged(dsc(t, io, recvA, "case.registered", d))
	e.seedDamaged(dsc(t, lm, recvA, "case.accepted", acceptData("M-1", "M-2")))
	e.seedDamaged(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.damaged(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))), n)
}

// ---------- corrections ----------

func TestApply_ADamagedEarlierCorrectionIsNotTheOfficersFault_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	n := e.seedDamaged(dsc(t, io, corrA, "record.corrected", map[string]any{"block": reg, "reason": why, "changes": "junk"}))
	e.damaged(fix(t, io, corrA, corr(reg, chg("offence", "Forgery"))), n)
}

func TestApply_CorrectingADamagedRegistrationIsNotTheOfficersFault_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	d := corrReg()
	caseOf(d)["unknown_key"] = "x"
	reg := e.seedDamaged(dsc(t, io, corrA, "case.registered", d))
	e.seedDamaged(dsc(t, lm, corrA, "case.accepted", corrAccept()))
	e.damaged(fix(t, io, corrA, corr(reg, chg("offence", "Forgery"))), reg)
}

func TestApply_CorrectingADamagedAcceptanceIsNotTheOfficersFault_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	e.registerReal(corrA, "urgent")
	d := corrAccept()
	d["priority"] = "soon"
	acc := e.seedDamaged(dsc(t, lm, corrA, "case.accepted", d))
	e.damaged(fix(t, lm, corrA, corr(acc, chg("notes", "Seals intact"))), acc)
}
