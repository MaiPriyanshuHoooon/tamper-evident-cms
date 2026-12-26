package workflow

// The checks of the blocks of a court package, for the offline verifier (FR-VER-01).

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// signedOnly leaves the data of an action unjudged: it may name officers and files that a court package does not
// hold. The Auditor judged it when it received the block.
func signedOnly(context.Context, cases.Content, time.Time, State, *cases.Log, userLookup) error {
	return nil
}

// checkSession judges a session block by what a court package holds: the order, the kind, the role the block
// states and the signed time. Who the officer was is not judged: the block carries no signature and the package
// holds no user block for it; the Auditor judged it when it received the block, and its receipt says so.
func checkSession(s State, b cases.Block, prior *cases.Log) (State, error) {
	c, e := b.Content, b.Envelope
	a, err := actionOf(c)
	if err != nil {
		return State{}, err
	}
	after, err := Next(s, a)
	if err != nil {
		return State{}, err
	}
	if err := precheckKind(c.Action, ledger.Signed{Content: e.Content, Session: e.Session}); err != nil {
		return State{}, err
	}
	if err := CheckRole(c.Action, auth.Role(c.Role)); err != nil {
		return State{}, err
	}
	return after, checkSignedTime(c.Time, e.SavedAt, prior)
}

// CheckPackage is CheckPackageKeys for an Auditor server whose key was never changed.
func CheckPackage(ctx context.Context, blocks []ledger.Block, h users.History, roots *x509.CertPool,
	lists *auth.RevocationLists, auditorKey *ecdsa.PublicKey, fault func(b ledger.Block, err error)) {
	keys, _ := ledger.KeysFrom(auditorKey, nil, false) // with no change there is nothing to follow, and no error
	CheckPackageKeys(ctx, blocks, h, roots, lists, keys, fault)
}

// CheckPackageKeys judges the blocks of one case as a court package holds them, in case order, and calls fault for
// each that fails. The checks are those of the server, by the same code: the order of the actions, the role,
// the signed time, and every signature with its signer, registered certificate, chain to roots and revocation
// lists (a session block as checkSession says); a hold.placed or hold.ended block must be signed with the key that
// keys gives for it. The data of an action is not judged again
// (signedOnly). h gives the users who signed. An error that wraps ledger.ErrClockSkew or auth.ErrNoCurrentList
// means that everything else passed, as at the Auditor, which marks such a block late.
func CheckPackageKeys(ctx context.Context, blocks []ledger.Block, h users.History, roots *x509.CertPool,
	lists *auth.RevocationLists, keys ledger.Keys, fault func(b ledger.Block, err error)) {
	var s State
	prior := &cases.Log{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			fault(raw, err)
			continue
		}
		c, e := b.Content, b.Envelope
		after, held := holdStep(s, c, e)
		if held {
			err = checkHold(ctx, c.Action, c.Actor, e, h, b.N, roots, lists)
			if err == nil && serverSigned(c.Action) &&
				(len(e.Signatures) != 1 || !keys.SignedBy(e.Content, e.Signatures[0], b.N)) {
				err = fmt.Errorf("%w: the signature of %s is not the Auditor's", auth.ErrSigner, c.Action)
			}
		} else if e.Session != 0 {
			after, err = checkSession(s, b, prior)
		} else {
			after, err = checkStored(ctx, signedOnly, b, s, prior, h, roots, lists)
		}
		if err != nil {
			fault(raw, err)
			// Follow the state as far as the action allows, so that the next blocks are judged.
			if after, _, err = advance(s, b); err != nil {
				after = s
			}
		}
		s = after
		prior.Add(b)
	}
}

// CheckKeyChange checks the block of a change of the Auditor's key (ADR-049) as it is checked when stored: signed
// by an Auditor and then the Lab Manager, two persons, with certificates that were good then.
func CheckKeyChange(ctx context.Context, b ledger.Block, h users.History, roots *x509.CertPool, lists *auth.RevocationLists) error {
	return checkWholeHold(ctx, b, h, roots, lists)
}
