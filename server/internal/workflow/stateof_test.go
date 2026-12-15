package workflow_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.1; FR-LED-04: the ledger is the master copy, so the state is a projection of the blocks).
//
// StateOf(blocks) takes the blocks of ONE case in ledger order, replays them through Next and returns the final
// state. It does not check hash links or signatures (like cases.Project); Apply checks signatures, and
// ledger.CheckChain is the caller's job. Data shape used by the actions (F4.2+ add their own fields):
//
//	case.registered: data.items = [{"mark": "M-1", ...}, ...]
//	item actions:    data.items = ["M-1", ...]   (list of marks); data.upload = true for an uploaded file
//	case-level:      data.items absent
//
// Blocks that belong to no case (empty case reference) are ignored. A block of another case is an error.

const caseRef = "311/2026"

type blk struct {
	action string
	data   map[string]any
	// session blocks are made with a session number instead of a signature
	session bool
}

func regData(marks ...string) map[string]any {
	l := []any{}
	for _, m := range marks {
		l = append(l, map[string]any{"mark": m, "type": "mobile"})
	}
	return map[string]any{"items": l}
}

func itemsData(marks ...string) map[string]any {
	l := []any{}
	for _, m := range marks {
		l = append(l, m)
	}
	return map[string]any{"items": l}
}

// chainOf builds in-memory blocks for the case (envelopes are real, signatures are not checked by StateOf).
func chainOf(t *testing.T, ref string, bs ...blk) []ledger.Block {
	t.Helper()
	var out []ledger.Block
	var prev [32]byte
	for i, b := range bs {
		id, err := ledger.NewID()
		if err != nil {
			t.Fatal(err)
		}
		content, err := ledger.Content{Action: b.action, Actor: "u-x", Case: ref, Data: b.data, ID: id, Role: "io", Time: now}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		blk, err := ledger.NewBlock(ledger.Envelope{N: int64(i + 1), CaseSeq: int64(i + 1), Content: content, Prev: prev, SavedAt: now, Session: 1})
		if err != nil {
			t.Fatal(err)
		}
		prev = blk.Code
		out = append(out, blk)
	}
	return out
}

func TestStateOf_NoBlocksIsNoCase_FR_LED_04(t *testing.T) {
	got, err := workflow.StateOf(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Case != workflow.CaseNone || len(got.Items) != 0 {
		t.Fatalf("state of no blocks = %+v", got)
	}
}

func TestStateOf_RegistrationGivesSubmittedWithItsItems_FR_LED_04(t *testing.T) {
	got, err := workflow.StateOf(chainOf(t, caseRef, blk{"case.registered", regData("M-1", "M-2", "M-3"), false}))
	if err != nil {
		t.Fatal(err)
	}
	want := workflow.State{Case: workflow.CaseSubmitted, Items: items{"M-1": workflow.ItemRegistered, "M-2": workflow.ItemRegistered, "M-3": workflow.ItemRegistered}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("state = %+v, want %+v", got, want)
	}
}

func TestStateOf_ReplayEqualsNextStepByStep_FR_LED_04(t *testing.T) {
	blocks := chainOf(t, caseRef,
		blk{"case.registered", regData("M-1", "M-2"), false},
		blk{"case.accepted", map[string]any{}, false},
		blk{"items.assigned", itemsData("M-1", "M-2"), false},
		blk{"items.received", itemsData("M-1"), false},
		blk{"item.imaged", itemsData("M-1"), false},
		blk{"items.received", map[string]any{"items": []any{"M-2"}, "upload": true}, false},
		blk{"comment.added", map[string]any{"text": "seen"}, true},
		blk{"report.signed", itemsData("M-1", "M-2"), false},
	)
	got, err := workflow.StateOf(blocks)
	if err != nil {
		t.Fatal(err)
	}
	want := workflow.State{Case: workflow.CaseTechReview, Items: both(workflow.ItemReported)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("state = %+v, want %+v", got, want)
	}
}

func TestStateOf_SessionActionChangesNoState_FR_WF_09(t *testing.T) {
	a, err := workflow.StateOf(chainOf(t, caseRef, blk{"case.registered", regData("M-1"), false}))
	if err != nil {
		t.Fatal(err)
	}
	b, err := workflow.StateOf(chainOf(t, caseRef,
		blk{"case.registered", regData("M-1"), false}, blk{"comment.added", map[string]any{"text": "x"}, true}))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("a comment changed the state: %+v then %+v", a, b)
	}
}

// A stored block that is out of order (forged or damaged ledger) is found when the state is projected.
func TestStateOf_OutOfOrderStoredBlockRefused_FR_WF_01(t *testing.T) {
	blocks := chainOf(t, caseRef,
		blk{"case.registered", regData("M-1"), false},
		blk{"report.signed", itemsData("M-1"), false}) // no acceptance, assignment or receipt before it
	if _, err := workflow.StateOf(blocks); !errors.Is(err, workflow.ErrOutOfOrder) {
		t.Fatalf("err = %v, want ErrOutOfOrder", err)
	}
}

func TestStateOf_FirstBlockMustBeRegistration_FR_WF_01(t *testing.T) {
	blocks := chainOf(t, caseRef, blk{"case.accepted", map[string]any{}, false})
	if _, err := workflow.StateOf(blocks); !errors.Is(err, workflow.ErrOutOfOrder) {
		t.Fatalf("err = %v, want ErrOutOfOrder", err)
	}
}

func TestStateOf_UnknownActionRefused_FR_WF_01(t *testing.T) {
	blocks := chainOf(t, caseRef, blk{"case.registered", regData("M-1"), false}, blk{"bogus.action", map[string]any{}, false})
	if _, err := workflow.StateOf(blocks); !errors.Is(err, workflow.ErrUnknownAction) {
		t.Fatalf("err = %v, want ErrUnknownAction", err)
	}
}

func TestStateOf_BlockOfAnotherCaseRefused_FR_LED_04(t *testing.T) {
	a := chainOf(t, caseRef, blk{"case.registered", regData("M-1"), false})
	b := chainOf(t, "312/2026", blk{"case.registered", regData("M-1"), false})
	if _, err := workflow.StateOf(append(a, b...)); err == nil {
		t.Fatal("StateOf accepted blocks of two cases")
	}
}

func TestStateOf_RegistrationWithoutItemsRefused_FR_LED_04(t *testing.T) {
	blocks := chainOf(t, caseRef, blk{"case.registered", map[string]any{}, false})
	if _, err := workflow.StateOf(blocks); err == nil {
		t.Fatal("StateOf accepted a registration with no items")
	}
}

func TestStateOf_ChangesNothingInItsInput_FR_LED_04(t *testing.T) {
	blocks := chainOf(t, caseRef, blk{"case.registered", regData("M-1"), false})
	envelope := append([]byte(nil), blocks[0].Envelope...)
	if _, err := workflow.StateOf(blocks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(blocks[0].Envelope, envelope) {
		t.Fatal("StateOf changed a block")
	}
}
