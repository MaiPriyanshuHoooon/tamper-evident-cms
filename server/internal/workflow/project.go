package workflow

import (
	"encoding/json"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// content is the part of a block's signed content the state machine reads.
type content struct {
	Action string          `json:"action"`
	Actor  string          `json:"actor"`
	Case   string          `json:"case"`
	Role   string          `json:"role"`
	Data   json.RawMessage `json:"data"`
}

func parseContent(raw []byte) (content, error) {
	var c content
	if err := json.Unmarshal(raw, &c); err != nil {
		return content{}, fmt.Errorf("workflow: content: %w", err)
	}
	return c, nil
}

// action reads the items of a block's data, only for the actions that name items: item marks as
// text, or for a registration the "mark" of each item. Other actions keep their own data (case.accepted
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
	if r := rules[c.Action]; !r.items && c.Action != actionRegistered {
		return a, nil
	}
	for _, raw := range d.Items {
		var mark string
		if c.Action == actionRegistered {
			var it struct {
				Mark string `json:"mark"`
			}
			if err := json.Unmarshal(raw, &it); err != nil {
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

// StateOf replays the blocks of one case, in ledger order, through Next and returns the
// final state (FR-LED-04). It does not check hash links or signatures. Blocks that belong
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
