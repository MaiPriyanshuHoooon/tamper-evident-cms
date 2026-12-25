package workflow

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Check judges an action that nobody has signed yet (SDS §3.3, prepare): everything that saving it checks except
// the signatures and the time rule of ledger.CheckSignedTime. It returns who must sign it, in order; nil for a session action. It writes
// nothing: the saving checks all of it again under the ledger lock. case.registered is not judged here.
// named is told which stored files the action names, and may refuse them.
func Check(ctx context.Context, tx *sql.Tx, raw []byte, named func([]cases.Document) error) ([]string, error) {
	c, err := cases.ReadContent(raw)
	if err != nil {
		return nil, err
	}
	blocks, err := ledger.CaseBlocks(ctx, tx, c.Case)
	if err != nil {
		return nil, err
	}
	cur, prior, err := readCase(blocks)
	if err != nil {
		return nil, err
	}
	a, err := actionOf(c)
	if err != nil {
		// The action names no items in the form the state machine reads: the data is wrong.
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if _, err := Next(cur, a); err != nil {
		return nil, err
	}
	// An action that waits for further signatures is refused once the case has moved on.
	if err := checkAfterCase(c.Time, prior); err != nil {
		return nil, err
	}
	if err := CheckRole(c.Action, auth.Role(c.Role)); err != nil {
		return nil, err
	}
	if err := checkContent(ctx, fileStore{tx: tx, named: named}, c, c.Time, cur, prior, liveUsers(tx)); err != nil {
		return nil, err
	}
	if c.Action == actionReleased {
		if err := checkKeptAll(c, prior); err != nil {
			return nil, err
		}
	}
	if rules[c.Action].kind == Session {
		return nil, nil
	}
	return signersOf(c, prior)
}

// Officers reads from the blocks of one case who has a part in it now: its IO, and the analyst of each item by
// mark, as assignedAnalysts says. Both are empty for a case with no block.
func Officers(blocks []ledger.Block) (io string, analysts map[string]string, err error) {
	_, log, err := readCase(blocks)
	if err != nil {
		return "", nil, err
	}
	ios, err := caseIOs(log)
	if err != nil {
		return "", nil, err
	}
	if len(ios) > 0 {
		io = ios[len(ios)-1]
	}
	analysts, err = assignedAnalysts(log)
	if err != nil {
		return "", nil, fmt.Errorf("workflow: analysts: %w", err)
	}
	return io, analysts, nil
}
