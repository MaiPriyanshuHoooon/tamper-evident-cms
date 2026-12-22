package workflow

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// CaseState is the state of a case (SDS 10.2).
type CaseState string

const (
	CaseNone          CaseState = ""
	CaseSubmitted     CaseState = "submitted"
	CaseRejected      CaseState = "rejected"
	CaseAccepted      CaseState = "accepted"
	CaseAssigned      CaseState = "assigned"
	CaseInExamination CaseState = "in_examination"
	CaseTechReview    CaseState = "tech_review"
	CaseFinalReview   CaseState = "final_review"
	CaseReleased      CaseState = "released"
	CaseResealed      CaseState = "resealed"
	CaseClosed        CaseState = "closed"
)

// ItemState is the state of one item (SDS 10.1).
type ItemState string

const (
	ItemRegistered  ItemState = "registered"
	ItemAssigned    ItemState = "assigned"
	ItemReceived    ItemState = "received"
	ItemVerified    ItemState = "verified"
	ItemMismatch    ItemState = "mismatch"
	ItemNotExamined ItemState = "not_examined"
	ItemReported    ItemState = "reported"
	ItemResealed    ItemState = "resealed"
	ItemReturned    ItemState = "returned"
	ItemKept        ItemState = "kept"
)

// State is a case and its items, keyed by item mark.
type State struct {
	Case  CaseState
	Items map[string]ItemState
	// Held is set by StateOf from the hold blocks of the ledger (FR-WF-10). Next never returns it.
	Held bool
}

// Action is one action of SDS 10.3. Items names the items it covers; Upload is true
// for the receipt of an uploaded file.
type Action struct {
	Name   string
	Items  []string
	Upload bool
}

// Kind tells how the block of an action is made (FR-WF-09, ADR-014).
type Kind int

const (
	DSC     Kind = iota // signed by the officer's DSC
	Session             // made with the sign-in session number
)

var (
	ErrOutOfOrder    = errors.New("workflow: action is out of order")
	ErrUnknownAction = errors.New("workflow: unknown action")
	ErrUnknownItem   = errors.New("workflow: unknown or missing item")
	ErrWrongKind     = errors.New("workflow: block is of the wrong kind for the action")
	ErrRole          = errors.New("workflow: the role may not take this action")
	ErrHeld          = errors.New("workflow: the case is on hold")
)

const (
	actionRegistered  = "case.registered"
	actionResubmitted = "case.resubmitted"
	actionReassigned  = "item.reassigned"
	actionRevealed    = "secret.revealed"
	actionCorrected   = "record.corrected"
)

// rule is one row of the transition table: where an action is allowed and what it changes.
type rule struct {
	kind Kind
	// signers is the number of signatures a DSC block of the action carries; zero means one.
	// case.io_changed has two: the Lab Manager and the new IO. With varies the number depends on the data and
	// the case (item.reassigned, record.corrected), and signers is the most it can be; signersOf names them.
	signers int
	varies  bool
	cases   []CaseState // the case states that allow the action
	// roles may take the action (SDS 10.3 "Who"); an empty list refuses every role. Which officer of
	// the case may take it is a rule of checkContent.
	roles []auth.Role
	// Case-level action: toCase is the new case state; empty keeps it.
	toCase CaseState
	// Item action: every named item must be in one of from; it moves to to (empty keeps it,
	// uploadTo replaces to for an uploaded file). derive then works out the new case state.
	items    bool
	from     []ItemState
	to       ItemState
	uploadTo ItemState
	derive   func(prev CaseState, items map[string]ItemState) CaseState
}

// caseRoles are the roles that work on a case record.
var caseRoles = []auth.Role{auth.IO, auth.LabManager, auth.TeamLead, auth.Analyst}

var (
	preRelease = []CaseState{CaseAccepted, CaseAssigned, CaseInExamination}
	// everyCase is every state of a registered case, in the order of its life, so that a first part of it
	// is the states before a point.
	everyCase = []CaseState{CaseSubmitted, CaseRejected, CaseAccepted, CaseAssigned, CaseInExamination,
		CaseTechReview, CaseFinalReview, CaseReleased, CaseResealed, CaseClosed}
	beforeRelease = everyCase[:7]
	notClosed     = everyCase[:9]
)

