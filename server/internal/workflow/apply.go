package workflow

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// Apply saves one action as one block (FR-WF-01, FR-WF-09). Under the ledger lock it reads
// the blocks of the case, works out the state and refuses the action unless Next allows it,
// so two actions that race cannot both pass. A DSC action carries exactly one signature,
// checked against the actor's registered certificate; a session action carries a sign-in
// session number and no signature (ADR-014). case.registered is written by cases.Register, and secret.revealed
// by RevealSecret.
// The checks are those of checkBlock. What each of also writes commits with the block.
func Apply(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists, also ...ledger.CheckFunc) (ledger.Block, error) {
	if err := precheck(s); err != nil {
		return ledger.Block{}, err
	}
	return ledger.AppendChecked(ctx, conn, s, savedAt, ledger.Then(blockCheck(roots, lists), also...))
}

// precheck refuses a block of an action Apply does not write, or of the wrong kind, before the lock: the ledger
// itself refuses a block with neither signature nor session.
func precheck(s ledger.Signed) error {
	pre, err := cases.ReadContent(s.Content)
	if err != nil {
		return err
	}
	if pre.Action == actionRegistered {
		return fmt.Errorf("%w: %q is written by cases.Register", ErrUnknownAction, pre.Action)
	}
	if err := precheckKind(pre.Action, s); err != nil {
		return err
	}
	if pre.Action == actionRevealed { // a block saved here would record a reveal that showed nothing
		return fmt.Errorf("%w: %q is written by RevealSecret", ErrUnknownAction, pre.Action)
	}
	return nil
}

// precheckKind is checkKind for a block that is not yet saved.
func precheckKind(action string, s ledger.Signed) error {
	kind, err := KindOf(action)
	if err != nil {
		return err
	}
	if err := checkKind(action, kind, s); err != nil {
		return fmt.Errorf("%w: %s", err, action)
	}
	return nil
}

// blockCheck is the check of one block under the ledger lock, the same for Apply, ApplyAll and RevealSecret.
func blockCheck(roots *x509.CertPool, lists *auth.RevocationLists) ledger.CheckFunc {
	return func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
		e, err := ledger.ParseEnvelope(next.Envelope)
		if err != nil {
			return fmt.Errorf("workflow: %w", err)
		}
		c, err := cases.ReadContent(e.Content)
		if err != nil {
			return err
		}
		if c.Case == "" {
			return fmt.Errorf("workflow: %s names no case", c.Action)
		}
		blocks, err := ledger.CaseBlocks(ctx, tx, c.Case)
		if err != nil {
			return err
		}
		cur, prior, err := readCase(blocks)
		if err != nil {
			return err
		}
		who, relied := recordingUsers(liveUsers(tx))
		after, err := checkBlock(ctx, dataRules(fileStore{tx: tx}), c, e, cur, prior, who, liveActing(tx, roots, lists.In(tx)), roots, lists.In(tx))
		if err != nil {
			return err
		}
		// Not in checkBlock: Rebuild and the Auditor have no table of sessions.
		if e.Session != 0 {
			if err := auth.CheckSignIn(ctx, tx, e.Session, c.Actor, e.SavedAt); err != nil {
				return fmt.Errorf("workflow: %w", err)
			}
		}
		// Last before the write: what is refused for another reason is refused with that reason.
		if err := compareRows(ctx, tx, c.Case, blocks, relied(), next.N); err != nil {
			return err
		}
		return writeDecision(ctx, tx, c, e.SavedAt, next.N, prior, after)
	}
}

// fileStore tells whether the files a block names are stored. The Auditor has no file store (SDS §3.6), so its
// fileStore is empty and that one check is not made; the nightly file check does it there.
type fileStore struct {
	tx *sql.Tx
	// named, when set, is told which files the action names and may refuse them before they are looked up.
	named func([]cases.Document) error
}

func (f fileStore) check(ctx context.Context, docs []cases.Document) error {
	if f.tx == nil {
		return nil
	}
	if f.named != nil {
		if err := f.named(docs); err != nil {
			return err
		}
	}
	return cases.CheckStored(ctx, f.tx, docs)
}

func (f fileStore) checkData(ctx context.Context, d cases.Data) error {
	if f.tx == nil {
		return nil
	}
	if f.named != nil {
		if err := f.named(d.Files()); err != nil {
			return err
		}
	}
	return d.CheckStored(ctx, f.tx)
}

