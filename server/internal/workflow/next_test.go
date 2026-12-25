package workflow_test

import (
	"errors"
	"reflect"
	"sort"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.1; FR-WF-01, FR-WF-09; SDS 10.1 item states, 10.2 case states, 10.3 actions).
//
// API assumed by these tests (package workflow, new):
//
//	type CaseState string  // CaseNone "", CaseSubmitted, CaseRejected, CaseAccepted, CaseAssigned,
//	                       // CaseInExamination, CaseTechReview, CaseFinalReview, CaseReleased,
//	                       // CaseResealed, CaseClosed
//	type ItemState string  // ItemRegistered, ItemAssigned, ItemReceived, ItemVerified, ItemMismatch,
//	                       // ItemNotExamined, ItemReported, ItemResealed, ItemReturned, ItemKept
//	type State struct { Case CaseState; Items map[string]ItemState }  // Items is keyed by item mark
//	type Action struct { Name string; Items []string; Upload bool }
//	type Kind int          // DSC, Session
//	var ErrOutOfOrder, ErrUnknownAction, ErrUnknownItem, ErrWrongKind error
//	func Next(s State, a Action) (State, error)   // pure; never changes s
//	func KindOf(name string) (Kind, error)         // ErrUnknownAction for a name that is not in SDS 10.3
//	func StateOf(blocks []ledger.Block) (State, error)
//	func Apply(ctx, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) (ledger.Block, error)
//
// The case state follows from the item states as SDS 10.2 says. Item actions name items in Action.Items
// (Upload is true for items.received of an uploaded file: Assigned goes straight to Verified, SDS 10.1).
// Case-level actions ignore Items. Roles are NOT checked here (F4.2 onward).
//
// Refusal order: an action that the case state does not allow is ErrOutOfOrder. Then an item action with no
// items or an unknown mark is ErrUnknownItem. Then an item in the wrong state is ErrOutOfOrder. One item in the
// wrong state refuses the whole action (one action, one block).

type items = map[string]workflow.ItemState

func st(c workflow.CaseState, m items) workflow.State { return workflow.State{Case: c, Items: m} }

func both(s workflow.ItemState) items { return items{"M-1": s, "M-2": s} }

func two(a, b workflow.ItemState) items { return items{"M-1": a, "M-2": b} }

func act(name string, marks ...string) workflow.Action {
	return workflow.Action{Name: name, Items: marks}
}

var (
	M1   = []string{"M-1"}
	M2   = []string{"M-2"}
	M12  = []string{"M-1", "M-2"}
	none = workflow.CaseNone
)

// allActions is every action name of SDS 10.3 that the rules table covers (hold, user, maintenance and revocation
// actions are not case actions and are refused as unknown, see TestNext_UnknownAction).
var allActions = []string{
	"case.registered", "case.resubmitted", "case.rejected", "case.accepted", "items.assigned", "item.reassigned",
	"items.received", "item.imaged", "item.mismatch", "item.not_examined", "item.seal_accepted", "report.signed", "review.approved",
	"review.returned", "report.released", "final.returned", "report.downloaded", "item.reseal_assigned",
	"items.resealed", "item.kept", "items.returned", "case.io_changed", "secret.revealed", "comment.added",
	"record.corrected", "case.reopened", "case.retention_set", "erasure.ordered",
}

type move struct {
	a    workflow.Action
	next workflow.State
}

type fixture struct {
	name  string
	state workflow.State
	moves []move
}

// same is an action that leaves the state as it is.
func same(s workflow.State, a workflow.Action) move { return move{a, s} }

// generic are the actions allowed in every state from Submitted to Closed, as SDS 10.3 lists them.
func generic(s workflow.State, correct, ioChange bool) []move {
	out := []move{same(s, act("comment.added"))}
	if correct {
		out = append(out, same(s, act("record.corrected")))
	}
	if ioChange {
		out = append(out, same(s, act("case.io_changed")))
	}
	return out
}

