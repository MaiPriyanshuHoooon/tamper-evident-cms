package workflow_test

import (
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.2; FR-WF-02, FR-AUTH-03; SDS 10.3 "Who" column; CLAUDE.md 6: admin roles never act on case records).
//
// API assumed (package workflow, new):
//
//	var ErrRole error                                          // the actor's role may not take the action
//	func CheckRole(action string, role auth.Role) error        // nil, or ErrRole; ErrUnknownAction for a name not in the rules table
//
// The allowed roles are one column of the rules table in state.go. Apply calls CheckRole inside the ledger check, after the
// state check (ErrOutOfOrder first) and after the actor is found active with the role the block names, and before the
// signature check. A refused role saves no block.
//
// Actions whose SDS 10.3 "Who" is not one fixed role set are NOT in the table below and are not tested here:
// comment.added ("any officer on the case") and record.corrected ("the officer who signed the earlier block").
// Their per-case rules need the case's officers and belong to a later feature. They are left permissive (D-16 gap, reported).
// Multi-signer rows (item.reassigned, case.io_changed) name only the role of the first signer, the actor.

var roleTable = []struct {
	action  string
	allowed []auth.Role
	refused auth.Role // one role that is neither admin nor auditor and may not take the action
}{
	{"case.registered", []auth.Role{auth.IO}, auth.LabManager},
	{"case.resubmitted", []auth.Role{auth.IO}, auth.LabManager},
	{"case.rejected", []auth.Role{auth.LabManager}, auth.IO},
	{"case.accepted", []auth.Role{auth.LabManager}, auth.IO},
	{"items.assigned", []auth.Role{auth.TeamLead}, auth.LabManager},
	{"item.reassigned", []auth.Role{auth.TeamLead}, auth.Analyst},
	{"items.received", []auth.Role{auth.Analyst}, auth.TeamLead},
	{"item.imaged", []auth.Role{auth.Analyst}, auth.LabManager},
	{"item.mismatch", []auth.Role{auth.Analyst}, auth.LabManager},
	{"item.not_examined", []auth.Role{auth.LabManager}, auth.Analyst},
	{"item.seal_accepted", []auth.Role{auth.LabManager}, auth.Analyst},
	{"report.signed", []auth.Role{auth.Analyst}, auth.TeamLead},
	{"review.approved", []auth.Role{auth.TeamLead}, auth.Analyst},
	{"review.returned", []auth.Role{auth.TeamLead}, auth.Analyst},
	{"report.released", []auth.Role{auth.LabManager}, auth.TeamLead},
	{"case.reopened", []auth.Role{auth.LabManager}, auth.TeamLead},
	{"final.returned", []auth.Role{auth.LabManager}, auth.TeamLead},
	{"report.downloaded", []auth.Role{auth.IO}, auth.Analyst},
	{"item.reseal_assigned", []auth.Role{auth.TeamLead}, auth.LabManager},
	{"items.resealed", []auth.Role{auth.Analyst}, auth.IO},
	{"item.kept", []auth.Role{auth.LabManager}, auth.Analyst},
	{"items.returned", []auth.Role{auth.IO}, auth.Analyst},
	{"case.io_changed", []auth.Role{auth.LabManager}, auth.IO}, // D-29: the Lab Manager signs first
	{"secret.revealed", []auth.Role{auth.Analyst}, auth.LabManager},
	{"case.retention_set", []auth.Role{auth.LabManager}, auth.IO},
	{"erasure.ordered", []auth.Role{auth.LabManager}, auth.TeamLead}, // the Lab Manager signs first
}

func TestCheckRole_EachActionAllowsItsRolesAndRefusesAnother_FR_AUTH_03(t *testing.T) {
	for _, row := range roleTable {
		t.Run(row.action, func(t *testing.T) {
			for _, r := range row.allowed {
				if err := workflow.CheckRole(row.action, r); err != nil {
					t.Errorf("%s refused for %s: %v", row.action, r, err)
				}
			}
			if err := workflow.CheckRole(row.action, row.refused); !errors.Is(err, workflow.ErrRole) {
				t.Errorf("%s for %s: err = %v, want ErrRole", row.action, row.refused, err)
			}
		})
	}
}

// Admin roles never act on case records, and the Auditor only watches (CLAUDE.md 6).
func TestCheckRole_SuperAdminAndAuditorRefusedForEveryCaseAction_FR_AUTH_03(t *testing.T) {
	for _, row := range roleTable {
		for _, r := range []auth.Role{auth.SuperAdmin, auth.Auditor} {
			if err := workflow.CheckRole(row.action, r); !errors.Is(err, workflow.ErrRole) {
				t.Errorf("%s for %s: err = %v, want ErrRole", row.action, r, err)
			}
		}
	}
}

func TestCheckRole_UnknownActionAndUnknownRoleRefused_FR_AUTH_03(t *testing.T) {
	if err := workflow.CheckRole("bogus.action", auth.LabManager); !errors.Is(err, workflow.ErrUnknownAction) {
		t.Errorf("unknown action: err = %v, want ErrUnknownAction", err)
	}
	if err := workflow.CheckRole("case.accepted", auth.Role("lab_manager ")); !errors.Is(err, workflow.ErrRole) {
		t.Errorf("a role that is not exactly lab_manager: err = %v, want ErrRole", err)
	}
	if err := workflow.CheckRole("case.accepted", auth.Role("")); !errors.Is(err, workflow.ErrRole) {
		t.Errorf("empty role: err = %v, want ErrRole", err)
	}
}

// ---------- through Apply: the real database, real signatures ----------

func TestApply_OnlyLabManagerMayAcceptOrReject_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	for _, who := range []actor{io, an, tl, au, sa} {
		for _, action := range []string{"case.accepted", "case.rejected"} {
			data := acceptData()
			if action == "case.rejected" {
				data = rejectData()
			}
			// Valid content and a valid signature by the actor's own certificate: only the role is wrong.
			e.refused(dsc(t, who, caseRef, action, data), workflow.ErrRole)
		}
	}
	if got := e.stateOf(caseRef); got.Case != workflow.CaseSubmitted {
		t.Fatalf("a refused role changed the state: %+v", got)
	}
}

func TestApply_ActionOtherRolesOwnRefusedForLabManager_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData()))
	// items.assigned is the Team Lead's (SDS 10.3): the Lab Manager is refused though the state allows it.
	e.refused(dsc(t, lm, caseRef, "items.assigned", itemsData("M-1")), workflow.ErrRole)
	e.mustApply(dsc(t, tl, caseRef, "items.assigned", assignData("M-1", an.ID)))
}

// An out-of-order action stays ErrOutOfOrder whoever signs it: the state is checked before the role.
func TestApply_StateIsCheckedBeforeRole_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.refused(dsc(t, io, caseRef, "items.assigned", itemsData("M-1")), workflow.ErrOutOfOrder)
}
