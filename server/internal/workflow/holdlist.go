package workflow

// The holds that the Auditor keeps, as the main server enforces them (FR-ALR-03, FR-WF-10, SDS §7). The Auditor
// is asked before every action. Its last signed list is stored, and decides while it cannot be reached.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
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

// ErrWindow means that a maintenance window is open: no case action is saved (ADR-013 #7, ADR-041).
var ErrWindow = errors.New("workflow: a maintenance window is open")

// Holds asks the Auditor what is on hold, with the signed count of caseRef ("" for an action of no case), and
// stores a changed answer. While the Auditor does not answer, the stored list is returned. An answer that the
// Auditor did not sign is an error wrapping ErrCheckFailed. Every action asks here first, so it is also where
// one is refused inside a maintenance window: ErrWindow. Opening a case saves nothing and is not refused (check).
//
// limit: one short call before every action; while the Auditor's computer drops requests without an answer, an
// action waits the 5 seconds of the call.
func (g Guard) Holds(ctx context.Context, caseRef string) (HoldSet, error) {
	count, err := g.Auditor.CaseCount(ctx, caseRef)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, feed.ErrNoAnswer):
		stored, err := storedAnswer(ctx, g.DB, g.Auditor)
		if err == nil && stored.InWindow(g.Now()) {
			err = ErrWindow
		}
		if err != nil {
			return nil, err
		}
		return stored.Holds, nil
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrCheckFailed, err)
	}
	return g.heard(ctx, count)
}

// heard stores the Auditor's answer when its list of holds or its maintenance window is another than the stored
// one, and returns what the answer holds. It is ErrWindow, with what is held, when the window was open when the
// Auditor answered.
func (g Guard) heard(ctx context.Context, count ledger.CaseCount) (HoldSet, error) {
	stored, err := storedAnswer(ctx, g.DB, g.Auditor)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(stored.Holds, count.Holds) || !stored.WindowUntil.Equal(count.WindowUntil) ||
		!stored.WindowFrom.Equal(count.WindowFrom) {
		answer, err := json.Marshal(count)
		if err != nil {
			return nil, fmt.Errorf("workflow: holds: %w", err)
		}
		if _, err := g.DB.ExecContext(ctx, `INSERT INTO hold_lists (time, answer) VALUES ($1, $2)`, count.Time, answer); err != nil {
			return nil, fmt.Errorf("workflow: store the holds: %w", err)
		}
	}
	held := HoldSet(count.Holds)
	if count.Held && !held.Has(count.CaseRef) {
		held = append(slices.Clone(held), count.CaseRef)
	}
	// By the Auditor's clock, which signed the answer: the clock of this server plays no part.
	if count.InWindow(count.Time) {
		return held, ErrWindow
	}
	return held, nil
}

// StoredHolds returns the list of the newest stored answer that the Auditor signed, by the time it signed; none if
// none is stored. A row that the Auditor did not sign is passed over and logged: it cannot lift a hold.
//
// limit: whoever has full rights on the main database can remove the stored answers while the Auditor cannot be
// reached. The main server then refuses nothing on their account until the Auditor answers; the Auditor still
// gives no receipt and no release.
func StoredHolds(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, auditor *feed.Sender) (HoldSet, error) {
	count, err := storedAnswer(ctx, q, auditor)
	return count.Holds, err
}

// StoredWindow is the maintenance window of the newest stored answer of the Auditor, for when it cannot be
// reached: from when until when, zero times when there is none.
func StoredWindow(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, auditor *feed.Sender) (from, until time.Time, err error) {
	count, err := storedAnswer(ctx, q, auditor)
	return count.WindowFrom, count.WindowUntil, err
}

// storedAnswer is the newest stored answer that the Auditor signed; a zero one when none is stored.
func storedAnswer(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, auditor *feed.Sender) (ledger.CaseCount, error) {
	var none ledger.CaseCount
	rows, err := q.QueryContext(ctx, `SELECT time, answer FROM hold_lists ORDER BY time DESC, id DESC`)
	if err != nil {
		return none, fmt.Errorf("workflow: stored holds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var at sql.NullTime
		var answer []byte
		if err := rows.Scan(&at, &answer); err != nil {
			return none, fmt.Errorf("workflow: stored holds: %w", err)
		}
		count, err := auditor.VerifyAnswer(ctx, answer)
		// The column orders the rows, so it must be the time that was signed: an old answer cannot be put on top.
		if err != nil || !count.Time.Equal(at.Time) {
			slog.Error("workflow: a stored list of holds is not the Auditor's", "err", err)
			continue
		}
		return count, nil
	}
	if err := rows.Err(); err != nil {
		return none, fmt.Errorf("workflow: stored holds: %w", err)
	}
	return none, nil
}

// NotHeld refuses with ErrHeld when the Auditor holds one of the cases or the whole ledger.
func (g Guard) NotHeld(ctx context.Context, caseRefs ...string) error {
	first := ""
	if len(caseRefs) > 0 {
		first = caseRefs[0]
	}
	held, err := g.Holds(ctx, first)
	if err != nil {
		return err
	}
	return held.Refuse(caseRefs...)
}
