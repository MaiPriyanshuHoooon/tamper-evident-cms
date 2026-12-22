package workflow

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// content is the part of a block's signed content the state machine reads.
type content struct {
	Action string          `json:"action"`
	Actor  string          `json:"actor"`
	Case   string          `json:"case"`
	Role   string          `json:"role"`
	Data   json.RawMessage `json:"data"`
	Time   time.Time       `json:"time"` // the signed time
}

func parseContent(raw []byte) (content, error) {
	var c content
	if err := json.Unmarshal(raw, &c); err != nil {
		return content{}, fmt.Errorf("workflow: content: %w", err)
	}
	return c, nil
}

// eachBlock reads the content of each of blocks, in order, and gives it to f with the block number. It stops at
// the first error.
func eachBlock(blocks []ledger.Block, f func(n int64, c content) error) error {
	for _, b := range blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		c, err := parseContent(e.Content)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		if err := f(b.N, c); err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
	}
	return nil
}

// action reads the items of a block's data, only for the actions that name items: item marks as
// text, or for a registration or resubmission the "mark" of each item. Other actions keep their own data (case.accepted
// holds objects under "items"). data.upload marks an uploaded file.
func (c content) action() (Action, error) {
	var d struct {
		Items  []json.RawMessage `json:"items"`
		Upload bool              `json:"upload"`
	}
	if err := json.Unmarshal(c.Data, &d); err != nil {
		return Action{}, fmt.Errorf("workflow: data of %s: %w", c.Action, err)
	}
	a := Action{Name: c.Action, Upload: d.Upload}
	registration := c.Action == actionRegistered || c.Action == actionResubmitted
	if r := rules[c.Action]; !r.items && !registration {
		return a, nil
	}
	for _, raw := range d.Items {
		var mark string
		if registration {
			var it struct {
				Mark string `json:"mark"`
			}
			if err := json.Unmarshal(raw, &it); err != nil {
				if c.Action == actionResubmitted {
					continue // checkContent reads the whole data and refuses it with ErrInvalid
				}
				return Action{}, fmt.Errorf("workflow: item of %s: %w", c.Action, err)
			}
			mark = it.Mark
		} else if err := json.Unmarshal(raw, &mark); err != nil {
			return Action{}, fmt.Errorf("workflow: item of %s: %w", c.Action, err)
		}
		a.Items = append(a.Items, mark)
	}
	return a, nil
}

const (
	actionHoldPlaced      = "hold.placed"
	actionIncidentRestore = "incident.restored"
	actionHoldReleased    = "hold.released"
)

// holdStep reads one of the three hold blocks (FR-WF-10, SDS 7). It returns the new state and true
// for a hold block; Case and Items are never changed. For any other block it returns false, and
// the caller runs Next, which refuses an action on a held state with ErrHeld.
//
// limit: a release is checked here only by its shape: two signatures by two different signers.
// M6, the Auditor route that writes hold.released, must check the incident record and that the
// two signers held the Auditor and Lab Manager roles and signed validly.
func holdStep(s State, c content, e ledger.Envelope) (State, bool) {
	switch c.Action {
	case actionHoldPlaced:
		s.Held = true
	case actionIncidentRestore:
		// A restore does not lift the hold; only the release does.
	case actionHoldReleased:
		if sigs := e.Signatures; len(sigs) == 2 && sigs[0].By != sigs[1].By {
			s.Held = false
		}
	default:
		return s, false
	}
	return s, true
}

// StateOf replays the blocks of one case, in ledger order, through Next and returns the
// final state (FR-LED-04). The hold blocks set and clear State.Held; an action block after a hold
// that is not released is an error wrapping ErrHeld. It does not check hash links or signatures. Blocks that belong
// to no case are ignored; a block of another case is an error.
func StateOf(blocks []ledger.Block) (State, error) {
	var s State
	caseRef := ""
	for _, b := range blocks {
		if b.CaseRef == "" {
			continue
		}
		if caseRef == "" {
			caseRef = b.CaseRef
		}
		if b.CaseRef != caseRef {
			return State{}, fmt.Errorf("workflow: block %d is of case %s, not %s", b.N, b.CaseRef, caseRef)
		}
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return State{}, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		c, err := parseContent(e.Content)
		if err != nil {
			return State{}, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		if held, ok := holdStep(s, c, e); ok {
			s = held
			continue
		}
		a, err := c.action()
		if err != nil {
			return State{}, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		if s, err = Next(s, a); err != nil {
			return State{}, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
	}
	return s, nil
}