// contentCheck judges the data of an action and which officer of the case takes it.
type contentCheck func(ctx context.Context, c cases.Content, savedAt time.Time, cur State, prior *cases.Log, who userLookup) error

// dataRules is checkContent with the files of the server that checks.
func dataRules(files fileStore) contentCheck {
	return func(ctx context.Context, c cases.Content, savedAt time.Time, cur State, prior *cases.Log, who userLookup) error {
		return checkContent(ctx, files, c, savedAt, cur, prior, who)
	}
}

// checkBlock is the one set of checks of a case action, for a new block (Apply, ApplyAll) and for a stored one
// (Rebuild, CheckReceived, CheckPackage). cur and prior are the state and the blocks of the case before it, and who and acting tell the users
// and the acting appointments as of the block. In order: the state (Next), the kind and number of signatures, the actor and his role, the data and the
// officer (checkContent, which also refuses an action that is not built), the signed time, the signatures.
// It returns the state after the block. An error that wraps ledger.ErrClockSkew or auth.ErrNoCurrentList is
// given only after every other check has passed.
func checkBlock(ctx context.Context, content contentCheck, c cases.Content, e ledger.Envelope, cur State, prior *cases.Log,
	who userLookup, acting actingLookup, roots *x509.CertPool, lists *auth.RevocationLists) (State, error) {
	a, err := actionOf(c)
	if err != nil {
		return State{}, err
	}
	after, err := Next(cur, a)
	if err != nil {
		return State{}, err
	}
	kind := rules[c.Action].kind
	if err := checkKind(c.Action, kind, ledger.Signed{Content: e.Content, Signatures: e.Signatures, Session: e.Session}); err != nil {
		return State{}, fmt.Errorf("%w: %s", err, c.Action)
	}
	// case.io_changed always has two signatures (the Lab Manager and the new IO), so a wrong number is refused
	// before who signs is looked at. For the other actions of several signers the data says how many.
	if c.Action == actionIOChanged && len(e.Signatures) != 2 {
		return State{}, fmt.Errorf("%w: %s has %d signatures", ErrWrongKind, c.Action, len(e.Signatures))
	}
	u, err := who(ctx, c.Actor)
	if err != nil {
		return State{}, err
	}
	if c.For != "" {
		if err := checkActing(ctx, c, u, e.SavedAt, prior, who, acting); err != nil {
			return State{}, err
		}
	} else if !u.active || string(u.role) != c.Role {
		return State{}, fmt.Errorf("%w: %w: %s is not an active %s", cases.ErrRefused, auth.ErrSigner, c.Actor, c.Role)
	}
	if err := CheckRole(c.Action, auth.Role(c.Role)); err != nil {
		return State{}, err
	}
	if err := content(ctx, c, e.SavedAt, cur, prior, who); err != nil {
		return State{}, err
	}
	if err := checkOfficeCorrection(ctx, c, e.SavedAt, prior, acting); err != nil {
		return State{}, err
	}
	// late is kept until the signatures are checked: the Auditor keeps a block that fails only in this way.
	late := checkSignedTime(c.Time, e.SavedAt, prior)
	if late != nil && !errors.Is(late, ledger.ErrClockSkew) {
		return State{}, late
	}
	if kind == DSC {
		if err := checkSignatures(ctx, lists, c, prior, e, roots, who); err != nil {
			err = fmt.Errorf("%w: %w", cases.ErrRefused, err)
			if !errors.Is(err, auth.ErrNoCurrentList) {
				return State{}, err
			}
			late = err
		}
	}
	if late != nil {
		return State{}, late
	}
	return after, nil
}

// checkSignedTime refuses an action signed before the last block of its case was saved, or too far from its own
// saving (ledger.CheckSignedTime), so that a signature held back cannot be used later (SDS §3.6).
// Only the second refusal wraps ledger.ErrClockSkew.
func checkSignedTime(signed, savedAt time.Time, prior *cases.Log) error {
	if err := checkAfterCase(signed, prior); err != nil {
		return err
	}
	if err := ledger.CheckSignedTime(signed, savedAt); err != nil {
		return fmt.Errorf("%w: %w", ErrStale, err)
	}
	return nil
}

