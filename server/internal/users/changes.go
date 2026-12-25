package users

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Change is one confirmed change of a user, told to the officer and to the Auditor (FR-ADM-04).
type Change struct {
	Block       int64     `json:"block"`
	At          time.Time `json:"at"`
	UserID      string    `json:"user_id"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	Active      bool      `json:"active"`
	ProposedBy  string    `json:"proposed_by"`
	ConfirmedBy string    `json:"confirmed_by"`
	// Reset is "password", "authenticator" or "both" for a reset of sign-in, which changes nothing else.
	Reset  string `json:"reset,omitempty"`
	Reason string `json:"reason,omitempty"`
	// NewCertSHA256 is the fingerprint of the new certificate when this change replaced the certificate.
	NewCertSHA256 string `json:"new_cert_sha256,omitempty"`
	// WasRole is the role of the record before this change; "" for a new user.
	WasRole string `json:"-"`
}

// Changes are the confirmed changes of users among blocks, oldest first. The blocks must hold each proposal before
// its confirmation and are taken as checked: it applies no rule of its own. An appointment of an acting officer is
// not a change of an account.
func Changes(blocks []ledger.Block) ([]Change, error) {
	type proposal struct {
		by   string
		data json.RawMessage
	}
	proposals := map[string]proposal{}
	type before struct{ role, cert string }
	last := map[string]before{} // by user ID
	var out []Change
	for _, b := range blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return nil, fmt.Errorf("users: read a block: %w", err)
		}
		var c struct {
			Action, Actor, ID string
			Data              json.RawMessage
		}
		if err := json.Unmarshal(e.Content, &c); err != nil {
			return nil, fmt.Errorf("users: read block %d: %w", e.N, err)
		}
		switch c.Action {
		case actionProposed:
			proposals[c.ID] = proposal{c.Actor, c.Data}
		case actionConfirmed:
			var d struct {
				Proposal string `json:"proposal"`
			}
			if err := json.Unmarshal(c.Data, &d); err != nil {
				return nil, fmt.Errorf("users: read block %d: %w", e.N, err)
			}
			p, ok := proposals[d.Proposal]
			if !ok {
				continue // of an appointment
			}
			change := Change{Block: e.N, At: e.SavedAt, ProposedBy: p.by, ConfirmedBy: c.Actor}
			var record struct {
				UserID string `json:"user_id"`
				Name   string `json:"name"`
				Role   string `json:"role"`
				Active bool   `json:"active"`
				Cert   string `json:"cert_sha256"`
				Reset  string `json:"reset"`
				Reason string `json:"reason"`
			}
			if err := json.Unmarshal(p.data, &record); err != nil {
				return nil, fmt.Errorf("users: read the proposal of block %d: %w", e.N, err)
			}
			change.UserID, change.Name, change.Role, change.Active = record.UserID, record.Name, record.Role, record.Active
			change.Reset, change.Reason = record.Reset, record.Reason
			was := last[record.UserID]
			change.WasRole = was.role
			if was.cert != "" && was.cert != record.Cert {
				change.NewCertSHA256 = record.Cert
			}
			last[record.UserID] = before{record.Role, record.Cert}
			out = append(out, change)
		}
	}
	return out, nil
}
