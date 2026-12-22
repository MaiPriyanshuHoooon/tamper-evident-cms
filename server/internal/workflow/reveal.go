package workflow

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

// ErrNotRevealed means the secret.revealed block is saved and stays, but the secret could not be read or
// decrypted, so nothing was shown.
var ErrNotRevealed = errors.New("workflow: the reveal is recorded, but the lock secret could not be shown")

// RevealSecret is the one way to a lock PIN, password or pattern (FR-ITEM-05, SDS 9). s is a secret.revealed
// block for one item, signed by the item's analyst. The block is saved first, after the checks of every workflow
// action and the check that a secret is stored; a refusal gives no block and no secret. Only after the commit is
// the secret decrypted. If that fails, the saved block is returned with an error that wraps ErrNotRevealed.
// The caller shows the secret once and should zero it.
func RevealSecret(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool,
	lists *auth.RevocationLists, key secrets.Key, also ...ledger.CheckFunc) ([]byte, ledger.Block, error) {
	c, err := cases.ReadContent(s.Content)
	if err != nil {
		return nil, ledger.Block{}, err
	}
	if c.Action != actionRevealed {
		return nil, ledger.Block{}, fmt.Errorf("%w: RevealSecret writes only %s, not %q", ErrUnknownAction, actionRevealed, c.Action)
	}
	if err := precheckKind(c.Action, s); err != nil {
		return nil, ledger.Block{}, err
	}
	var mark string
	check := blockCheck(roots, lists)
	b, err := ledger.AppendChecked(ctx, conn, s, savedAt, ledger.Then(func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
		if err := check(ctx, tx, next); err != nil {
			return err
		}
		// check has passed, so the data names one item.
		var err error
		if mark, err = parseReveal(c); err != nil {
			return err
		}
		stored, err := secrets.Stored(ctx, tx, c.Case, mark)
		if err == nil && !stored {
			err = fmt.Errorf("%w: no lock secret is stored for item %q", ErrInvalid, mark)
		}
		return err
	}, also...))
	if err != nil {
		return nil, ledger.Block{}, err
	}
	secret, err := secrets.Reveal(ctx, conn, key, c.Case, mark, c.Actor, auth.Role(c.Role))
	if err != nil {
		return nil, b, fmt.Errorf("%w: %w", ErrNotRevealed, err)
	}
	return secret, b, nil
}

// parseReveal reads the data of secret.revealed: exactly {"items": [mark]}, one item and never a value.
func parseReveal(c cases.Content) (mark string, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(c.Data) {
		return "", fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(c.Data, "data", []string{"items"}, nil)
	if err != nil {
		return "", err
	}
	marks, err := parseMarks(m["items"])
	if err != nil {
		return "", err
	}
	if len(marks) != 1 {
		return "", fmt.Errorf("%w: a reveal is of one item", ErrInvalid)
	}
	return marks[0], nil
}

// checkReveal refuses secret.revealed unless the actor is the analyst of its one item and the latest registration
// says that a secret is held for it. It needs only the blocks: whether the secret is stored is RevealSecret's
// check, so that Rebuild judges the block from the ledger alone.
func checkReveal(c cases.Content, prior *cases.Log) error {
	mark, err := parseReveal(c)
	if err != nil {
		return err
	}
	if err := checkAnalyst(c.Actor, []string{mark}, prior); err != nil {
		return err
	}
	reg, err := registeredItems(prior)
	if err != nil {
		return err
	}
	if !reg[mark].lockHeld {
		return fmt.Errorf("%w: item %q holds no lock secret", ErrInvalid, mark)
	}
	return nil
}