// checkAfterCase refuses an action signed before the last block of its case was saved.
func checkAfterCase(signed time.Time, prior *cases.Log) error {
	if n := len(prior.Blocks); n > 0 && signed.Before(prior.Blocks[n-1].Envelope.SavedAt) {
		return fmt.Errorf("%w: signed %s, before the last block of the case", ErrStale, signed)
	}
	return nil
}

// user is what the checks need to know of a user at the moment of a block.
type user struct {
	role   auth.Role
	cert   [32]byte // fingerprint of the registered certificate
	active bool
}

// userLookup tells a user as of the block being checked. A user who is not active has active false.
type userLookup func(ctx context.Context, id string) (user, error)

// liveUsers looks a user up in the users table.
func liveUsers(tx *sql.Tx) userLookup {
	return func(ctx context.Context, id string) (user, error) {
		role, cert, err := users.ActiveCert(ctx, tx, id)
		if errors.Is(err, users.ErrNotActive) {
			return user{}, nil
		}
		return user{role: role, cert: cert, active: err == nil}, err
	}
}

// checkKind refuses a DSC action without a signature or with a session number, and a session action with a
// signature or without a session number. Only an action of several signers may carry more than one signature; how
// many it must carry is known from its data, and the hold and the state of the case are refused before anything
// else, so checkSignatures counts them.
func checkKind(action string, k Kind, s ledger.Signed) error {
	ok := s.Session == 0 && (len(s.Signatures) == 1 || (rules[action].several && len(s.Signatures) > 1))
	if k == Session {
		ok = len(s.Signatures) == 0 && s.Session > 0
	}
	if !ok {
		return ErrWrongKind
	}
	return nil
}

// signersOf lists who must sign a DSC block of c, in order: the actor; for case.io_changed also the new IO; for
// item.reassigned after a receipt also the present analyst (unless absent) and the new one; for record.corrected
// also the Lab Manager it names. c has passed checkContent, so its data is valid. prior are the blocks of the case before this one.
func signersOf(c cases.Content, prior *cases.Log) ([]string, error) {
	switch c.Action {
	case actionIOChanged:
		_, newIO, err := parseIOChange(c.Data)
		return []string{c.Actor, newIO}, err
	case actionErasure:
		o, err := parseErasure(c.Data)
		return []string{c.Actor, o.TeamLead}, err
	case actionReassigned:
		return reassignSigners(c, prior)
	case actionCorrected:
		return correctionSigners(c)
	}
	return []string{c.Actor}, nil
}

// checkSignatures checks the signatures of a DSC block, over the same content bytes: there is one for each signer,
// each is by the signer signersOf names for its place, and it verifies against that signer's registered
// certificate, as who tells it, at the time of saving. An error that wraps auth.ErrNoCurrentList is given after
// every signature has passed its other checks.
func checkSignatures(ctx context.Context, lists *auth.RevocationLists, c cases.Content, prior *cases.Log, e ledger.Envelope,
	roots *x509.CertPool, who userLookup) error {
	signers, err := signersOf(c, prior)
	if err != nil {
		return err
	}
	if len(e.Signatures) != len(signers) {
		return fmt.Errorf("%w: %s has %d signatures", ErrWrongKind, c.Action, len(e.Signatures))
	}
	var notCurrent error
	for i, sig := range e.Signatures {
		if sig.By != signers[i] {
			if i == 0 {
				return fmt.Errorf("%w: workflow: signature is by %q, not the actor %q", auth.ErrSigner, sig.By, signers[i])
			}
			return fmt.Errorf("%w: %w: signature %d is by %q, not %q", auth.ErrSigner, ErrInvalid, i+1, sig.By, signers[i])
		}
		u, err := who(ctx, sig.By)
		if err != nil {
			return fmt.Errorf("workflow: signature: %w", err)
		}
		if !u.active {
			return fmt.Errorf("%w: workflow: signature: %s is not an active user", auth.ErrSigner, sig.By)
		}
		if err := auth.CheckSignature(ctx, lists, sig, e.Content, roots, u.cert, e.SavedAt); err != nil {
			err = fmt.Errorf("workflow: signature: %w", err)
			if !errors.Is(err, auth.ErrNoCurrentList) {
				return err
			}
			notCurrent = err
		}
	}
	return notCurrent
}
