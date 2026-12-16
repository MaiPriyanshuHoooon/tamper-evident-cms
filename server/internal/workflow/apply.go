package workflow

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// Apply saves one action as one block (FR-WF-01, FR-WF-09). Under the ledger lock it reads
// the blocks of the case, works out the state and refuses the action unless Next allows it,
// so two actions that race cannot both pass. A DSC action carries exactly one signature,
// checked against the actor's registered certificate; a session action carries a sign-in
// session number and no signature (ADR-014). case.registered is written by cases.Register.
// The role of the actor must be one SDS 10.3 names for the action (CheckRole), and the data of a
// decision must be valid (checkContent). The checks run in that order, then the signature.
func Apply(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) (ledger.Block, error) {
	kind, err := precheck(s)
	if err != nil {
		return ledger.Block{}, err
	}
	return ledger.AppendChecked(ctx, conn, s, savedAt, blockCheck(kind, savedAt, roots, lists))
}

// precheck reads the action of s and returns its kind, refusing a block of the wrong kind.
// The kind is checked before the lock: the ledger itself refuses a block with neither signature nor session.
func precheck(s ledger.Signed) (Kind, error) {
	pre, err := parseContent(s.Content)
	if err != nil {
		return 0, err
	}
	if pre.Action == actionRegistered {
		return 0, fmt.Errorf("%w: %q is written by cases.Register", ErrUnknownAction, pre.Action)
	}
	kind, err := KindOf(pre.Action)
	if err != nil {
		return 0, err
	}
	if err := checkKind(pre.Action, kind, s); err != nil {
		return 0, fmt.Errorf("%w: %s", err, pre.Action)
	}
	return kind, nil
}

// blockCheck is the check of one block under the ledger lock, the same for Apply and ApplyAll.
func blockCheck(kind Kind, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) ledger.CheckFunc {
	return func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
		e, err := ledger.ParseEnvelope(next.Envelope)
		if err != nil {
			return fmt.Errorf("workflow: %w", err)
		}
		c, err := parseContent(e.Content)
		if err != nil {
			return err
		}
		if c.Case == "" {
			return fmt.Errorf("workflow: %s names no case", c.Action)
		}
		a, err := c.action()
		if err != nil {
			return err
		}
		blocks, err := ledger.CaseBlocks(ctx, tx, c.Case)
		if err != nil {
			return err
		}
		cur, err := StateOf(blocks)
		if err != nil {
			return err
		}
		after, err := Next(cur, a)
		if err != nil {
			return err
		}
		if kind == DSC {
			if err := checkSignerCount(c.Action, len(e.Signatures)); err != nil {
				return err
			}
		}
		role, cert, err := users.ActiveCert(ctx, tx, c.Actor)
		if errors.Is(err, users.ErrNotActive) {
			return fmt.Errorf("workflow: %s is not an active user", c.Actor)
		}
		if err != nil {
			return err
		}
		if string(role) != c.Role {
			return fmt.Errorf("workflow: %s is a %s, not a %s", c.Actor, role, c.Role)
		}
		if err := CheckRole(c.Action, role); err != nil {
			return err
		}
		if err := checkContent(ctx, tx, c, cur, blocks, liveRoles(tx)); err != nil {
			return err
		}
		if kind == Session {
			return nil
		}
		certOf := func(id string) ([32]byte, error) {
			if id == c.Actor {
				return cert, nil
			}
			_, cert, err := users.ActiveCert(ctx, tx, id)
			return cert, err
		}
		if err := checkSignatures(ctx, lists, c, e, roots, savedAt, certOf); err != nil {
			return err
		}
		return writeDecision(ctx, tx, c, next.N, after)
	}
}

// liveRoles looks a user up in the users table: the role, and false when the user is not active.
func liveRoles(tx *sql.Tx) roleLookup {
	return func(ctx context.Context, id string) (auth.Role, bool, error) {
		role, _, err := users.ActiveCert(ctx, tx, id)
		if errors.Is(err, users.ErrNotActive) {
			return "", false, nil
		}
		return role, err == nil, err
	}
}

// checkKind refuses a DSC action without the number of signatures its rule wants or with a session number, and a
// session action with a signature or without a session number. An action with more than one signer (case.io_changed)
// is only refused here when it has no signature at all: the hold and the state of the case are refused before
// anything else, so the exact count is checked after the state, by checkSignerCount.
func checkKind(action string, k Kind, s ledger.Signed) error {
	want := max(rules[action].signers, 1)
	ok := s.Session == 0 && (len(s.Signatures) == want || (want > 1 && len(s.Signatures) > 0))
	if k == Session {
		ok = len(s.Signatures) == 0 && s.Session > 0
	}
	if !ok {
		return ErrWrongKind
	}
	return nil
}

// checkSignerCount refuses a DSC block of the action with a number of signatures other than its rule wants.
func checkSignerCount(action string, n int) error {
	if n != max(rules[action].signers, 1) {
		return fmt.Errorf("%w: %s has %d signatures", ErrWrongKind, action, n)
	}
	return nil
}

// signersOf lists who must sign a DSC block of c, in order: the actor, and for case.io_changed the new IO.
// c has passed checkContent, so the data of case.io_changed is valid.
func signersOf(c content) ([]string, error) {
	if c.Action != actionIOChanged {
		return []string{c.Actor}, nil
	}
	_, newIO, err := parseIOChange(c.Data)
	return []string{c.Actor, newIO}, err
}

// checkSignatures checks the signatures of a DSC block, over the same content bytes: each is by the signer
// signersOf names for its place and verifies against that signer's registered certificate, certOf, at savedAt.
// Apply (with the users table) and Rebuild (with the users as at the block) both call it.
func checkSignatures(ctx context.Context, lists *auth.RevocationLists, c content, e ledger.Envelope, roots *x509.CertPool,
	savedAt time.Time, certOf func(id string) ([32]byte, error)) error {
	signers, err := signersOf(c)
	if err != nil {
		return err
	}
	for i, sig := range e.Signatures {
		if sig.By != signers[i] {
			if i == 0 {
				return fmt.Errorf("workflow: signature is by %q, not the actor %q", sig.By, signers[i])
			}
			return fmt.Errorf("%w: signature %d is by %q, not %q", ErrInvalid, i+1, sig.By, signers[i])
		}
		cert, err := certOf(sig.By)
		if err != nil {
			return fmt.Errorf("workflow: signature: %w", err)
		}
		if err := auth.CheckSignature(ctx, lists, sig, e.Content, roots, cert, savedAt); err != nil {
			return fmt.Errorf("workflow: signature: %w", err)
		}
	}
	return nil
}