func fixtures() []fixture {
	reg := both(workflow.ItemRegistered)
	var fs []fixture
	add := func(name string, s workflow.State, correct, ioChange bool, ms ...move) {
		if s.Case != workflow.CaseSubmitted && s.Case != workflow.CaseRejected {
			ms = append(ms, same(s, act("case.retention_set"))) // from acceptance on (FR-RET-02)
		}
		fs = append(fs, fixture{name, s, append(ms, generic(s, correct, ioChange)...)})
	}

	// none: nothing is registered yet.
	fs = append(fs, fixture{"none", st(none, nil), []move{
		{workflow.Action{Name: "case.registered", Items: M12}, st(workflow.CaseSubmitted, reg)},
	}})

	submitted := st(workflow.CaseSubmitted, reg)
	add("submitted", submitted, false, true, // no correction before acceptance (SDS 3.5, D-41)
		move{act("case.rejected"), st(workflow.CaseRejected, reg)},
		move{act("case.accepted"), st(workflow.CaseAccepted, reg)})

	rejected := st(workflow.CaseRejected, reg)
	add("rejected", rejected, false, true,
		move{act("case.resubmitted"), st(workflow.CaseSubmitted, reg)})

	accepted := st(workflow.CaseAccepted, reg)
	add("accepted", accepted, true, true,
		move{act("items.assigned", "M-1", "M-2"), st(workflow.CaseAssigned, both(workflow.ItemAssigned))},
		move{act("items.assigned", "M-1"), st(workflow.CaseAccepted, two(workflow.ItemAssigned, workflow.ItemRegistered))})

	acceptedPart := st(workflow.CaseAccepted, two(workflow.ItemAssigned, workflow.ItemRegistered))
	add("accepted_part_assigned", acceptedPart, true, true,
		move{act("items.assigned", "M-2"), st(workflow.CaseAssigned, both(workflow.ItemAssigned))},
		same(acceptedPart, act("item.reassigned", "M-1")),
		move{act("items.received", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemRegistered))},
		move{act("item.mismatch", "M-1"), st(workflow.CaseAccepted, two(workflow.ItemMismatch, workflow.ItemRegistered))})

	assigned := st(workflow.CaseAssigned, both(workflow.ItemAssigned))
	add("assigned", assigned, true, true,
		move{act("items.received", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemAssigned))},
		move{act("items.received", "M-1", "M-2"), st(workflow.CaseInExamination, both(workflow.ItemReceived))},
		move{workflow.Action{Name: "items.received", Items: M1, Upload: true}, st(workflow.CaseInExamination, two(workflow.ItemVerified, workflow.ItemAssigned))},
		same(assigned, act("item.reassigned", "M-1")),
		move{act("item.mismatch", "M-1"), st(workflow.CaseAssigned, two(workflow.ItemMismatch, workflow.ItemAssigned))})

	inexam := st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemAssigned))
	add("in_examination_received_assigned", inexam, true, true,
		move{act("items.received", "M-2"), st(workflow.CaseInExamination, both(workflow.ItemReceived))},
		move{workflow.Action{Name: "items.received", Items: M2, Upload: true}, st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemVerified))},
		move{act("item.imaged", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemVerified, workflow.ItemAssigned))},
		move{act("item.reassigned", "M-1"), st(workflow.CaseInExamination, both(workflow.ItemAssigned))},
		same(inexam, act("item.reassigned", "M-2")),
		move{act("item.mismatch", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemMismatch, workflow.ItemAssigned))},
		move{act("item.mismatch", "M-2"), st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemMismatch))},
		same(inexam, act("secret.revealed", "M-1")))

	unassigned := st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemRegistered))
	add("in_examination_one_unassigned", unassigned, true, true,
		// Items may be assigned until release (D-29, B1).
		move{act("items.assigned", "M-2"), st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemAssigned))},
		move{act("item.imaged", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemVerified, workflow.ItemRegistered))},
		move{act("item.reassigned", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemAssigned, workflow.ItemRegistered))},
		move{act("item.mismatch", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemMismatch, workflow.ItemRegistered))},
		same(unassigned, act("secret.revealed", "M-1")))

	verified := st(workflow.CaseInExamination, both(workflow.ItemVerified))
	add("in_examination_verified", verified, true, true,
		move{act("report.signed", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemReported, workflow.ItemVerified))},
		move{act("report.signed", "M-1", "M-2"), st(workflow.CaseTechReview, both(workflow.ItemReported))},
		move{act("item.reassigned", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemAssigned, workflow.ItemVerified))},
		same(verified, act("secret.revealed", "M-1")))

	oneReported := st(workflow.CaseInExamination, two(workflow.ItemReported, workflow.ItemVerified))
	add("in_examination_one_reported", oneReported, true, true,
		move{act("report.signed", "M-2"), st(workflow.CaseTechReview, both(workflow.ItemReported))},
		move{act("item.reassigned", "M-2"), st(workflow.CaseInExamination, two(workflow.ItemReported, workflow.ItemAssigned))},
		same(oneReported, act("secret.revealed", "M-2")))

	mismatch := st(workflow.CaseInExamination, two(workflow.ItemMismatch, workflow.ItemVerified))
	add("in_examination_mismatch_open", mismatch, true, true,
		move{act("item.not_examined", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemNotExamined, workflow.ItemVerified))},
		// A mismatch is not yet "finished": the case does not go to technical review.
		move{act("report.signed", "M-2"), st(workflow.CaseInExamination, two(workflow.ItemMismatch, workflow.ItemReported))},
		same(mismatch, act("secret.revealed", "M-2")),
		move{act("item.reassigned", "M-2"), st(workflow.CaseInExamination, two(workflow.ItemMismatch, workflow.ItemAssigned))})

	notExamined := st(workflow.CaseInExamination, two(workflow.ItemNotExamined, workflow.ItemVerified))
	add("in_examination_not_examined", notExamined, true, true,
		// "Not examined" counts as finished for the technical review (FR-WF-12).
		move{act("report.signed", "M-2"), st(workflow.CaseTechReview, two(workflow.ItemNotExamined, workflow.ItemReported))},
		same(notExamined, act("secret.revealed", "M-2")),
		move{act("item.reassigned", "M-2"), st(workflow.CaseInExamination, two(workflow.ItemNotExamined, workflow.ItemAssigned))})

	reported := st(workflow.CaseTechReview, both(workflow.ItemReported))
	add("tech_review", reported, true, true,
		move{act("review.approved"), st(workflow.CaseFinalReview, both(workflow.ItemReported))},
		move{act("review.returned", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemVerified, workflow.ItemReported))},
		move{act("review.returned", "M-1", "M-2"), st(workflow.CaseInExamination, both(workflow.ItemVerified))})

	final := st(workflow.CaseFinalReview, both(workflow.ItemReported))
	add("final_review", final, true, true,
		move{act("report.released"), st(workflow.CaseReleased, both(workflow.ItemReported))},
		move{act("final.returned", "M-2"), st(workflow.CaseInExamination, two(workflow.ItemReported, workflow.ItemVerified))},
		move{act("final.returned", "M-1", "M-2"), st(workflow.CaseInExamination, both(workflow.ItemVerified))})

	released := st(workflow.CaseReleased, both(workflow.ItemReported))
	add("released", released, false, true,
		same(released, act("report.downloaded")),
		same(released, act("item.reseal_assigned", "M-1")),
		move{act("items.resealed", "M-1"), st(workflow.CaseReleased, two(workflow.ItemResealed, workflow.ItemReported))},
		move{act("items.resealed", "M-1", "M-2"), st(workflow.CaseResealed, both(workflow.ItemResealed))},
		move{act("item.kept", "M-1"), st(workflow.CaseReleased, two(workflow.ItemKept, workflow.ItemReported))},
		// Changed for FR-WF-14 in F4.12: nothing is left to return, so keeping the last item closes the case (was: CaseResealed).
		move{act("item.kept", "M-1", "M-2"), st(workflow.CaseClosed, both(workflow.ItemKept))},
		// FR-WF-16: the named items go back to Verified, the others keep their state (SDS 10.3).
		move{act("case.reopened", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemVerified, workflow.ItemReported))},
		move{act("case.reopened", "M-1", "M-2"), st(workflow.CaseInExamination, both(workflow.ItemVerified))})

	releasedOne := st(workflow.CaseReleased, two(workflow.ItemResealed, workflow.ItemReported))
	add("released_one_resealed", releasedOne, false, true,
		same(releasedOne, act("report.downloaded")),
		same(releasedOne, act("item.reseal_assigned", "M-2")),
		move{act("items.resealed", "M-2"), st(workflow.CaseResealed, both(workflow.ItemResealed))},
		// Every item re-sealed or kept: the case moves to Resealed.
		move{act("item.kept", "M-2"), st(workflow.CaseResealed, two(workflow.ItemResealed, workflow.ItemKept))},
		move{act("case.reopened", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemVerified, workflow.ItemReported))})

	resealed := st(workflow.CaseResealed, both(workflow.ItemResealed))
	add("resealed", resealed, false, true,
		same(resealed, act("report.downloaded")),
		move{act("items.returned", "M-1"), st(workflow.CaseResealed, two(workflow.ItemReturned, workflow.ItemResealed))},
		move{act("items.returned", "M-1", "M-2"), st(workflow.CaseClosed, both(workflow.ItemReturned))},
		move{act("item.kept", "M-1"), st(workflow.CaseResealed, two(workflow.ItemKept, workflow.ItemResealed))})

	partly := st(workflow.CaseResealed, two(workflow.ItemReturned, workflow.ItemResealed))
	add("resealed_one_returned", partly, false, true,
		same(partly, act("report.downloaded")),
		move{act("items.returned", "M-2"), st(workflow.CaseClosed, both(workflow.ItemReturned))},
		move{act("item.kept", "M-2"), st(workflow.CaseClosed, two(workflow.ItemReturned, workflow.ItemKept))})

	closed := st(workflow.CaseClosed, both(workflow.ItemReturned))
	add("closed", closed, false, false,
		same(closed, act("report.downloaded")), // the IO may still fetch the report (D-41)
		move{act("case.reopened", "M-1"), st(workflow.CaseInExamination, two(workflow.ItemVerified, workflow.ItemReturned))},
		// FR-RET-02: only a closed case is erased. The items keep their state.
		move{act("erasure.ordered"), st(workflow.CaseState("erased"), both(workflow.ItemReturned))})

	// After erasure nothing is left to work on; a comment may still be added.
	erased := st(workflow.CaseState("erased"), both(workflow.ItemReturned))
	fs = append(fs, fixture{"erased", erased, []move{same(erased, act("comment.added"))}})

	return fs
}

