package workflow_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.2; FR-WF-02, FR-WF-03; SDS 10.3 rows case.accepted and case.rejected; D-14 optional fields left out).
//
// API assumed (package workflow, new):
//
//	var ErrInvalid error   // a block's data is malformed or incomplete; parse errors wrap it
//	type Person struct{ Name, Rank, ID string }
//	type Checks struct{ SealsIntact, DocumentsPresent, ConditionAsDescribed bool; Notes string }
//	type ItemArrival struct{ Mark string; Condition cases.Condition }
//	type Acceptance struct{ Checks Checks; HandedOverBy, ReceivedBy Person; Priority string; Items []ItemArrival }
//	type Rejection struct{ Reason string }
//	func ParseAcceptance(data json.RawMessage) (Acceptance, error)
//	func ParseRejection(data json.RawMessage) (Rejection, error)
//
// Block data (strict, as in package cases: exact keys, a missing required key or an unknown key is refused, a repeated key is
// refused, null is refused and an optional field with no value is left out, D-14):
//
//	case.accepted data = {
//	  "checks": {"seals_intact": bool, "documents_present": bool, "condition_as_described": bool, "notes"?: text},
//	  "handed_over_by": person, "received_by": person,
//	  "priority": "critical" | "urgent" | "routine",
//	  "items": [{"mark": text, "condition_arrived": condition}, ...]
//	}
//	condition = the form cases.ParseCondition reads (power, isolation, photographs as {"alg":"SHA-256","sha256":hex}, ...);
//	it is parsed with cases.ParseCondition, not a second format. ParseAcceptance is pure: it reads the list in order, refuses
//	a bad entry, an empty list, a repeated mark and an unknown key, but does not check the marks against the case or the
//	photographs against the store. Apply does, inside its check: the marks must be exactly the case's items (a missing, an
//	extra or an unknown mark is ErrInvalid) and every photograph must be a stored file (ErrInvalid, via cases.CheckStored).
//	person = {"name": non-blank text, "rank"?: non-blank text, "id"?: non-blank text}
//	case.rejected data = {"reason": non-blank text}
//
// Decisions the docs leave open, fixed here (reported to the orchestrator):
//   - The checks are case-level, not per item: FR-WF-02 and SDS 10.3 say "seals, documents, condition", and the UI spec has no
//     acceptance screen text. A false check does not by itself refuse an accept (the Lab Manager decides).
//   - The IO's requested priority is NOT repeated in the accept block: it is already signed in case.registered
//     (priority_requested, F3.2) and F4.3's projection shows both side by side (FR-WF-03). The accept block holds the approved
//     priority only, and a "priority_requested" key is refused as unknown.
//   - Reject carries a reason only (SDS 10.3), no checks and no handover record.
//   - No Part A acknowledgement: FR-CRT-03 says the missing Part A is "shown at acceptance", nothing says it is recorded.
//     An unknown key such as "part_a_acknowledged" is therefore refused like any other.
//   - Condition on arrival (SDS 10.3, FR-ITEM-06): decided by the orchestrator, see "items" above. Projecting it into
//     items.condition_arrived is out of scope for F4.2.
// Apply runs both parsers inside the ledger check, after the state check and the role check; a bad block saves nothing.

func person(name string) map[string]any { return map[string]any{"name": name} }

// Photograph fingerprints: SHA-256 of "abc" and of the 56-byte FIPS 180-2 B.2 text (as in cases/documents_test.go).
// photoABC and photoABCDBC are stored by newEnv; photoAbsent is not stored.
const (
	photoABC    = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	photoABCDBC = "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1"
	photoAbsent = "1111111111111111111111111111111111111111111111111111111111111111"
)

func arrival(photo string) map[string]any {
	return map[string]any{"power": "off", "isolation": "shielded_bag", "battery": int64(40),
		"sim_present": true, "card_present": false,
		"photographs": []any{map[string]any{"alg": "SHA-256", "sha256": photo}}}
}

func arrivals(marks ...string) []any {
	out := []any{}
	for i, m := range marks {
		photo := photoABC
		if i%2 == 1 {
			photo = photoABCDBC
		}
		out = append(out, map[string]any{"mark": m, "condition_arrived": arrival(photo)})
	}
	return out
}

