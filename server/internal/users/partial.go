package users

// The user blocks of a court package (FR-CRT-01): only those that register an officer who signed a block of the
// case. The rules of the whole history cannot be judged on a part of it, so they are not: the Auditor judged them
// when it received the blocks. Their form is read by the same parsers.

import (
	"encoding/json"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// userContent reads one user block: its envelope and the parts of its content that registration needs.
func userContent(b ledger.Block) (e ledger.Envelope, action, actor, caseRef, id string, data json.RawMessage, err error) {
	if e, err = ledger.ParseEnvelope(b.Envelope); err != nil {
		return
	}
	var c struct {
		Action, Actor, Case, ID string
		Data                    json.RawMessage
	}
	err = json.Unmarshal(e.Content, &c)
	return e, c.Action, c.Actor, c.Case, c.ID, c.Data, err
}

// RecordBlocks returns, in block order, the confirming blocks numbered confirmed (User.LastBlock of a record that
// History.At gives) and the proposal that each confirms. noCase are the blocks of no case, checked when stored.
func RecordBlocks(noCase []ledger.Block, confirmed []int64) ([]ledger.Block, error) {
	byN := map[int64]ledger.Block{}
	byID := map[string]int64{}
	for _, b := range noCase {
		_, _, _, _, id, _, err := userContent(b)
		if err != nil {
			return nil, refuse(b.N, "unreadable: %v", err)
		}
		byN[b.N], byID[id] = b, b.N
	}
	var want []int64
	for _, n := range confirmed {
		b, ok := byN[n]
		if !ok {
			return nil, refuse(n, "no such user block")
		}
		_, _, _, _, _, data, err := userContent(b)
		if err != nil {
			return nil, refuse(n, "unreadable: %v", err)
		}
		var c struct {
			Proposal string `json:"proposal"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return nil, refuse(n, "unreadable: %v", err)
		}
		p, ok := byID[c.Proposal]
		if !ok {
			return nil, refuse(n, "no such proposal")
		}
		want = append(want, p, n)
	}
	slices.Sort(want)
	var out []ledger.Block
	for _, n := range slices.Compact(want) {
		out = append(out, byN[n])
	}
	return out, nil
}

// PartialHistory is the history that the given user blocks show, in block order, and for each of them the
// fingerprint of the certificate it was signed with. Each confirmation needs its proposal among the blocks. It
// checks the form of each block, not who may change whom, and no signature.
func PartialHistory(blocks []ledger.Block) (History, map[int64][32]byte, error) {
	proposals := map[string]User{}
	certs := map[int64][32]byte{}
	var h History
	for _, b := range blocks {
		e, action, actor, caseRef, id, data, err := userContent(b)
		if err != nil {
			return History{}, nil, refuse(b.N, "unreadable: %v", err)
		}
		if certs[b.N], err = checkSigned(b.N, e, actor, caseRef); err != nil {
			return History{}, nil, err
		}
		if action == actionConfirmed {
			var d struct {
				Proposal string `json:"proposal"`
			}
			if err := json.Unmarshal(data, &d); err != nil {
				return History{}, nil, refuse(b.N, "unreadable: %v", err)
			}
			if p := h.acting.proposal(d.Proposal); p != nil {
				if err := p.shows(b.N, data); err != nil {
					return History{}, nil, err
				}
				h.acting.take(b.N, e.SavedAt, p, nil)
				continue
			}
		}
		switch action {
		case actionActing:
			a, ends, err := h.acting.readProposal(b.N, data)
			if err != nil {
				return History{}, nil, err
			}
			if ends == nil {
				a.Proposal = id
			}
			h.acting.proposals = append(h.acting.proposals, &actingProposal{n: b.N, id: id, rec: a, ends: ends})
		case actionProposed:
			if proposals[id], err = parseProposal(b.N, data); err != nil {
				return History{}, nil, err
			}
		case actionConfirmed:
			c, err := parseConfirmation(b.N, data)
			if err != nil {
				return History{}, nil, err
			}
			rec, ok := proposals[c.proposal]
			if !ok {
				return History{}, nil, refuse(b.N, "the proposal it confirms is not here")
			}
			if err := c.matches(b.N, rec); err != nil {
				return History{}, nil, err
			}
			rec.LastBlock = b.N
			h.records = append(h.records, rec)
		default:
			return History{}, nil, refuse(b.N, "not a user block")
		}
	}
	return h, certs, nil
}