func marks(s workflow.State) []string {
	var out []string
	for m := range s.Items {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

func copyState(s workflow.State) workflow.State {
	c := workflow.State{Case: s.Case}
	if s.Items != nil {
		c.Items = items{}
		for k, v := range s.Items {
			c.Items[k] = v
		}
	}
	return c
}

func TestNext_EveryAllowedTransition_FR_WF_01(t *testing.T) {
	for _, f := range fixtures() {
		for _, m := range f.moves {
			t.Run(f.name+"/"+m.a.Name+"/"+join(m.a.Items), func(t *testing.T) {
				got, err := workflow.Next(f.state, m.a)
				if err != nil {
					t.Fatalf("Next refused an allowed action: %v", err)
				}
				if m.a.Name == "case.reopened" {
					// A reopened state also has to remember what it was; only the public case and item states are pinned.
					got = workflow.State{Case: got.Case, Items: got.Items, Held: got.Held}
				}
				if !reflect.DeepEqual(got, m.next) {
					t.Fatalf("next state = %+v, want %+v", got, m.next)
				}
			})
		}
	}
}

func join(m []string) string {
	s := ""
	for i, x := range m {
		if i > 0 {
			s += ","
		}
		s += x
	}
	return s
}

// Every state x every action: an action that is not listed for the state is refused with ErrOutOfOrder.
func TestNext_EveryOtherActionRefused_FR_WF_01(t *testing.T) {
	for _, f := range fixtures() {
		allowed := map[string]bool{}
		for _, m := range f.moves {
			allowed[m.a.Name] = true
		}
		for _, name := range allActions {
			if allowed[name] {
				continue
			}
			t.Run(f.name+"/"+name, func(t *testing.T) {
				before := copyState(f.state)
				for _, a := range []workflow.Action{
					{Name: name, Items: marks(f.state)},
					{Name: name, Items: marks(f.state), Upload: true},
					{Name: name},
				} {
					got, err := workflow.Next(f.state, a)
					if err == nil {
						t.Fatalf("Next accepted %+v, got %+v", a, got)
					}
					if a.Items != nil && !errors.Is(err, workflow.ErrOutOfOrder) {
						t.Fatalf("err = %v, want ErrOutOfOrder", err)
					}
					if !reflect.DeepEqual(f.state, before) {
						t.Fatalf("a refusal changed the state: %+v", f.state)
					}
				}
			})
		}
	}
}

func TestNext_IsPureAndNeverChangesItsInput_FR_WF_01(t *testing.T) {
	s := st(workflow.CaseAssigned, both(workflow.ItemAssigned))
	before := copyState(s)
	got, err := workflow.Next(s, act("items.received", "M-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, before) {
		t.Fatalf("Next changed its input: %+v", s)
	}
	got.Items["M-2"] = workflow.ItemKept // the result must not share the input's map
	if !reflect.DeepEqual(s, before) {
		t.Fatalf("the result shares its map with the input: %+v", s)
	}
}

func TestNext_OneItemInTheWrongStateRefusesTheWholeAction_FR_WF_01(t *testing.T) {
	s := st(workflow.CaseInExamination, two(workflow.ItemReceived, workflow.ItemAssigned))
	// M-1 is already received, M-2 is not: the action names both, so it is refused whole.
	if _, err := workflow.Next(s, act("items.received", "M-1", "M-2")); !errors.Is(err, workflow.ErrOutOfOrder) {
		t.Fatalf("err = %v, want ErrOutOfOrder", err)
	}
	// An uploaded file must not skip the receipt of a device item that was already received.
	if _, err := workflow.Next(s, workflow.Action{Name: "items.received", Items: M1, Upload: true}); !errors.Is(err, workflow.ErrOutOfOrder) {
		t.Fatalf("err = %v, want ErrOutOfOrder", err)
	}
}

func TestNext_ItemActionNeedsKnownItems_FR_WF_01(t *testing.T) {
	s := st(workflow.CaseAssigned, both(workflow.ItemAssigned))
	for name, a := range map[string]workflow.Action{
		"no items":     act("items.received"),
		"unknown mark": act("items.received", "M-9"),
		"one unknown":  act("items.received", "M-1", "M-9"),
	} {
		if _, err := workflow.Next(s, a); !errors.Is(err, workflow.ErrUnknownItem) {
			t.Errorf("%s: err = %v, want ErrUnknownItem", name, err)
		}
	}
}

func TestNext_ReturnedItemsGoBackToVerifiedNotBeyond_FR_WF_01(t *testing.T) {
	// The technical review cannot return an item to Registered or Assigned, and a returned case must be
	// able to reach technical review again once the item is reported again.
	s := st(workflow.CaseTechReview, both(workflow.ItemReported))
	back, err := workflow.Next(s, act("review.returned", "M-1"))
	if err != nil {
		t.Fatal(err)
	}
	back, err = workflow.Next(back, act("report.signed", "M-1"))
	if err != nil {
		t.Fatal(err)
	}
	want := st(workflow.CaseTechReview, both(workflow.ItemReported))
	if !reflect.DeepEqual(back, want) {
		t.Fatalf("after return and new report: %+v, want %+v", back, want)
	}
}

func TestNext_FullPathToClosed_FR_WF_01(t *testing.T) {
	// MVP scenario in order (steps 1 to 12), one item as two so that the per-item rules are used.
	steps := []workflow.Action{
		{Name: "case.registered", Items: M12}, act("case.accepted"), act("items.assigned", "M-1", "M-2"),
		act("items.received", "M-1"), act("item.imaged", "M-1"),
		{Name: "items.received", Items: M2, Upload: true},
		act("report.signed", "M-1", "M-2"), act("review.approved"), act("report.released"),
		act("report.downloaded"), act("items.resealed", "M-1", "M-2"), act("items.returned", "M-1", "M-2"),
	}
	s := st(none, nil)
	for _, a := range steps {
		var err error
		if s, err = workflow.Next(s, a); err != nil {
			t.Fatalf("%s: %v", a.Name, err)
		}
	}
	if want := st(workflow.CaseClosed, both(workflow.ItemReturned)); !reflect.DeepEqual(s, want) {
		t.Fatalf("final state %+v, want %+v", s, want)
	}
}

func TestNext_UnknownAction_FR_WF_01(t *testing.T) {
	s := st(workflow.CaseAccepted, both(workflow.ItemRegistered))
	// Hold, user, maintenance and revocation actions are not case actions.
	for _, name := range []string{"", "bogus.action", "hold.placed", "user.proposed"} {
		if _, err := workflow.Next(s, act(name)); !errors.Is(err, workflow.ErrUnknownAction) {
			t.Errorf("%q: err = %v, want ErrUnknownAction", name, err)
		}
	}
}

// SDS 10.3 Kind column: DSC for every action except the report download and comments (FR-WF-09, ADR-014 #5).
func TestKindOf_DSCOrSession_FR_WF_09(t *testing.T) {
	for _, name := range allActions {
		want := workflow.DSC
		if name == "report.downloaded" || name == "comment.added" {
			want = workflow.Session
		}
		got, err := workflow.KindOf(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got != want {
			t.Errorf("%s: kind %v, want %v", name, got, want)
		}
	}
	if _, err := workflow.KindOf("bogus.action"); !errors.Is(err, workflow.ErrUnknownAction) {
		t.Errorf("unknown name: err = %v, want ErrUnknownAction", err)
	}
}
