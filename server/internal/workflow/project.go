package workflow

// The stored blocks of a case: reading them and replaying their state (FR-LED-04).

import (
	"encoding/json"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// damaged is the refusal for a stored block n that cannot be read. The cause is not wrapped: it is no refusal of
// the data or the right of the officer who acts now.
func damaged(n int64, err error) error {
	return fmt.Errorf("%w: block %d: %v", ledger.ErrDamagedBlock, n, err)
}

// actionOf reads the items of a block's data, only for the actions that name items: item marks as
// text, or for a registration or resubmission the "mark" of each item. Other actions keep their own data (case.accepted
// holds objects under "items"). data.upload marks an uploaded file.
func actionOf(c cases.Content) (Action, error) {
	var d struct {
		Items  []json.RawMessage `json:"items"`
		Upload bool              `json:"upload"`
	}
	if err := json.Unmarshal(c.Data, &d); err != nil {
		return Action{}, fmt.Errorf("workflow: data of %s: %w", c.Action, err)
	}
	a := Action{Name: c.Action, Upload: d.Upload}
	if c.Action == actionReceived {
		var r struct {
			Receipts []struct {
				Mark string `json:"mark"`
				Seal struct {
					Intact json.RawMessage `json:"intact"` // judged by checkStep
				} `json:"seal"`
			} `json:"receipts"`
		}
		if err := json.Unmarshal(c.Data, &r); err != nil {
			return Action{}, fmt.Errorf("workflow: data of %s: %w", c.Action, err)
		}
		for _, rec := range r.Receipts {
			if string(rec.Seal.Intact) == "false" {
				a.Broken = append(a.Broken, rec.Mark)
			}
		}
	}
	registration := c.Action == actionRegistered || c.Action == actionResubmitted
	if c.Action == actionCorrected {
		// Data that cannot be read sends nothing back: checkContent reads it and refuses it.
		corr, err := cases.ParseCorrection(c.Data)
		a.Reviewed = err == nil && corr.Reviewed()
	}
	if c.Action == actionReleased {
		for _, raw := range d.Items {
			var it struct {
				Mark string `json:"mark"`
				Kept bool   `json:"kept"`
			}
			// An entry that cannot be read keeps nothing: checkContent reads the whole list and refuses it.
			if err := json.Unmarshal(raw, &it); err == nil && it.Kept {
				a.Kept = append(a.Kept, it.Mark)
			}
		}
	}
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
	// actionHoldEnded: a hold ended by itself, as the records lost at the end of the ledger are back (D-74).
	actionHoldEnded     = "hold.ended"
	actionWindowOpened  = "maintenance.opened"
	actionWindowClosed  = "maintenance.closed"
	actionClockCompared = "clock.compared"
)

// holdStep reads one of the hold blocks (FR-WF-10, SDS 7). It returns the new state and true
// for a hold block; Case and Items are never changed. For any other block it returns false, and
// the caller runs Next, which refuses an action on a held state with ErrHeld.
//
// A release is judged here only by its shape, two signatures by two different signers; who may sign them is
// checkHold, and the incident record is the Auditor's to check. A release that follows a hold which ended by itself
// says so and lifts nothing: a hold placed since then stays (D-74).
func holdStep(s State, c cases.Content, e ledger.Envelope) (State, bool) {
	switch c.Action {
	case actionHoldPlaced:
		s.Held = true
	case actionIncidentRestore:
		// A restore does not lift the hold; only the release does.
	case actionHoldEnded:
		if len(e.Signatures) == 1 {
			s.Held = false
		}
	case actionHoldReleased:
		var d struct {
			Ended string `json:"hold_ended"`
		}
		// Data that cannot be read is judged as a release without the mark.
		after := json.Unmarshal(c.Data, &d) == nil && d.Ended != ""
		if sigs := e.Signatures; !after && len(sigs) == 2 && sigs[0].By != sigs[1].By {
			s.Held = false
		}
	default:
		return s, false
	}
	return s, true
}

// SentBack tells whether the block of c, which follows the blocks of prior, is a correction that sent its case back
// to the Team Lead (D-77): it corrects what the technical review judged, and that review was standing.
func SentBack(c cases.Content, prior *cases.Log) bool {
	reviewed := func(c cases.Content) bool {
		a, err := actionOf(c)
		return err == nil && a.Reviewed
	}
	if !reviewed(c) {
		return false
	}
	for i := len(prior.Blocks) - 1; i >= 0; i-- {
		switch c := prior.Blocks[i].Content; {
		case c.Action == actionReviewApproved:
			return true
		case c.Action == actionFinalReturned || c.Action == actionReleased || reviewed(c):
			return false
		}
	}
	return false
}

// advance moves the state of a case on by one stored block. held is true for a hold block.
func advance(s State, b cases.Block) (after State, held bool, err error) {
	if after, held = holdStep(s, b.Content, b.Envelope); held {
		return after, true, nil
	}
	a, err := actionOf(b.Content)
	if err != nil {
		return State{}, false, err
	}
	after, err = Next(s, a)
	return after, false, err
}

// readCase reads the stored blocks of one case, each once: the state they lead to and the parsed list. A block that
// cannot be read or replayed is damaged.
func readCase(blocks []ledger.Block) (State, *cases.Log, error) {
	var s State
	log := &cases.Log{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err == nil {
			s, _, err = advance(s, b)
		}
		if err != nil {
			return State{}, nil, damaged(raw.N, err)
		}
		log.Add(b)
	}
	return s, log, nil
}

// StateOf replays the blocks of one case, in ledger order, through Next and returns the
// final state (FR-LED-04). The hold blocks set and clear State.Held; an action block after a hold
// that is not released is an error wrapping ErrHeld. It does not check hash links or signatures. Blocks that belong
// to no case are ignored; a block of another case is an error.
func StateOf(blocks []ledger.Block) (State, error) {
	var s State
	caseRef := ""
	for _, raw := range blocks {
		if raw.CaseRef == "" {
			continue
		}
		if caseRef == "" {
			caseRef = raw.CaseRef
		}
		if raw.CaseRef != caseRef {
			return State{}, fmt.Errorf("workflow: block %d is of case %s, not %s", raw.N, raw.CaseRef, caseRef)
		}
		b, err := cases.ReadBlock(raw)
		if err == nil {
			s, _, err = advance(s, b)
		}
		if err != nil {
			return State{}, fmt.Errorf("workflow: block %d: %w", raw.N, err)
		}
	}
	return s, nil
}
