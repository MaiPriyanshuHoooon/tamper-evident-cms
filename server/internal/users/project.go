// Package users projects the user table from user.proposed and user.confirmed
// blocks (SDS 10.3, FR-ADM-04). The ledger is the truth; the users table is a
// working copy that Rebuild can recreate.
package users

import (
	"bytes"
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
	proposer  string
	rec       User
	version   int64 // the target's LastBlock when proposed; 0 if it did not exist
	confirmed bool
}

// Project builds the users from the blocks, in order, and refuses a block that
// breaks the rules. Blocks of other actions are ignored. It does not check
// hash links or signatures.
func Project(blocks []ledger.Block) ([]User, error) {
	byID := map[string]User{}
	proposals := map[string]*proposal{} // by the proposal's one-time ID
	for _, b := range blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return nil, fmt.Errorf("users: block %d: %w", b.N, err)
		}
		var c struct {
			Action string          `json:"action"`
			Actor  string          `json:"actor"`
			Role   string          `json:"role"`
			ID     string          `json:"id"`
			Data   json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(e.Content, &c); err != nil {
			return nil, fmt.Errorf("users: block %d: content: %w", b.N, err)
		}
		if c.Action != actionProposed && c.Action != actionConfirmed {
			continue
		}
		if len(e.Signatures) == 0 || e.Session != 0 {
			return nil, refuse(b.N, "user blocks must carry DSC signatures")
		}
		if err := checkActor(b.N, byID, c.Actor, c.Role); err != nil {
			return nil, err
		}
		role, _ := auth.ParseRole(c.Role) // c.Role is not empty; an unknown role fails the role rules below
		if c.Action == actionProposed {
			rec, err := parseProposal(b.N, c.Data)
			if err != nil {
				return nil, err
			}
			cur, exists := byID[rec.UserID]
			if !proposerMayChange(role, cur, exists, rec) {
				return nil, refuse(b.N, "%s may not propose this change", c.Role)
			}
			proposals[c.ID] = &proposal{proposer: c.Actor, rec: rec, version: cur.LastBlock}
			continue
		}
		id, err := parseConfirmation(b.N, c.Data)
		if err != nil {
			return nil, err
		}
		p, ok := proposals[id]
		if !ok {
			return nil, refuse(b.N, "no such proposal")
		}
		if p.confirmed {
			return nil, refuse(b.N, "proposal already confirmed")
		}
		cur := byID[p.rec.UserID] // zero value, LastBlock 0, when the user is new
		if cur.LastBlock != p.version {
			return nil, refuse(b.N, "proposal is stale: user %s changed after it", p.rec.UserID)
		}
		if c.Actor == p.proposer {
			return nil, refuse(b.N, "the proposer may not confirm")
		}
		if !confirmerMayChange(role, cur, p.rec) {
			return nil, refuse(b.N, "%s may not confirm this change", c.Role)
		}
		p.confirmed = true
		p.rec.LastBlock = b.N
		byID[p.rec.UserID] = p.rec
	}
	out := make([]User, 0, len(byID))
	for _, u := range byID {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	return out, nil
}

// checkActor holds the actor to the table once any user is active. Before
// that, the installation actors are not in the table (D-9) and only the role
// rules apply.
func checkActor(n int64, byID map[string]User, actor, role string) error {
	anyActive := false
	for _, u := range byID {
		if u.Active {
			anyActive = true
			break
		}
	}
	if !anyActive {
		return nil
	}
	u, ok := byID[actor]
	if !ok || !u.Active || string(u.Role) != role {
		return refuse(n, "actor %s is not an active user with role %s", actor, role)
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
