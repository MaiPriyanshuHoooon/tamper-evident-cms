package users

import (
	"encoding/json"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ReplacesOversightCert tells whether content, a user block that follows blocks, only gives the Lab Manager or
// the Auditor another certificate. That is let through while the ledger is held, so that a lost token cannot keep
// it held for good (SDS §3.6 check 7). blocks are the blocks of no case before it, checked when stored.
func ReplacesOversightCert(blocks []ledger.Block, content []byte) (bool, error) {
	var c struct {
		Action string          `json:"action"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(content, &c); err != nil {
		return false, err
	}
	if c.Action != actionProposed && c.Action != actionConfirmed {
		return false, nil
	}
	p, err := project(blocks)
	if err != nil {
		return false, err
	}
	var rec User
	if c.Action == actionProposed {
		if rec, err = parseProposal(0, c.Data); err != nil {
			return false, nil // no record of a user: not this case; the rules judge the block
		}
	} else {
		confirmed, err := parseConfirmation(0, c.Data)
		if err != nil {
			return false, nil // as above
		}
		for _, w := range p.proposals {
			if w.ID == confirmed.proposal {
				rec = w.Record
			}
		}
	}
	if rec.Role != auth.LabManager && rec.Role != auth.Auditor {
		return false, nil
	}
	for _, u := range p.users {
		if u.UserID == rec.UserID {
			return u.Role == rec.Role && u.Active && rec.Active && u.CertSHA256 != rec.CertSHA256, nil
		}
	}
	return false, nil
}
