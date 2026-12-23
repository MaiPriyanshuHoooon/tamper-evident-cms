package workflow_test

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F11.1; FR-RET-02, FR-WF-09, FR-LED-04).
//
//	case.retention_set   DSC, Lab Manager. Data: exactly {"keep_until": "YYYY-MM-DD", "reason": text}.
//
//   - From acceptance on, also for a closed case. It changes no state.
//   - keep_until is a day in IST, the last day on which the files are kept. It must be after the day of signing.
//   - A later command may only give a later day: a period is never shortened.
//   - There is no default: a case with no period is never "past its period" (erasure_test.go).
//
// The clock of the tests is 2026-12-15 20:00 UTC, which is 16 December 2026 in IST.

const periodWhy = "Retention rule of the laboratory for this class of case."

func keep(until string) map[string]any {
	return map[string]any{"keep_until": until, "reason": periodWhy}
}

func TestRetention_TheLabManagerSetsThePeriodInOneSignedBlock_FR_RET_02(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	before := e.stateOf(recvA)
	data := keep("2036-12-31")
	e.applied(dsc(t, lm, recvA, "case.retention_set", data), data) // one block, holding the data signed
	e.wantCaseState(recvA, before.Case, before.Items["M-1"], before.Items["M-2"])
	e.rebuildsAsLive()
}

func TestRetention_APeriodIsLengthenedAndNeverShortened_FR_RET_02(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	e.mustApply(dsc(t, lm, recvA, "case.retention_set", keep("2030-01-31")))
	for _, until := range []string{"2030-01-30", "2030-01-31", "2027-01-01"} {
		e.refusedRows(dsc(t, lm, recvA, "case.retention_set", keep(until)), workflow.ErrInvalid)
	}
	e.mustApply(dsc(t, lm, recvA, "case.retention_set", keep("2040-01-31")))
	e.refusedRows(dsc(t, lm, recvA, "case.retention_set", keep("2035-01-31")), workflow.ErrInvalid)
	e.rebuildsAsLive()
}

func TestRetention_BadDataWrongRoleAndWrongStateAreRefused_FR_RET_02_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.register(recvB, "M-1") // submitted, not accepted
	good := keep("2036-12-31")

	for _, a := range []actor{io, an, tl, sa, au} {
		e.refusedRows(dsc(t, a, recvA, "case.retention_set", good), workflow.ErrRole)
	}
	e.refusedRows(sess(t, lm, recvA, "case.retention_set", good), workflow.ErrWrongKind)
	e.refusedRows(dsc(t, lm, recvB, "case.retention_set", good), workflow.ErrOutOfOrder)
	for name, data := range map[string]map[string]any{
		"no day":           {"reason": periodWhy},
		"no reason":        {"keep_until": "2036-12-31"},
		"blank reason":     {"keep_until": "2036-12-31", "reason": " "},
		"unknown key":      {"keep_until": "2036-12-31", "reason": periodWhy, "years": "10"},
		"not a date":       keep("31/12/2036"),
		"no such date":     keep("2036-02-30"),
		"the day of today": keep("2026-12-16"), // today in IST, though 15 December in UTC
		"a past day":       keep("2026-12-01"),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, lm, recvA, "case.retention_set", data), workflow.ErrInvalid)
		})
	}
	e.mustApply(dsc(t, lm, recvA, "case.retention_set", keep("2026-12-17")))
}

// A block that shortens a period, put in by one who can write to the database, is not accepted by a rebuild.
func TestRetention_RebuildRefusesAShortenedPeriod_FR_RET_02_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.mustApply(dsc(t, lm, recvA, "case.retention_set", keep("2036-12-31")))
	var forged ledger.Signed = dsc(t, lm, recvA, "case.retention_set", keep("2027-01-31"))
	e.seedAssigned(forged)
	e.refusedRebuild("a shortened retention period")
}
