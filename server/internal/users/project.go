// Package users projects the user table from user.proposed and user.confirmed
// blocks (SDS 10.3, FR-ADM-04). The ledger is the truth; the users table is a
// working copy that Rebuild can recreate.
package users

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ErrRefused means a user block breaks the rules for changing users.
var ErrRefused = errors.New("users: refused")

// User is one projected user. Inactive users stay in the projection.
type User struct {
	UserID     string
	Name       string
	Role       auth.Role
	CertSHA256 [32]byte
	Active     bool
	LastBlock  int64 // number of the confirming block
}

const (
	actionProposed  = "user.proposed"
	actionConfirmed = "user.confirmed"
)

func refuse(n int64, format string, a ...any) error {
	return fmt.Errorf("%w: block %d: %s", ErrRefused, n, fmt.Sprintf(format, a...))
}

// proposal is a user.proposed block that may still be confirmed.
type proposal struct {
	proposer   string
	rec        User
	version    int64 // the target's LastBlock when proposed; 0 if it did not exist
	confirmed  bool
	installing bool // made during installation: its proposer need not be active
}

// Project builds the users from the blocks, in order, and refuses a block that
// breaks the rules. Blocks of other actions are ignored. It does not check
// hash links or the signatures themselves; Save does (auth.CheckSignature).
func Project(blocks []ledger.Block) ([]User, error) {
	users, _, err := project(blocks)
	return users, err
}

// project is Project, and also returns the certificate registered for the
// actor of the last user block: the one its signature must be made with.
//
// Installation lasts from the start of the ledger until the first accepted
// user.confirmed (D-9). Nobody is in the table yet, so an actor is trusted
// only as far as an installation proposal names it, with its role and
// certificate. Each user_id may be named by one installation proposal only.
func project(blocks []ledger.Block) ([]User, [32]byte, error) {
	var registered [32]byte
	byID := map[string]User{}
	proposals := map[string]*proposal{} // by the proposal's one-time ID
	named := map[string]User{}          // installation proposals, by user_id
	installing := true
	for _, b := range blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return nil, registered, fmt.Errorf("users: block %d: %w", b.N, err)
		}
		var c struct {
			Action string          `json:"action"`
			Actor  string          `json:"actor"`
			Role   string          `json:"role"`
			ID     string          `json:"id"`
			Case   string          `json:"case"`
			Data   json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(e.Content, &c); err != nil {
			return nil, registered, fmt.Errorf("users: block %d: content: %w", b.N, err)
		}
		if c.Action != actionProposed && c.Action != actionConfirmed {
			continue
		}
		signer, err := checkSigned(b.N, e, c.Actor, c.Case)
		if err != nil {
			return nil, registered, err
		}
		var rec User
		var proposalID string
		if c.Action == actionProposed {
			rec, err = parseProposal(b.N, c.Data)
		} else {
			proposalID, err = parseConfirmation(b.N, c.Data)
		}
		if err != nil {
			return nil, registered, err
		}
		// A self-proposal is the only way the first two installation
		// proposals can exist, so it is the one place the proposer role rule is skipped.
		selfProposal := installing && c.Action == actionProposed && rec.UserID == c.Actor && string(rec.Role) == c.Role
		registered, err = actorCert(b.N, installing, byID, named, c.Actor, c.Role, rec, selfProposal)
		if err != nil {
			return nil, registered, err
		}
		if signer != registered {
			return nil, registered, refuse(b.N, "signed with a certificate that is not the one registered for %s", c.Actor)
		}
		role, _ := auth.ParseRole(c.Role) // c.Role is not empty; an unknown role fails the role rules below
		if c.Action == actionProposed {
			if err := checkCertUnused(b.N, byID, named, installing, rec); err != nil {
				return nil, registered, err
			}
			if _, dup := named[rec.UserID]; installing && dup {
				return nil, registered, refuse(b.N, "installation already named %s", rec.UserID)
			}
			cur, exists := byID[rec.UserID]
			if !selfProposal && !proposerMayChange(role, cur, exists, rec) {
				return nil, registered, refuse(b.N, "%s may not propose this change", c.Role)
			}
			if installing {
				named[rec.UserID] = rec
			}
			proposals[c.ID] = &proposal{proposer: c.Actor, rec: rec, version: cur.LastBlock, installing: installing}
			continue
		}
		p, ok := proposals[proposalID]
		if !ok {
			return nil, registered, refuse(b.N, "no such proposal")
		}
		if p.confirmed {
			return nil, registered, refuse(b.N, "proposal already confirmed")
		}
		cur := byID[p.rec.UserID] // zero value, LastBlock 0, when the user is new
		if cur.LastBlock != p.version {
			return nil, registered, refuse(b.N, "proposal is stale: user %s changed after it", p.rec.UserID)
		}
		if c.Actor == p.proposer {
			return nil, registered, refuse(b.N, "the proposer may not confirm")
		}
		if !p.installing && !byID[p.proposer].Active {
			return nil, registered, refuse(b.N, "proposer %s is no longer active", p.proposer)
		}
		if !confirmerMayChange(role, cur, p.rec) {
			return nil, registered, refuse(b.N, "%s may not confirm this change", c.Role)
		}
		p.confirmed = true
		p.rec.LastBlock = b.N
		byID[p.rec.UserID] = p.rec
		installing = false
	}
	out := make([]User, 0, len(byID))
	for _, u := range byID {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	return out, registered, nil
}