var rules = map[string]rule{
	actionRegistered:    {kind: DSC, roles: []auth.Role{auth.IO}, cases: []CaseState{CaseNone}, toCase: CaseSubmitted},
	actionResubmitted:   {kind: DSC, roles: []auth.Role{auth.IO}, cases: []CaseState{CaseRejected}, toCase: CaseSubmitted},
	"case.rejected":     {kind: DSC, roles: []auth.Role{auth.LabManager}, cases: []CaseState{CaseSubmitted}, toCase: CaseRejected},
	"case.accepted":     {kind: DSC, roles: []auth.Role{auth.LabManager}, cases: []CaseState{CaseSubmitted}, toCase: CaseAccepted},
	"review.approved":   {kind: DSC, roles: []auth.Role{auth.TeamLead}, cases: []CaseState{CaseTechReview}, toCase: CaseFinalReview},
	"report.released":   {kind: DSC, roles: []auth.Role{auth.LabManager}, cases: []CaseState{CaseFinalReview}, toCase: CaseReleased},
	"report.downloaded": {kind: Session, roles: []auth.Role{auth.IO}, cases: []CaseState{CaseReleased, CaseResealed}},
	"case.io_changed":   {kind: DSC, signers: 2, roles: []auth.Role{auth.LabManager}, cases: notClosed},
	"comment.added":     {kind: Session, roles: caseRoles, cases: everyCase},
	// The Lab Manager's signature is added for an identity field. Before acceptance checkCorrection refuses it.
	actionCorrected: {kind: DSC, signers: 2, varies: true, roles: caseRoles, cases: beforeRelease},

	"items.assigned": {kind: DSC, roles: []auth.Role{auth.TeamLead}, cases: preRelease, items: true,
		from: []ItemState{ItemRegistered}, to: ItemAssigned, derive: deriveExam},
	actionReassigned: {kind: DSC, signers: 3, varies: true, roles: []auth.Role{auth.TeamLead}, cases: preRelease, items: true,
		from: []ItemState{ItemAssigned, ItemReceived, ItemVerified}, to: ItemAssigned, derive: deriveExam},
	"items.received": {kind: DSC, roles: []auth.Role{auth.Analyst}, cases: preRelease, items: true,
		from: []ItemState{ItemAssigned}, to: ItemReceived, uploadTo: ItemVerified, derive: inExamination},
	"item.imaged": {kind: DSC, roles: []auth.Role{auth.Analyst}, cases: []CaseState{CaseInExamination}, items: true,
		from: []ItemState{ItemReceived}, to: ItemVerified, derive: deriveExam},
	"item.mismatch": {kind: DSC, roles: []auth.Role{auth.Analyst}, cases: preRelease, items: true,
		from: []ItemState{ItemAssigned, ItemReceived}, to: ItemMismatch, derive: deriveExam},
	"item.not_examined": {kind: DSC, roles: []auth.Role{auth.LabManager}, cases: preRelease, items: true,
		from: []ItemState{ItemMismatch}, to: ItemNotExamined, derive: deriveExam},
	"report.signed": {kind: DSC, roles: []auth.Role{auth.Analyst}, cases: []CaseState{CaseInExamination}, items: true,
		from: []ItemState{ItemVerified}, to: ItemReported, derive: deriveExam},
	"review.returned": {kind: DSC, roles: []auth.Role{auth.TeamLead}, cases: []CaseState{CaseTechReview}, items: true,
		from: []ItemState{ItemReported}, to: ItemVerified, derive: inExamination},
	"final.returned": {kind: DSC, roles: []auth.Role{auth.LabManager}, cases: []CaseState{CaseFinalReview}, items: true,
		from: []ItemState{ItemReported}, to: ItemVerified, derive: inExamination},
	"item.reseal_assigned": {kind: DSC, roles: []auth.Role{auth.TeamLead}, cases: []CaseState{CaseReleased}, items: true,
		from: []ItemState{ItemReported, ItemNotExamined}},
	"items.resealed": {kind: DSC, roles: []auth.Role{auth.Analyst}, cases: []CaseState{CaseReleased}, items: true,
		from: []ItemState{ItemReported, ItemNotExamined}, to: ItemResealed, derive: deriveRelease},
	"item.kept": {kind: DSC, roles: []auth.Role{auth.LabManager}, cases: []CaseState{CaseReleased, CaseResealed}, items: true,
		from: []ItemState{ItemReported, ItemNotExamined, ItemResealed}, to: ItemKept, derive: deriveRelease},
	"items.returned": {kind: DSC, roles: []auth.Role{auth.IO}, cases: []CaseState{CaseResealed}, items: true,
		from: []ItemState{ItemResealed}, to: ItemReturned, derive: deriveRelease},
	actionRevealed: {kind: DSC, roles: []auth.Role{auth.Analyst}, cases: everyCase, items: true,
		from: []ItemState{ItemReceived, ItemVerified}},
}

// inExamination moves the case into examination (an item is received, or returned by a review).
func inExamination(CaseState, map[string]ItemState) CaseState { return CaseInExamination }

