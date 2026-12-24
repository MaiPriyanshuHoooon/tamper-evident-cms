package workflow

// What the earlier blocks of a case say: who holds it and each item, and what was registered (FR-LED-04). The rules
// read this from the blocks, never from the working rows.

import (
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// regItem is what the latest registration of the case says about one item.
type regItem struct {
	lockHeld bool // a lock PIN, password or pattern is held for it
	upload   bool
	seal     string
	prints   [][32]byte // fingerprints of the documents of kind "other" with this item's mark
}

// checkAnalyst refuses an actor who is not the analyst of every item, as assignedAnalysts says (not the
// items.analyst working copy).
func checkAnalyst(actor string, marks []string, prior *cases.Log) error {
	by, err := assignedAnalysts(prior)
	if err != nil {
		return err
	}
	for _, mark := range marks {
		if by[mark] != actor {
			return fmt.Errorf("%w: %q is not the analyst of item %q", ErrNotAssigned, actor, mark)
		}
	}
	return nil
}

// A reopening saved from this time on ends a naming for re-sealing. An earlier one is judged by the rule of its
// time, under which the officer named for re-sealing also signed the amended report: such a block must stay valid
// on rebuild and at the Auditor (ADR-036).
var reopeningEndsResealNaming = time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)

// assignedAnalysts maps each item mark to the analyst who has it now: the one of its latest items.assigned or
// item.reassigned block, or the one named after it by item.reseal_assigned. A reopening takes the item back from an
// analyst named only for re-sealing, who never examined it (FR-WF-16, FR-WF-18).
func assignedAnalysts(prior *cases.Log) (map[string]string, error) {
	by, examiner := map[string]string{}, map[string]string{}
	for _, b := range prior.Blocks {
		var err error
		switch c := b.Content; c.Action {
		case actionResealAssigned:
			var marks []string
			var analyst string
			marks, analyst, err = parseResealAssigned(c.Data)
			for _, m := range marks {
				by[m] = analyst
			}
		case actionReassigned:
			var r reassignment
			r, err = parseReassignment(c.Data)
			for _, m := range r.marks {
				by[m], examiner[m] = r.analyst, r.analyst
			}
		case actionAssigned:
			var as []Assignee
			as, err = ParseAssignment(c.Data)
			for _, a := range as {
				by[a.Mark], examiner[a.Mark] = a.Analyst, a.Analyst
			}
		case actionReopened:
			if b.Envelope.SavedAt.Before(reopeningEndsResealNaming) {
				break
			}
			var marks []string
			marks, _, err = parseReopen(c.Data)
			for _, m := range marks {
				by[m] = examiner[m]
			}
		}
		if err != nil {
			return nil, damaged(b.N, err)
		}
	}
	return by, nil
}

// registeredItems reads the items of the case from its latest case.registered or case.resubmitted block, with the
// corrections made to it.
func registeredItems(prior *cases.Log) (map[string]regItem, error) {
	var n int64
	for _, b := range prior.Blocks {
		if a := b.Content.Action; a == actionRegistered || a == actionResubmitted {
			n = b.N
		}
	}
	rec, ok, err := prior.Current(n)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("workflow: the case has no registration block")
	}
	d, err := cases.ParseData(rec.Data, rec.SavedAt)
	if err != nil {
		return nil, damaged(n, err)
	}
	out := make(map[string]regItem, len(d.Items))
	for _, it := range d.Items {
		out[it.Mark] = regItem{upload: it.Type == typeUpload, seal: it.SealNo, lockHeld: it.LockHeld}
	}
	for _, doc := range d.Documents {
		if ri, ok := out[doc.Mark]; ok && doc.Kind == "other" {
			ri.prints = append(ri.prints, doc.SHA256)
			out[doc.Mark] = ri
		}
	}
	return out, nil
}

// registeredPrint is the one registered fingerprint of an uploaded file.
func (ri regItem) registeredPrint(mark string) ([32]byte, error) {
	if len(ri.prints) != 1 {
		return [32]byte{}, fmt.Errorf("%w: item %q needs exactly one registered fingerprint, the case has %d", ErrInvalid, mark, len(ri.prints))
	}
	return ri.prints[0], nil
}

// checkIO refuses an actor who is not the IO of the case.
func checkIO(actor string, prior *cases.Log) error {
	ios, err := caseIOs(prior)
	if err != nil {
		return err
	}
	if len(ios) == 0 {
		return fmt.Errorf("workflow: the case has no registration block")
	}
	if ios[len(ios)-1] != actor {
		return fmt.Errorf("%w: %q is not the IO of the case", ErrNotIO, actor)
	}
	return nil
}

// caseIOs lists the IOs the case has had, the present one last: the actor of its case.registered block, then the
// new IO of each case.io_changed block (not the cases.io working copy).
func caseIOs(prior *cases.Log) (ios []string, err error) {
	for _, b := range prior.Blocks {
		switch b.Content.Action {
		case actionRegistered:
			ios = append(ios, b.Content.Actor)
		case actionIOChanged:
			_, newIO, err := parseIOChange(b.Content.Data)
			if err != nil {
				return nil, damaged(b.N, err)
			}
			ios = append(ios, newIO)
		}
	}
	return ios, nil
}