// acceptData is valid data for a case whose items are marks (default: the single item M-1).
func acceptData(marks ...string) map[string]any {
	if len(marks) == 0 {
		marks = []string{"M-1"}
	}
	return map[string]any{
		"items": arrivals(marks...),
		"checks": map[string]any{
			"seals_intact": true, "documents_present": true, "condition_as_described": true,
		},
		"handed_over_by": map[string]any{"name": "SI Ravi Kumar", "rank": "Sub-Inspector", "id": "PS-4471"},
		"received_by":    person("Dr. Meera Nair"),
		"priority":       "urgent",
	}
}

func rejectData() map[string]any {
	return map[string]any{"reason": "Seal number on the list does not match the seal on the device"}
}

func raw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// mutate returns acceptData (for item M-1) after f has changed it.
func mutate(f func(m map[string]any)) map[string]any {
	m := acceptData()
	f(m)
	return m
}

func itemsOf(m map[string]any) []any { return m["items"].([]any) }

func firstItem(m map[string]any) map[string]any { return itemsOf(m)[0].(map[string]any) }

func condOf(m map[string]any) map[string]any {
	return firstItem(m)["condition_arrived"].(map[string]any)
}

func checksOf(m map[string]any) map[string]any { return m["checks"].(map[string]any) }

func TestParseAcceptance_GoodBlockIsRead_FR_WF_02(t *testing.T) {
	got, err := workflow.ParseAcceptance(raw(t, acceptData()))
	if err != nil {
		t.Fatal(err)
	}
	want := workflow.Acceptance{
		Checks:       workflow.Checks{SealsIntact: true, DocumentsPresent: true, ConditionAsDescribed: true},
		HandedOverBy: workflow.Person{Name: "SI Ravi Kumar", Rank: "Sub-Inspector", ID: "PS-4471"},
		ReceivedBy:   workflow.Person{Name: "Dr. Meera Nair"},
		Priority:     "urgent",
	}
	if got.Priority != want.Priority || got.Checks != want.Checks || got.HandedOverBy != want.HandedOverBy ||
		got.ReceivedBy != want.ReceivedBy {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if len(got.Items) != 1 || got.Items[0].Mark != "M-1" {
		t.Fatalf("items = %+v", got.Items)
	}
	c := got.Items[0].Condition
	h, _ := hex.DecodeString(photoABC)
	if c.Power != "off" || c.Isolation != "shielded_bag" || c.Battery == nil || *c.Battery != 40 ||
		len(c.Photographs) != 1 || !bytes.Equal(c.Photographs[0][:], h) {
		t.Fatalf("condition = %+v", c)
	}
	if got.Priority != want.Priority {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseAcceptance_FailedChecksAreRecordedNotRefused_FR_WF_02(t *testing.T) {
	d := mutate(func(m map[string]any) {
		c := checksOf(m)
		c["seals_intact"], c["condition_as_described"] = false, false
		c["notes"] = "Seal on M-2 cut; screen cracked, not on the seizure list"
	})
	got, err := workflow.ParseAcceptance(raw(t, d))
	if err != nil {
		t.Fatal(err)
	}
	if got.Checks.SealsIntact || got.Checks.ConditionAsDescribed || !got.Checks.DocumentsPresent ||
		got.Checks.Notes != "Seal on M-2 cut; screen cracked, not on the seizure list" {
		t.Fatalf("checks = %+v", got.Checks)
	}
}

func TestParseAcceptance_EveryPriorityKept_FR_WF_03(t *testing.T) {
	for _, p := range []string{"critical", "urgent", "routine"} {
		got, err := workflow.ParseAcceptance(raw(t, mutate(func(m map[string]any) { m["priority"] = p })))
		if err != nil || got.Priority != p {
			t.Errorf("%s: got %+v, err %v", p, got, err)
		}
	}
}

func TestParseAcceptance_BadBlocksRefused_FR_WF_02(t *testing.T) {
	bad := map[string]map[string]any{
		"no checks":                   mutate(func(m map[string]any) { delete(m, "checks") }),
		"no seals check":              mutate(func(m map[string]any) { delete(checksOf(m), "seals_intact") }),
		"no documents check":          mutate(func(m map[string]any) { delete(checksOf(m), "documents_present") }),
		"no condition check":          mutate(func(m map[string]any) { delete(checksOf(m), "condition_as_described") }),
		"check as text":               mutate(func(m map[string]any) { checksOf(m)["seals_intact"] = "true" }),
		"check null":                  mutate(func(m map[string]any) { checksOf(m)["seals_intact"] = nil }),
		"notes null":                  mutate(func(m map[string]any) { checksOf(m)["notes"] = nil }),
		"notes not text":              mutate(func(m map[string]any) { checksOf(m)["notes"] = 5 }),
		"unknown check key":           mutate(func(m map[string]any) { checksOf(m)["seal_intact"] = true }),
		"no handed over by":           mutate(func(m map[string]any) { delete(m, "handed_over_by") }),
		"no received by":              mutate(func(m map[string]any) { delete(m, "received_by") }),
		"handed over by null":         mutate(func(m map[string]any) { m["handed_over_by"] = nil }),
		"handed over by as text":      mutate(func(m map[string]any) { m["handed_over_by"] = "SI Ravi Kumar" }),
		"handed over name empty":      mutate(func(m map[string]any) { m["handed_over_by"] = person("") }),
		"handed over name blank":      mutate(func(m map[string]any) { m["handed_over_by"] = person("  \t") }),
		"received name empty":         mutate(func(m map[string]any) { m["received_by"] = person("") }),
		"person without name":         mutate(func(m map[string]any) { m["received_by"] = map[string]any{"rank": "Dr"} }),
		"person rank empty":           mutate(func(m map[string]any) { m["received_by"] = map[string]any{"name": "A", "rank": ""} }),
		"person id null":              mutate(func(m map[string]any) { m["received_by"] = map[string]any{"name": "A", "id": nil} }),
		"person unknown key":          mutate(func(m map[string]any) { m["received_by"] = map[string]any{"name": "A", "badge": "1"} }),
		"no priority":                 mutate(func(m map[string]any) { delete(m, "priority") }),
		"priority null":               mutate(func(m map[string]any) { m["priority"] = nil }),
		"priority empty":              mutate(func(m map[string]any) { m["priority"] = "" }),
		"priority capitalised":        mutate(func(m map[string]any) { m["priority"] = "Urgent" }),
		"priority unknown":            mutate(func(m map[string]any) { m["priority"] = "high" }),
		"priority padded":             mutate(func(m map[string]any) { m["priority"] = "urgent " }),
		"requested priority repeated": mutate(func(m map[string]any) { m["priority_requested"] = "routine" }),
		"part a acknowledgement":      mutate(func(m map[string]any) { m["part_a_acknowledged"] = true }),
		"unknown key":                 mutate(func(m map[string]any) { m["extra"] = 1 }),
	}
	for name, d := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := workflow.ParseAcceptance(raw(t, d)); !errors.Is(err, workflow.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestParseAcceptance_ItemsKeepOrderAndEachCondition_FR_ITEM_06(t *testing.T) {
	got, err := workflow.ParseAcceptance(raw(t, acceptData("M-2", "M-1", "M-3")))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 3 || got.Items[0].Mark != "M-2" || got.Items[1].Mark != "M-1" || got.Items[2].Mark != "M-3" {
		t.Fatalf("items = %+v", got.Items)
	}
	// The second entry used the second photograph.
	h, _ := hex.DecodeString(photoABCDBC)
	if p := got.Items[1].Condition.Photographs; len(p) != 1 || !bytes.Equal(p[0][:], h) {
		t.Fatalf("photographs of M-1 = %x", p)
	}
}

// ParseAcceptance is pure: it does not look at the case or the store, so an unstored photograph still parses.
func TestParseAcceptance_DoesNotCheckTheStore_FR_ITEM_06(t *testing.T) {
	d := mutate(func(m map[string]any) {
		m["items"] = []any{map[string]any{"mark": "ZZ-9", "condition_arrived": arrival(photoAbsent)}}
	})
	if _, err := workflow.ParseAcceptance(raw(t, d)); err != nil {
		t.Fatal(err)
	}
}

func TestParseAcceptance_NotAnObjectOrRepeatedKeyRefused_FR_WF_02(t *testing.T) {
	good := string(raw(t, acceptData()))
	for name, in := range map[string]string{
		"empty":        ``,
		"null":         `null`,
		"array":        `[]`,
		"text":         `"accept"`,
		"trailing":     good + ` {}`,
		"repeated key": `{"priority":"urgent","priority":"critical",` + good[1:],
		"repeated check key": `{"checks":{"seals_intact":true,"seals_intact":false,"documents_present":true,"condition_as_described":true},` +
			`"handed_over_by":{"name":"A"},"received_by":{"name":"B"},"priority":"routine"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := workflow.ParseAcceptance(json.RawMessage(in)); !errors.Is(err, workflow.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestParseRejection_ReasonRequiredAndNotBlank_FR_WF_02(t *testing.T) {
	got, err := workflow.ParseRejection(raw(t, rejectData()))
	if err != nil || got.Reason != "Seal number on the list does not match the seal on the device" {
		t.Fatalf("got %+v, err %v", got, err)
	}
	for name, d := range map[string]any{
		"no reason":       map[string]any{},
		"empty reason":    map[string]any{"reason": ""},
		"blank reason":    map[string]any{"reason": " \n\t "},
		"null reason":     map[string]any{"reason": nil},
		"reason not text": map[string]any{"reason": 7},
		"unknown key":     map[string]any{"reason": "x", "priority": "urgent"},
		"accept data":     acceptData(),
		"not an object":   []any{"x"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := workflow.ParseRejection(raw(t, d)); !errors.Is(err, workflow.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
	if _, err := workflow.ParseRejection(json.RawMessage(`{"reason":"a","reason":"b"}`)); !errors.Is(err, workflow.ErrInvalid) {
		t.Errorf("repeated key: err = %v, want ErrInvalid", err)
	}
}

// ---------- through Apply: real database, real signature ----------

func TestApply_GoodAcceptSavesOneBlockAndCaseIsAccepted_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1", "M-2")
	before := e.countBlocks()
	b := e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData("M-1", "M-2")))
	if got := e.countBlocks(); got != before+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", before, got)
	}
	if b.CaseRef != caseRef {
		t.Fatalf("block case = %q", b.CaseRef)
	}
	if got := e.stateOf(caseRef); got.Case != workflow.CaseAccepted {
		t.Fatalf("state = %+v, want accepted", got)
	}
}

func TestApply_GoodRejectSavesOneBlockAndCaseIsRejected_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	before := e.countBlocks()
	e.mustApply(dsc(t, lm, caseRef, "case.rejected", rejectData()))
	if got := e.countBlocks(); got != before+1 {
		t.Fatalf("blocks %d -> %d, want exactly one more", before, got)
	}
	if got := e.stateOf(caseRef); got.Case != workflow.CaseRejected {
		t.Fatalf("state = %+v, want rejected", got)
	}
}

// The signed reason is kept in the block's content, as the Lab Manager signed it.
func TestApply_RejectReasonIsInTheSavedBlock_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.mustApply(dsc(t, lm, caseRef, "case.rejected", rejectData()))
	blocks := e.caseBlocks(caseRef)
	if len(blocks) != 2 || blocks[1].CaseSeq != 2 {
		t.Fatalf("case has %d blocks", len(blocks))
	}
	var env struct {
		Content struct {
			Action string
			Data   struct{ Reason string }
		}
	}
	if err := json.Unmarshal(blocks[1].Envelope, &env); err != nil {
		t.Fatal(err)
	}
	if env.Content.Action != "case.rejected" || env.Content.Data.Reason != rejectData()["reason"] {
		t.Fatalf("saved content = %+v", env.Content)
	}
}

func TestApply_RejectWithoutAReasonSavesNoBlock_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	outer := t
	for name, d := range map[string]map[string]any{
		"missing": {}, "empty": {"reason": ""}, "blank": {"reason": "   "},
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refused(dsc(t, lm, caseRef, "case.rejected", d), workflow.ErrInvalid)
		})
	}
	e.t = outer
	// A null reason cannot even be signed: the ledger refuses null in content (D-14),
	// so such a reject never reaches Apply. ParseRejection refuses it too.
	if _, err := (ledger.Content{Action: "case.rejected", Actor: lm.ID, Case: caseRef, Data: map[string]any{"reason": nil}, ID: strings.Repeat("a", 32), Role: string(lm.Role), Time: now}).Bytes(); err == nil {
		t.Error("the ledger built content with a null reason")
	}
	if got := e.stateOf(caseRef); got.Case != workflow.CaseSubmitted {
		t.Fatalf("a refused reject changed the state: %+v", got)
	}
}

func TestApply_BadAcceptSavesNoBlock_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	outer := t
	for name, d := range map[string]map[string]any{
		"empty data":       {},
		"no priority":      mutate(func(m map[string]any) { delete(m, "priority") }),
		"unknown priority": mutate(func(m map[string]any) { m["priority"] = "high" }),
		"no receiver":      mutate(func(m map[string]any) { delete(m, "received_by") }),
		"blank hander":     mutate(func(m map[string]any) { m["handed_over_by"] = person(" ") }),
		"no checks":        mutate(func(m map[string]any) { delete(m, "checks") }),
		"reject data":      rejectData(),
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refused(dsc(t, lm, caseRef, "case.accepted", d), workflow.ErrInvalid)
		})
	}
	e.t = outer
	if got := e.stateOf(caseRef); got.Case != workflow.CaseSubmitted {
		t.Fatalf("a refused accept changed the state: %+v", got)
	}
}

// Accept data on a reject, and reject data on an accept, are each refused by the parser of the action named in the block.
func TestApply_DataOfTheOtherOutcomeRefused_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.refused(dsc(t, lm, caseRef, "case.rejected", acceptData()), workflow.ErrInvalid)
	e.refused(dsc(t, lm, caseRef, "case.accepted", rejectData()), workflow.ErrInvalid)
}

// A rejected case may be accepted only after the IO resubmits (D-16 / SDS 10.2): a second decision is out of order, not invalid.
func TestApply_DecisionAfterRejectIsOutOfOrder_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	e.mustApply(dsc(t, lm, caseRef, "case.rejected", rejectData()))
	e.refused(dsc(t, lm, caseRef, "case.accepted", acceptData()), workflow.ErrOutOfOrder)
	e.refused(dsc(t, lm, caseRef, "case.rejected", rejectData()), workflow.ErrOutOfOrder)
}

// ---------- condition on arrival through Apply (FR-ITEM-06, SDS 10.3) ----------

func TestApply_AcceptNeedsExactlyTheCasesItems_FR_ITEM_06(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1", "M-2")
	outer := t
	for name, marks := range map[string][]string{
		"a missing item":       {"M-1"},
		"an extra item":        {"M-1", "M-2", "M-3"},
		"an unknown mark":      {"M-1", "M-9"},
		"only unknown marks":   {"X-1", "X-2"},
		"a repeated mark":      {"M-1", "M-1", "M-2"},
		"a mark in other case": {"M-1", "M-2", "311/2026"},
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refused(dsc(t, lm, caseRef, "case.accepted", acceptData(marks...)), workflow.ErrInvalid)
		})
	}
	e.t = outer
	if got := e.stateOf(caseRef); got.Case != workflow.CaseSubmitted {
		t.Fatalf("a refused accept changed the state: %+v", got)
	}
	// The marks in any order are accepted.
	e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData("M-2", "M-1")))
}

func TestApply_AcceptRefusesAPhotographThatIsNotStored_FR_ITEM_06(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1", "M-2")
	d := acceptData("M-1", "M-2")
	itemsOf(d)[1].(map[string]any)["condition_arrived"] = arrival(photoAbsent)
	e.refused(dsc(t, lm, caseRef, "case.accepted", d), workflow.ErrInvalid)
	if got := e.stateOf(caseRef); got.Case != workflow.CaseSubmitted {
		t.Fatalf("state = %+v", got)
	}
	// Once the file is stored (the text whose SHA-256 is photoABC), the same shape is accepted.
	e.mustApply(dsc(t, lm, caseRef, "case.accepted", acceptData("M-1", "M-2")))
}

func TestApply_AcceptRefusesAConditionWithNoPhotograph_FR_ITEM_06(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	d := mutate(func(m map[string]any) { condOf(m)["photographs"] = []any{} })
	e.refused(dsc(t, lm, caseRef, "case.accepted", d), workflow.ErrInvalid)
}

// A second photograph in one condition is checked too.
func TestApply_AcceptChecksEveryPhotographOfACondition_FR_ITEM_06(t *testing.T) {
	e := newEnv(t)
	e.register(caseRef, "M-1")
	d := mutate(func(m map[string]any) {
		condOf(m)["photographs"] = []any{
			map[string]any{"alg": "SHA-256", "sha256": photoABC},
			map[string]any{"alg": "SHA-256", "sha256": photoAbsent},
		}
	})
	e.refused(dsc(t, lm, caseRef, "case.accepted", d), workflow.ErrInvalid)
}