// checkSigned holds a user block to its form: one DSC signature by the actor
// (no session), no case (B2). It returns the SHA-256 of the signing certificate.
func checkSigned(n int64, e ledger.Envelope, actor, caseRef string) ([32]byte, error) {
	if len(e.Signatures) != 1 || e.Session != 0 {
		return [32]byte{}, refuse(n, "user blocks must carry exactly one DSC signature")
	}
	sig := e.Signatures[0]
	if sig.By != actor {
		return [32]byte{}, refuse(n, "signature is by %q, not the actor %q", sig.By, actor)
	}
	if caseRef != "" {
		return [32]byte{}, refuse(n, "user blocks belong to no case")
	}
	if len(sig.Certs) == 0 {
		return [32]byte{}, refuse(n, "signature carries no certificate")
	}
	der, err := base64.StdEncoding.DecodeString(sig.Certs[0])
	if err != nil {
		return [32]byte{}, refuse(n, "signing certificate is not base64")
	}
	return sha256.Sum256(der), nil
}

// actorCert holds the actor to the rules for who may act and returns the
// certificate registered for it. During installation the actor must be named
// by an installation proposal (earlier, or rec when it is a self-proposal)
// with the same role. Afterwards it must be an active user with that role.
func actorCert(n int64, installing bool, byID, named map[string]User, actor, role string, rec User, self bool) ([32]byte, error) {
	var u User
	var ok bool
	switch {
	case self:
		u, ok = rec, true
	case installing:
		u, ok = named[actor]
		ok = ok && string(u.Role) == role
	default:
		u, ok = byID[actor]
		ok = ok && u.Active && string(u.Role) == role
	}
	if !ok {
		return [32]byte{}, refuse(n, "actor %s is not a named or active user with role %s", actor, role)
	}
	return u.CertSHA256, nil
}

// checkCertUnused refuses a proposal whose certificate belongs to another user
// (projected, active or not, or named during installation): one person, one account.
func checkCertUnused(n int64, byID, named map[string]User, installing bool, rec User) error {
	others := []map[string]User{byID}
	if installing {
		others = append(others, named)
	}
	for _, m := range others {
		for _, u := range m {
			if u.UserID != rec.UserID && u.CertSHA256 == rec.CertSHA256 {
				return refuse(n, "certificate already belongs to %s", u.UserID)
			}
		}
	}
	return nil
}

// proposerMayChange: a Super Admin proposes, but a Lab Manager does when the
// record is or becomes a Super Admin's.
func proposerMayChange(role auth.Role, cur User, exists bool, rec User) bool {
	if (exists && cur.Role == auth.SuperAdmin) || rec.Role == auth.SuperAdmin {
		return role == auth.LabManager
	}
	return role == auth.SuperAdmin
}

// confirmerMayChange: a Lab Manager confirms, but an Auditor does when the
// record is or becomes a Lab Manager's or Super Admin's.
func confirmerMayChange(role auth.Role, cur User, rec User) bool {
	high := func(r auth.Role) bool { return r == auth.LabManager || r == auth.SuperAdmin }
	if high(cur.Role) || high(rec.Role) {
		return role == auth.Auditor
	}
	return role == auth.LabManager
}

// dataFields reads data as an object with exactly the given keys.
func dataFields(n int64, data json.RawMessage, keys ...string) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil || len(m) != len(keys) {
		return nil, refuse(n, "data must have exactly the keys %v", keys)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, refuse(n, "data is missing %s", k)
		}
	}
	return m, nil
}

func text(n int64, raw json.RawMessage, name string) (string, error) {
	var s string
	if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, &s) != nil || s == "" {
		return "", refuse(n, "%s must be non-empty text", name)
	}
	return s, nil
}

func parseProposal(n int64, data json.RawMessage) (User, error) {
	m, err := dataFields(n, data, "user_id", "name", "role", "cert_sha256", "active")
	if err != nil {
		return User{}, err
	}
	var u User
	if u.UserID, err = text(n, m["user_id"], "user_id"); err != nil {
		return User{}, err
	}
	if u.Name, err = text(n, m["name"], "name"); err != nil {
		return User{}, err
	}
	roleText, err := text(n, m["role"], "role")
	if err != nil {
		return User{}, err
	}
	if u.Role, err = auth.ParseRole(roleText); err != nil {
		return User{}, refuse(n, "%v", err)
	}
	certText, err := text(n, m["cert_sha256"], "cert_sha256")
	if err != nil {
		return User{}, err
	}
	cert, err := hex.DecodeString(certText)
	if err != nil || len(cert) != 32 || hex.EncodeToString(cert) != certText {
		return User{}, refuse(n, "cert_sha256 must be 64 lowercase hex characters")
	}
	copy(u.CertSHA256[:], cert)
	switch {
	case bytes.Equal(m["active"], []byte("true")):
		u.Active = true
	case bytes.Equal(m["active"], []byte("false")):
	default:
		return User{}, refuse(n, "active must be true or false")
	}
	return u, nil
}

func parseConfirmation(n int64, data json.RawMessage) (string, error) {
	m, err := dataFields(n, data, "proposal")
	if err != nil {
		return "", err
	}
	return text(n, m["proposal"], "proposal")
}
