package auditor

// Checks 4 to 6 of SDS §3.6 (FR-AUD-11), from the Auditor's own blocks, root
// certificates and revocation lists. The rules themselves are those of packages
// workflow, cases and users, which the main server uses too.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// judge runs checks 4 and 5 on the block b: noCase are the blocks of no case before it and h the users they give,
// prior gives its case as it was before it (only asked for a block of a case), and lists the Auditor's revocation lists. It returns a *Refusal when one fails.
// late is true when they pass but the block must be marked late: no revocation
// list was current when it was saved, or a certificate ended or was withdrawn
// between then and now, or the signed time is too far from saved_at.
// q is what the hold records are read with.
func (a *Auditor) judge(ctx context.Context, q reader, noCase []ledger.Block, h users.History,
	prior func() (*workflow.CaseSoFar, error), b ledger.Block, e ledger.Envelope,
	lists *auth.RevocationLists) (late bool, err error) {
	// A block of this server's making is judged by whether it was made here; the rules of the officers' actions
	// are not its rules.
	if isSystemAction(actionName(e.Content)) {
		return false, a.holdBlock(ctx, q, noCase, b, e, lists)
	}
	if b.CaseRef == "" {
		err = users.CheckNext(ctx, noCase, b, a.roots, lists)
	} else {
		var so *workflow.CaseSoFar
		if so, err = prior(); err == nil {
			err = so.Check(ctx, b, h, a.roots, lists)
		}
	}
	switch {
	case err == nil:
	case errors.Is(err, auth.ErrListStore):
		return false, err
	// Given only when every other check has passed.
	case errors.Is(err, auth.ErrNoCurrentList), errors.Is(err, ledger.ErrClockSkew):
		late = true
	default:
		return false, refusal(err)
	}

	// The signed time again, for the blocks whose rules do not look at it.
	var c struct {
		Time time.Time `json:"time"`
	}
	if err := json.Unmarshal(e.Content, &c); err != nil {
		return false, fmt.Errorf("content: %w", err)
	}
	late = late || ledger.CheckSignedTime(c.Time, e.SavedAt) != nil

	now := a.now()
	for _, s := range e.Signatures {
		ended, err := auth.CheckEnded(ctx, lists, s, a.roots, e.SavedAt, now)
		if errors.Is(err, auth.ErrListStore) {
			return false, err
		}
		if err != nil {
			return false, refusal(err)
		}
		late = late || ended
	}
	return late, nil
}

// refusal names the check that err failed: 4 is the signers and their signatures,
// 5 is everything about what they may do.
func refusal(err error) error {
	check := 5
	if errors.Is(err, auth.ErrSigner) || errors.Is(err, workflow.ErrWrongKind) {
		check = 4
	}
	return &Refusal{Check: check, Err: err}
}

// untimely is check 6 on the clocks. received is the time of this receipt and
// last the number of the block before. A signed block must have been saved within
// 60 seconds of now. A session block may have waited for the Auditor: it must
// have been saved no earlier than the receipt of the block before it and no later
// than its own, with the same 60 seconds.
func (a *Auditor) untimely(ctx context.Context, tx *sql.Tx, e ledger.Envelope, last int64, received, mainClock time.Time) (bool, error) {
	if mainClock.IsZero() || mainClock.Sub(received).Abs() > clockLimit {
		return true, nil
	}
	if e.Session == 0 {
		return e.SavedAt.Sub(received).Abs() > clockLimit, nil
	}
	if e.SavedAt.Sub(received) > clockLimit {
		return true, nil
	}
	var before time.Time
	// The block itself keeps the time: a block held without a receipt has one too.
	err := tx.QueryRowContext(ctx, `SELECT received_at FROM blocks WHERE n = $1`, last).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("read the time of block %d: %w", last, err)
	}
	return before.Sub(e.SavedAt) > clockLimit, nil
}

// caseSoFar is the case whose earlier blocks are prior. The hold of a case is this server's own record (check 7),
// not the state the blocks of the case give: a comment saved on a held case is kept without a receipt, not refused.
func caseSoFar(prior []ledger.Block) (*workflow.CaseSoFar, error) {
	return workflow.ReadCaseSoFar(slices.DeleteFunc(slices.Clone(prior), func(p ledger.Block) bool {
		x, err := ledger.ParseEnvelope(p.Envelope)
		return err == nil && isSystemAction(actionName(x.Content))
	}))
}

// storedBlocks reads blocks the Auditor holds. query selects their envelopes.
func storedBlocks(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]ledger.Block, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read stored blocks: %w", err)
	}
	return scanBlocks(rows)
}

// scanBlocks reads the envelopes of rows as blocks, and closes rows.
func scanBlocks(rows *sql.Rows) ([]ledger.Block, error) {
	defer rows.Close()
	var blocks []ledger.Block
	for rows.Next() {
		var envelope []byte
		if err := rows.Scan(&envelope); err != nil {
			return nil, fmt.Errorf("read stored blocks: %w", err)
		}
		b, err := ledger.FromEnvelope(envelope)
		if err != nil {
			return nil, fmt.Errorf("stored block: %w", err)
		}
		blocks = append(blocks, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read stored blocks: %w", err)
	}
	return blocks, nil
}
