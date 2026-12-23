package workflow

// The holds that the Auditor keeps, as the main server enforces them (FR-ALR-03, FR-WF-10, SDS §7). The Auditor
// is asked before every action. Its last signed list is stored, and decides while it cannot be reached.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

// HoldSet is what is on hold: case numbers, and "" for the whole ledger.
type HoldSet []string

// Whole tells whether the whole ledger is held.
func (h HoldSet) Whole() bool { return slices.Contains(h, "") }

// Has tells whether the case is held, by its own hold or by that of the whole ledger.
func (h HoldSet) Has(caseRef string) bool { return h.Whole() || slices.Contains(h, caseRef) }

// Refuse is ErrHeld when one of the cases is held. With no case only a hold of the whole ledger refuses.
func (h HoldSet) Refuse(caseRefs ...string) error {
	if h.Whole() {
		return fmt.Errorf("%w: the whole ledger", ErrHeld)
	}
	for _, ref := range caseRefs {
		if slices.Contains(h, ref) {
			return fmt.Errorf("%w: case %s", ErrHeld, ref)
		}
	}
	return nil
}

// Holds asks the Auditor what is on hold and stores a changed answer. While the Auditor does not answer, the
// stored list is returned. An answer that the Auditor did not sign is an error wrapping ErrCheckFailed.
//
// limit: one short call before every action; while the Auditor's computer drops requests without an answer, an
// action waits the 5 seconds of the call.
func (g Guard) Holds(ctx context.Context) (HoldSet, error) {
	list, err := g.Auditor.Holds(ctx)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, feed.ErrNoAnswer):
		return StoredHolds(ctx, g.DB, g.Auditor)
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrCheckFailed, err)
	}
	stored, err := StoredHolds(ctx, g.DB, g.Auditor)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(stored, HoldSet(list.Cases)) {
		body, err := list.Bytes()
		if err != nil {
			return nil, fmt.Errorf("workflow: holds: %w", err)
		}
		if _, err := g.DB.ExecContext(ctx, `INSERT INTO hold_lists (time, body, sig) VALUES ($1, $2, $3)`,
			list.Time, body, list.Sig); err != nil {
			return nil, fmt.Errorf("workflow: store the holds: %w", err)
		}
	}
	return list.Cases, nil
}

// StoredHolds returns the newest stored list that the Auditor signed, by the time it signed; none if none is
// stored. A row that the Auditor did not sign is passed over and logged: it cannot lift a hold.
//
// limit: whoever has full rights on the main database can remove the stored lists while the Auditor cannot be
// reached. The main server then refuses nothing on their account until the Auditor answers; the Auditor still
// gives no receipt and no release.
func StoredHolds(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, auditor *feed.Sender) (HoldSet, error) {
	rows, err := q.QueryContext(ctx, `SELECT time, body, sig FROM hold_lists ORDER BY time DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("workflow: stored holds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var at sql.NullTime
		var body, sig []byte
		if err := rows.Scan(&at, &body, &sig); err != nil {
			return nil, fmt.Errorf("workflow: stored holds: %w", err)
		}
		list, err := auditor.VerifyHolds(body, sig)
		// The column orders the rows, so it must be the time that was signed: an old list cannot be put on top.
		if err != nil || !list.Time.Equal(at.Time) {
			slog.Error("workflow: a stored list of holds is not the Auditor's", "err", err)
			continue
		}
		return list.Cases, nil
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("workflow: stored holds: %w", err)
	}
	return nil, nil
}

// NotHeld refuses with ErrHeld when the Auditor holds one of the cases or the whole ledger.
func (g Guard) NotHeld(ctx context.Context, caseRefs ...string) error {
	held, err := g.Holds(ctx)
	if err != nil {
		return err
	}
	return held.Refuse(caseRefs...)
}
