// Package users projects the user table from user.proposed and user.confirmed
// blocks (SDS 10.3, FR-ADM-04). The ledger is the truth; the users table is a
// working copy that Rebuild can recreate.
package users

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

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
	// Reset is set on a record made by a reset of sign-in (FR-ADM-04): "password", "authenticator" or "both".
	// Reason is why.
	Reset  string
	Reason string
}

const (
	actionProposed  = "user.proposed"
	actionConfirmed = "user.confirmed"
	// A new revocation list brought in by two persons (FR-SIG-03). It changes no user; it is judged here because
	// it is a block of no case whose signers the user blocks register.
	actionImported = "revocation.imported"
	// A new password or authenticator that an officer set alone (FR-ADM-04, D-75). It changes no user; the sign-in
	// reads it (auth.Resets), so that a stored account of before is not accepted again. Its signer is judged here
	// like that of every block of no case.
	actionRenewed = "account.renewed"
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

// userBlock is one accepted block of no case, a user block or an import of a revocation list, with the
// certificate registered for each of its signers: the one each signature must verify against (S2).
type userBlock struct {
	n          int64
	env        ledger.Envelope
	signed     time.Time  // the signed time
	registered [][32]byte // one for each signature, in order
}

// verify runs auth.CheckSignature on each signature of the block, at its saved_at, and the time rule on the
// signed time (ledger.CheckSignedTime). Save and Rebuild both use it. An error that wraps ledger.ErrClockSkew or
// auth.ErrNoCurrentList is given only when the signatures have passed their other checks.
func (b userBlock) verify(ctx context.Context, lists *auth.RevocationLists, roots *x509.CertPool) error {
	var noList error
	for i, sig := range b.env.Signatures {
		err := auth.CheckSignature(ctx, lists, sig, b.env.Content, roots, b.registered[i], b.env.SavedAt)
		if err == nil {
			continue
		}
		err = fmt.Errorf("%w: block %d: signature: %w", ErrRefused, b.n, err)
		if !errors.Is(err, auth.ErrNoCurrentList) {
			return err
		}
		noList = err
	}
	if late := ledger.CheckSignedTime(b.signed, b.env.SavedAt); late != nil {
		return fmt.Errorf("%w: block %d: %w", ErrRefused, b.n, late)
	}
	return noList
}

// Project builds the users from the blocks, in order, and refuses a block that
// breaks the rules, an import of a revocation list by the wrong persons among them. Blocks of other actions are
// ignored. It does not check
// hash links or the signatures themselves; Save does (auth.CheckSignature).
func Project(blocks []ledger.Block) ([]User, error) {
	p, err := project(blocks)
	return p.users, err
}

// projection is the result of project: the final users, every user block with
// the certificate registered for its actor, and the record each confirming
// block put in force, in block order.
type projection struct {
	users      []User
	checked    []userBlock
	history    []User
	proposals  []Proposal // not confirmed, oldest first
	acting     appointments
	installing bool // no block has ended installation
	other      bool // the blocks hold an action that is not a user action
}

// open reports whether the first users may still be made (D-9).
func (p projection) open() bool { return p.installing && !p.other }

// History is the record of every user after each confirming block, built by
// VerifiedHistory from signature-checked user blocks only.
type History struct {
	records []User // in block order; LastBlock is the confirming block
	acting  appointments
	checked []userBlock // for CheckAppointment; nil in a court package
}

func (p projection) asHistory() History {
	return History{records: p.history, acting: p.acting, checked: p.checked}
}

// At returns the record of user actor as of just before block n: the last
// record put in force by a block numbered below n. It is false when the user
// did not exist then.
func (h History) At(n int64, actor string) (User, bool) {
	for i := len(h.records) - 1; i >= 0; i-- {
		if r := h.records[i]; r.LastBlock < n && r.UserID == actor {
			return r, true
		}
	}
	return User{}, false
}

// VerifiedHistory applies the Project rules to the blocks and checks the
// signature of every user block with auth.CheckSignature, at its saved_at,
// against the certificate registered for its actor (S2). Blocks of other
// actions are ignored. blocks must be ALL ledger blocks: ledger.CheckChain runs first. A refusal wraps ErrRefused. It does not read the
// database.
func VerifiedHistory(ctx context.Context, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) (History, error) {
	p, err := verified(ctx, blocks, roots, lists)
	return p.asHistory(), err
}

// HistoryOf builds the history from blocks whose rules and signatures were checked when they were stored: the
// Auditor's own blocks of no case. It checks no chain and no signature.
func HistoryOf(blocks []ledger.Block) (History, error) {
	p, err := project(blocks)
	return p.asHistory(), err
}

// Registered is HistoryOf, and also returns for each user block its number and the certificate registered for its
// actor: the one its signature must verify against. blocks are the blocks of no case, checked when stored.
func Registered(blocks []ledger.Block) (History, map[int64][32]byte, error) {
	p, err := project(blocks)
	certs := make(map[int64][32]byte, len(p.checked))
	for _, b := range p.checked {
		// A block of two signers is judged signer by signer, from the history.
		if len(b.registered) == 1 {
			certs[b.n] = b.registered[0]
		}
	}
	return p.asHistory(), certs, err
}

// CheckNext judges the user block next against earlier, the blocks of no case before it, which were checked when
// they were stored: the rules of Project and the signature of next (SDS §3.6 checks 4 and 5). An error that
// wraps auth.ErrNoCurrentList or ledger.ErrClockSkew means that everything else passed.
func CheckNext(ctx context.Context, earlier []ledger.Block, next ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) error {
	_, err := judgeLast(ctx, append(slices.Clip(earlier), next), roots, lists)
	return err
}

// judgeLast runs project over blocks and checks the signature of the last of them, which must be a user block.
// Save and CheckNext use it.
func judgeLast(ctx context.Context, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) (projection, error) {
	p, err := project(blocks)
	if err != nil {
		return projection{}, err
	}
	n := blocks[len(blocks)-1].N
	e, err := ledger.ParseEnvelope(blocks[len(blocks)-1].Envelope)
	if err == nil {
		err = reserved(n, e.Content)
	}
	if err != nil {
		return projection{}, err
	}
	if len(p.checked) == 0 || p.checked[len(p.checked)-1].n != n {
		return projection{}, refuse(n, "not a user action")
	}
	return p, p.checked[len(p.checked)-1].verify(ctx, lists, roots)
}

// checkChain runs ledger.CheckChain over all blocks. A refusal wraps ErrRefused.
func checkChain(blocks []ledger.Block) error {
	if err := ledger.CheckChain(blocks); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return nil
}

// verified is project plus the signature check of every user block. blocks are saved ones, so the list each names
// decides (auth.ForSavedBlocks). Rebuild, FirstUsers and VerifiedHistory use it.
func verified(ctx context.Context, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) (projection, error) {
	if err := checkChain(blocks); err != nil {
		return projection{}, err
	}
	p, err := project(blocks)
	if err != nil {
		return projection{}, err
	}
	lists = lists.ForSavedBlocks()
	for _, b := range p.checked {
		if err := b.verify(ctx, lists, roots); err != nil {
			return projection{}, err
		}
	}
	return p, nil
}

// project is Project, and also returns every user block with the certificate
// registered for its actor and the history of confirmed records.
//
// Installation lasts from the start of the ledger until an active Super
// Admin, Lab Manager and Auditor all exist (D-9). Until then an actor is
// trusted only as far as an installation proposal names it, with its role and
// certificate. Each user_id may be named by one installation proposal only.
// Installation proposes only super_admin, lab_manager or auditor records, and
// ends only when every proposer and confirmer of its records is an active user (R1).
// A self-proposal skips the proposer role rule, for super_admin and
// lab_manager only (S1a). After installation, confirming any proposal needs
// its proposer to be active and still a valid proposer for the target (S1b, S8).
func project(blocks []ledger.Block) (projection, error) { return projectWith(blocks, nil) }

// projectWith is project, with one more block after blocks when draft is not nil: a content that nobody has
// signed yet. The rules judge it as if its actor had signed it.
func projectWith(blocks []ledger.Block, draft []byte) (projection, error) {
	stored := len(blocks)
	if draft != nil {
		n := int64(1)
		if stored > 0 {
			n = blocks[stored-1].N + 1
		}
		blocks = append(slices.Clip(blocks), ledger.Block{N: n})
	}
	var checked []userBlock
	var history []User
	byID := map[string]User{}
	proposals := map[string]*proposal{} // by the proposal's one-time ID
	named := map[string]User{}          // installation proposals, by user_id
	installing, other := true, false
	var order []string         // the IDs of the proposals, oldest first
	var installActors []string // proposer and confirmer of each record confirmed during installation
	var acting appointments
	for i, b := range blocks {
		unsigned := i == stored
		var e ledger.Envelope
		if unsigned {
			e.Content = draft
		} else {
			var err error
			if e, err = ledger.ParseEnvelope(b.Envelope); err != nil {
				return projection{}, fmt.Errorf("users: block %d: %w", b.N, err)
			}
		}
		var c struct {
			Action string          `json:"action"`
			Actor  string          `json:"actor"`
			Role   string          `json:"role"`
			ID     string          `json:"id"`
			Case   string          `json:"case"`
			Data   json.RawMessage `json:"data"`
			Time   time.Time       `json:"time"`
			For    string          `json:"for"`
		}
		if err := json.Unmarshal(e.Content, &c); err != nil {
			return projection{}, fmt.Errorf("users: block %d: content: %w", b.N, err)
		}
		// Only actions on a case are taken for another (FR-AUTH-06), so no block of no case says so.
		if c.For != "" && (c.Action == actionImported || c.Action == actionRenewed || c.Action == actionProposed || c.Action == actionConfirmed || c.Action == actionActing) {
			return projection{}, fmt.Errorf("%w: %w", auth.ErrSigner, refuse(b.N, "%s is not taken for another", c.Action))
		}
		var ofActing *actingProposal
		if c.Action == actionConfirmed {
			var d struct {
				Proposal string `json:"proposal"`
			}
			if json.Unmarshal(c.Data, &d) == nil {
				ofActing = acting.proposal(d.Proposal)
			}
		}
		if c.Action == actionActing || ofActing != nil {
			if installing {
				return projection{}, refuse(b.N, "an acting officer is appointed only after installation")
			}
			registered, err := actorCert(b.N, false, byID, nil, c.Actor, c.Role, User{}, false)
			if err != nil {
				return projection{}, err
			}
			var block *userBlock
			if !unsigned {
				signer, err := checkSigned(b.N, e, c.Actor, c.Case)
				if err != nil {
					return projection{}, err
				}
				if signer != registered {
					return projection{}, fmt.Errorf("%w: %w", auth.ErrSigner,
						refuse(b.N, "signed with a certificate that is not the one registered for %s", c.Actor))
				}
				block = &userBlock{n: b.N, env: e, signed: c.Time, registered: [][32]byte{registered}}
				checked = append(checked, *block)
			}
			if c.Action == actionActing {
				err = acting.propose(b.N, c.ID, c.Actor, auth.Role(c.Role), c.Time, c.Data, byID, block)
			} else {
				err = acting.confirm(b.N, ofActing, c.Actor, auth.Role(c.Role), c.Time, e.SavedAt, c.Data, byID, block)
			}
			if err != nil {
				return projection{}, err
			}
			continue
		}
		if c.Action == actionImported {
			if installing {
				return projection{}, refuse(b.N, "a revocation list is imported only after installation")
			}
			if err := parseImport(b.N, c.Data); err != nil {
				return projection{}, err
			}
			importer, ok := byID[c.Actor]
			if !ok || !importer.Active || importer.Role != auth.SuperAdmin || c.Role != string(auth.SuperAdmin) {
				return projection{}, fmt.Errorf("%w: %w", auth.ErrSigner, refuse(b.N, "%s is not an active Super Admin", c.Actor))
			}
			if !unsigned {
				certs, err := checkImportSigned(b.N, e, c.Case, importer, byID)
				if err != nil {
					return projection{}, err
				}
				checked = append(checked, userBlock{n: b.N, env: e, signed: c.Time, registered: certs})
			} else if c.Case != "" {
				return projection{}, refuse(b.N, "the import of a list belongs to no case")
			}
			continue
		}
		if c.Action == actionRenewed {
			if installing {
				return projection{}, refuse(b.N, "a password or authenticator is set again only after installation")
			}
			if err := parseRenewal(b.N, c.Data); err != nil {
				return projection{}, err
			}
			officer, ok := byID[c.Actor]
			if !ok || !officer.Active || c.Role != string(officer.Role) || c.Case != "" {
				return projection{}, fmt.Errorf("%w: %w", auth.ErrSigner, refuse(b.N, "%s is not an active %s", c.Actor, c.Role))
			}
			if !unsigned {
				signer, err := checkSigned(b.N, e, c.Actor, c.Case)
				if err != nil {
					return projection{}, err
				}
				if signer != officer.CertSHA256 {
					return projection{}, fmt.Errorf("%w: %w", auth.ErrSigner,
						refuse(b.N, "signed with a certificate that is not the one registered for %s", c.Actor))
				}
				checked = append(checked, userBlock{n: b.N, env: e, signed: c.Time, registered: [][32]byte{signer}})
			}
			continue
		}
		if c.Action != actionProposed && c.Action != actionConfirmed {
			other = true
			continue
		}
		var signer [32]byte
		var err error
		if !unsigned {
			if signer, err = checkSigned(b.N, e, c.Actor, c.Case); err != nil {
				return projection{}, err
			}
		}
		var rec User
		var confirmed confirmationData
		if c.Action == actionProposed {
			rec, err = parseProposal(b.N, c.Data)
		} else {
			confirmed, err = parseConfirmation(b.N, c.Data)
		}
		if err != nil {
			return projection{}, err
		}
		// A self-proposal is the only way the first two installation proposals
		// can exist, so it is the one place the proposer role rule is skipped.
		selfProposal := installing && c.Action == actionProposed && rec.UserID == c.Actor && string(rec.Role) == c.Role &&
			(rec.Role == auth.SuperAdmin || rec.Role == auth.LabManager)
		registered, err := actorCert(b.N, installing, byID, named, c.Actor, c.Role, rec, selfProposal)
		if err != nil {
			return projection{}, err
		}
		if !unsigned && signer != registered {
			return projection{}, fmt.Errorf("%w: %w", auth.ErrSigner,
				refuse(b.N, "signed with a certificate that is not the one registered for %s", c.Actor))
		}
		if !unsigned {
			checked = append(checked, userBlock{n: b.N, env: e, signed: c.Time, registered: [][32]byte{registered}})
		}
		role, _ := auth.ParseRole(c.Role) // c.Role is not empty; an unknown role fails the role rules below
		if c.Action == actionProposed {
			if rec.Reset != "" {
				if err := resetAllowed(b.N, installing, byID[rec.UserID], rec); err != nil {
					return projection{}, err
				}
			}
			if err := checkCertUnused(b.N, byID, named, installing, rec); err != nil {
				return projection{}, err
			}
			if installing && rec.Role != auth.SuperAdmin && rec.Role != auth.LabManager && rec.Role != auth.Auditor {
				return projection{}, refuse(b.N, "installation may propose only super_admin, lab_manager or auditor, not %s", rec.Role)
			}
			if _, dup := named[rec.UserID]; installing && dup {
				return projection{}, refuse(b.N, "installation already named %s", rec.UserID)
			}
			cur, exists := byID[rec.UserID]
			if !selfProposal && !proposerMayChange(role, cur, exists, rec) {
				return projection{}, refuse(b.N, "%s may not propose this change", c.Role)
			}
			if installing {
				named[rec.UserID] = rec
			}
			proposals[c.ID] = &proposal{proposer: c.Actor, rec: rec, version: cur.LastBlock}
			order = append(order, c.ID)
			continue
		}
		p, ok := proposals[confirmed.proposal]
		if !ok {
			return projection{}, refuse(b.N, "no such proposal")
		}
		if err := confirmed.matches(b.N, p.rec); err != nil {
			return projection{}, err
		}
		if p.confirmed {
			return projection{}, refuse(b.N, "proposal already confirmed")
		}
		cur := byID[p.rec.UserID] // zero value, LastBlock 0, when the user is new
		if cur.LastBlock != p.version {
			return projection{}, refuse(b.N, "proposal is stale: user %s changed after it", p.rec.UserID)
		}
		if c.Actor == p.proposer {
			return projection{}, refuse(b.N, "the proposer may not confirm")
		}
		if !installing {
			prop := byID[p.proposer]
			if !prop.Active || !proposerMayChange(prop.Role, cur, cur.LastBlock != 0, p.rec) {
				return projection{}, refuse(b.N, "proposer %s is no longer an active user who may propose this change", p.proposer)
			}
		}
		if !confirmerMayChange(role, cur, p.rec) {
			return projection{}, refuse(b.N, "%s may not confirm this change", c.Role)
		}
		p.confirmed = true
		p.rec.LastBlock = b.N // a record that was reset keeps saying so until the next change
		byID[p.rec.UserID] = p.rec
		history = append(history, p.rec)
		if installing {
			installActors = append(installActors, p.proposer, c.Actor)
			if rolesActive(byID) {
				for _, a := range installActors {
					if !byID[a].Active {
						return projection{}, refuse(b.N, "installation cannot end: %s took part but is not an active user", a)
					}
				}
				installing = false
			}
		}
	}
	out := make([]User, 0, len(byID))
	for _, u := range byID {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	var waiting []Proposal
	for _, id := range order {
		// A proposal made before the last change of its user can no longer be confirmed.
		if p := proposals[id]; !p.confirmed && p.version == byID[p.rec.UserID].LastBlock {
			waiting = append(waiting, Proposal{ID: id, Proposer: p.proposer, Record: p.rec})
		}
	}
	return projection{users: out, checked: checked, history: history, acting: acting,
		proposals: waiting, installing: installing, other: other}, nil
}

// rolesActive reports whether an active Super Admin, Lab Manager and Auditor all exist.
func rolesActive(byID map[string]User) bool {
	have := map[auth.Role]bool{}
	for _, u := range byID {
		if u.Active {
			have[u.Role] = true
		}
	}
	return have[auth.SuperAdmin] && have[auth.LabManager] && have[auth.Auditor]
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

// checkImportSigned holds the import of a revocation list to its form: no case, no session, and two DSC
// signatures, the Super Admin who is the actor first, then an active Lab Manager (FR-SIG-03). It returns the
// certificate registered for each.
func checkImportSigned(n int64, e ledger.Envelope, caseRef string, importer User, byID map[string]User) ([][32]byte, error) {
	wrong := func(format string, a ...any) ([][32]byte, error) {
		return nil, fmt.Errorf("%w: %w", auth.ErrSigner, refuse(n, format, a...))
	}
	if len(e.Signatures) != 2 || e.Session != 0 || caseRef != "" {
		return wrong("the import of a list carries two DSC signatures and no case")
	}
	if e.Signatures[0].By != importer.UserID {
		return wrong("the first signature is not the Super Admin's")
	}
	manager, ok := byID[e.Signatures[1].By]
	if !ok || !manager.Active || manager.Role != auth.LabManager {
		return wrong("the second signature is not of an active Lab Manager")
	}
	out := [][32]byte{importer.CertSHA256, manager.CertSHA256}
	for i, sig := range e.Signatures {
		if len(sig.Certs) == 0 {
			return wrong("a signature carries no certificate")
		}
		der, err := base64.StdEncoding.DecodeString(sig.Certs[0])
		if err != nil || sha256.Sum256(der) != out[i] {
			return wrong("signed with a certificate that is not the one registered for %s", sig.By)
		}
	}
	return out, nil
}

// parseImport holds the data of an import to its form. A list need not have a number.
func parseImport(n int64, data json.RawMessage) error {
	keys := []string{"alg", "sha256", "issuer", "this_update", "next_update"}
	var given map[string]json.RawMessage
	if json.Unmarshal(data, &given) == nil && given["number"] != nil {
		keys = append(keys, "number")
	}
	m, err := dataFields(n, data, keys...)
	if err != nil {
		return err
	}
	v := map[string]string{}
	for name, raw := range m {
		if v[name], err = text(n, raw, name); err != nil {
			return err
		}
	}
	hash, err := hex.DecodeString(v["sha256"])
	if v["alg"] != ledger.Alg || err != nil || len(hash) != sha256.Size || hex.EncodeToString(hash) != v["sha256"] {
		return refuse(n, "the list must be named by its SHA-256 in lowercase hex")
	}
	if text, has := v["number"]; has {
		if number, ok := new(big.Int).SetString(text, 10); !ok || number.String() != text || number.Sign() < 0 {
			return refuse(n, "number must be decimal text")
		}
	}
	for _, name := range []string{"this_update", "next_update"} {
		if _, err := time.Parse(time.RFC3339, v[name]); err != nil {
			return refuse(n, "%s must be a time", name)
		}
	}
	return nil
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
		return [32]byte{}, fmt.Errorf("%w: %w", auth.ErrSigner, refuse(n, "actor %s is not a named or active user with role %s", actor, role))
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

// resetAllowed holds a reset of sign-in (FR-ADM-04, ADR-042) to the record in force: it replaces a password or an
// authenticator and changes nothing else of an active account. Who may propose and confirm it is as for any change
// of that account, so neither of the two is the person concerned.
func resetAllowed(n int64, installing bool, cur, rec User) error {
	switch {
	case installing:
		return refuse(n, "a password or authenticator is reset only after installation")
	case cur.LastBlock == 0 || !cur.Active:
		return refuse(n, "only an active user's password or authenticator can be reset")
	case rec.Name != cur.Name || rec.Role != cur.Role || rec.CertSHA256 != cur.CertSHA256 || !rec.Active:
		return refuse(n, "a reset changes nothing else of the record")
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

// maxReason is the longest reason of a reset, in characters.
const maxReason = 500

// resetKeys adds the two fields of a reset to keys when data holds either.
func resetKeys(data map[string]json.RawMessage, keys []string) []string {
	if data["reset"] != nil || data["reason"] != nil {
		keys = append(keys, "reset", "reason")
	}
	return keys
}

func parseProposal(n int64, data json.RawMessage) (User, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return User{}, refuse(n, "data must be an object")
	}
	m, err := dataFields(n, data, resetKeys(probe, []string{"user_id", "name", "role", "cert_sha256", "active"})...)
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
	if _, reset := m["reset"]; !reset {
		return u, nil
	}
	if u.Reset, err = text(n, m["reset"], "reset"); err != nil {
		return User{}, err
	}
	if u.Reset != "password" && u.Reset != "authenticator" && u.Reset != "both" {
		return User{}, refuse(n, "reset must be password, authenticator or both")
	}
	if u.Reason, err = text(n, m["reason"], "reason"); err != nil {
		return User{}, err
	}
	if utf8.RuneCountInString(u.Reason) > maxReason {
		return User{}, refuse(n, "the reason has at most %d characters", maxReason)
	}
	return u, nil
}

// confirmationData is the data of a confirmation. shown repeats what is proposed, so that the officer who signs
// sees it (D-46); it is nil when the data names the proposal alone.
type confirmationData struct {
	proposal string
	shown    map[string]json.RawMessage
}

// parseConfirmation takes the proposal alone, or with name, role and cert_sha256, or with those and active; of a
// reset also reset and reason.
func parseConfirmation(n int64, data json.RawMessage) (confirmationData, error) {
	var out confirmationData
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return out, refuse(n, "data must be an object")
	}
	keys := []string{"proposal"}
	if len(m) > 1 {
		keys = append(keys, "name", "role", "cert_sha256")
		// Confirmations saved before M2 audit S9 name no user ID, and some no activity.
		for _, k := range []string{"active", "user_id"} {
			if _, ok := m[k]; ok {
				keys = append(keys, k)
			}
		}
		keys = resetKeys(m, keys)
	}
	m, err := dataFields(n, data, keys...)
	if err != nil {
		return out, err
	}
	if out.proposal, err = text(n, m["proposal"], "proposal"); err != nil {
		return out, err
	}
	if len(keys) > 1 {
		out.shown = m
	}
	return out, nil
}

// matches refuses a confirmation that shows anything else than the proposal holds.
func (c confirmationData) matches(n int64, rec User) error {
	if c.shown == nil {
		return nil
	}
	for name, want := range map[string]string{"name": rec.Name, "role": string(rec.Role),
		"cert_sha256": hex.EncodeToString(rec.CertSHA256[:])} {
		got, err := text(n, c.shown[name], name)
		if err != nil {
			return err
		}
		if got != want {
			return refuse(n, "%s differs from the proposal", name)
		}
	}
	if raw, ok := c.shown["active"]; ok && string(raw) != strconv.FormatBool(rec.Active) {
		return refuse(n, "active differs from the proposal")
	}
	for name, want := range map[string]string{"reset": rec.Reset, "reason": rec.Reason, "user_id": rec.UserID} {
		raw, ok := c.shown[name]
		if !ok && (want == "" || name == "user_id") {
			continue
		}
		if got, err := text(n, raw, name); err != nil || got != want {
			return refuse(n, "%s differs from the proposal", name)
		}
	}
	return nil
}

// PendingChange is a proposal that still waits for its confirmation, and the role that may confirm it. For an
// appointment Acting is set, Ends is the appointment it ends early, if it does, and Record is the acting officer's.
type PendingChange struct {
	Proposal
	Confirmer auth.Role
	Acting    *Appointment
	Ends      string
}

// Data is what the confirmation of an appointment shows.
func (p PendingChange) Data() map[string]any {
	d := p.Acting.Data()
	if p.Ends != "" {
		d["ends"] = p.Ends
	}
	return d
}

// Pending returns the proposals that wait: those of users, oldest first, then those of appointments, oldest first.
// blocks are the blocks of no case, checked when stored. An appointment whose end has passed is still listed: the
// caller has the clock.
func Pending(blocks []ledger.Block) ([]PendingChange, error) {
	p, err := project(blocks)
	if err != nil {
		return nil, err
	}
	current := map[string]User{}
	for _, u := range p.users {
		current[u.UserID] = u
	}
	var out []PendingChange
	for _, w := range p.proposals {
		for _, role := range auth.Roles() {
			if confirmerMayChange(role, current[w.Record.UserID], w.Record) {
				out = append(out, PendingChange{Proposal: w, Confirmer: role})
			}
		}
	}
	for _, w := range p.acting.waiting(current) {
		for _, role := range auth.Roles() {
			if confirms(role, w.rec.Role) {
				c := PendingChange{Proposal: Proposal{ID: w.id, Proposer: w.proposer, Record: current[w.rec.UserID]},
					Confirmer: role, Acting: &w.rec}
				if w.ends != nil {
					c.Ends = w.ends.Proposal
				}
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// parseRenewal refuses data of account.renewed that is not exactly the one factor set.
func parseRenewal(n int64, data json.RawMessage) error {
	var d map[string]string
	if err := json.Unmarshal(data, &d); err != nil || len(d) != 1 || d["factor"] != "password" && d["factor"] != "authenticator" {
		return refuse(n, "the data must hold the factor, password or authenticator, and nothing else")
	}
	return nil
}