// deriveExam works out the case state before release from its items (SDS 10.2): technical
// review when every item is finished (reported, or not examined, FR-WF-12); assigned when
// no item is left unassigned. Examination, once begun, is not left for assigned again.
func deriveExam(prev CaseState, items map[string]ItemState) CaseState {
	if allIn(items, ItemReported, ItemNotExamined) {
		return CaseTechReview
	}
	if prev == CaseAccepted && !anyIn(items, ItemRegistered) {
		return CaseAssigned
	}
	return prev
}

// deriveRelease works out the case state after release from its items: closed when every item is returned or
// kept (FR-WF-14), resealed when the items are re-sealed or kept and some still wait to be returned, otherwise
// unchanged. An item that was not examined is re-sealed or kept like any other, so it holds the case open until then.
func deriveRelease(prev CaseState, items map[string]ItemState) CaseState {
	switch {
	case allIn(items, ItemReturned, ItemKept):
		return CaseClosed
	case prev == CaseReleased && allIn(items, ItemResealed, ItemKept):
		return CaseResealed
	}
	return prev
}

func allIn(items map[string]ItemState, states ...ItemState) bool {
	for _, s := range items {
		if !slices.Contains(states, s) {
			return false
		}
	}
	return true
}

func anyIn(items map[string]ItemState, states ...ItemState) bool {
	for _, s := range items {
		if slices.Contains(states, s) {
			return true
		}
	}
	return false
}

// Actions lists every action of the rules table, sorted. The hold actions are not in it.
func Actions() []string {
	return slices.Sorted(maps.Keys(rules))
}

// KindOf tells whether an action is signed with the DSC or made in a session (SDS 10.3).
func KindOf(name string) (Kind, error) {
	r, ok := rules[name]
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrUnknownAction, name)
	}
	return r.kind, nil
}

// CheckRole refuses a role that SDS 10.3 does not name for the action. Admin and Auditor roles
// are in no list, so they never act on a case record (CLAUDE.md 6).
func CheckRole(action string, role auth.Role) error {
	r, ok := rules[action]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownAction, action)
	}
	if !slices.Contains(r.roles, role) {
		return fmt.Errorf("%w: %q for role %q", ErrRole, action, role)
	}
	return nil
}

// Next returns the state after an action, or a refusal. It is pure: s is not changed and the
// result shares no map with it. Roles are not checked here. A held case refuses every action of
// the table with ErrHeld, before the case state is checked (FR-WF-10).
func Next(s State, a Action) (State, error) {
	r, ok := rules[a.Name]
	if !ok {
		return State{}, fmt.Errorf("%w: %q", ErrUnknownAction, a.Name)
	}
	if s.Held {
		return State{}, fmt.Errorf("%w: %s", ErrHeld, a.Name)
	}
	if !slices.Contains(r.cases, s.Case) {
		return State{}, fmt.Errorf("%w: %s in case state %q", ErrOutOfOrder, a.Name, s.Case)
	}
	out := State{Case: s.Case, Items: maps.Clone(s.Items)}
	switch {
	case a.Name == actionRegistered:
		if len(a.Items) == 0 {
			return State{}, fmt.Errorf("%w: a case needs items", ErrUnknownItem)
		}
		out.Items = make(map[string]ItemState, len(a.Items))
		for _, m := range a.Items {
			if _, dup := out.Items[m]; dup || m == "" {
				return State{}, fmt.Errorf("%w: item mark %q", ErrUnknownItem, m)
			}
			out.Items[m] = ItemRegistered
		}
	case a.Name == actionResubmitted && len(a.Items) > 0:
		// The items of the new version replace the old ones. checkContent judges the data, marks included,
		// so that a refusal of it is ErrInvalid.
		out.Items = make(map[string]ItemState, len(a.Items))
		for _, m := range a.Items {
			out.Items[m] = ItemRegistered
		}
	case r.items:
		if len(a.Items) == 0 {
			return State{}, fmt.Errorf("%w: %s names no item", ErrUnknownItem, a.Name)
		}
		for _, m := range a.Items {
			if _, ok := s.Items[m]; !ok {
				return State{}, fmt.Errorf("%w: %q", ErrUnknownItem, m)
			}
		}
		to := r.to
		if a.Upload && r.uploadTo != "" {
			to = r.uploadTo
		}
		for _, m := range a.Items {
			if !slices.Contains(r.from, s.Items[m]) {
				return State{}, fmt.Errorf("%w: %s on item %q in state %q", ErrOutOfOrder, a.Name, m, s.Items[m])
			}
			if to != "" {
				out.Items[m] = to
			}
		}
		if r.derive != nil {
			out.Case = r.derive(s.Case, out.Items)
		}
	}
	if r.toCase != "" {
		out.Case = r.toCase
	}
	return out, nil
}
