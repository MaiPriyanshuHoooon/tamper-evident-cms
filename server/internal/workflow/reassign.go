package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// reassignment is the data of item.reassigned. absent is true when the present analyst does not sign.
type reassignment struct {
	marks   []string
	analyst string // the new one
	absent  bool
}

// parseReassignment reads the data of item.reassigned (FR-WF-04): exactly {"items": marks, "analyst": user id},
// and "absent_reason": text only when the present analyst does not sign.
func parseReassignment(data json.RawMessage) (r reassignment, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return r, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", []string{"items", "analyst"}, []string{"absent_reason"})
	if err != nil {
		return r, err
	}
	if r.marks, err = parseMarks(m["items"]); err != nil {
		return r, err
	}
	if r.analyst, err = cases.Text(m["analyst"], "analyst"); err != nil {
		return r, err
	}
	if why, ok := m["absent_reason"]; ok {
		r.absent = true
		_, err = cases.Text(why, "absent_reason")
	}
	return r, err
}

// reassignSigners works out who must sign an item.reassigned block, in order. An item that no analyst has
// received since the latest registration: the Team Lead (the actor) alone. An item that was received: the Team
// Lead, the present analyst and the new one, or without the present one when a reason for the absence is given.
// Whether it was received is read from the blocks, not from the item's state, which a change puts back to
// "assigned". All items of one block must need the same signers. It needs only the blocks.
func reassignSigners(c content, prior []ledger.Block) ([]string, error) {
	r, err := parseReassignment(c.Data)
	if err != nil {
		return nil, err
	}
	by, err := assignedAnalysts(prior)
	if err != nil {
		return nil, err
	}
	received, err := receivedItems(prior)
	if err != nil {
		return nil, err
	}
	var signers []string
	for i, mark := range r.marks {
		want := []string{c.Actor}
		switch {
		case by[mark] == r.analyst:
			return nil, fmt.Errorf("%w: item %q already has analyst %q", ErrInvalid, mark, r.analyst)
		case received[mark] && r.absent:
			want = append(want, r.analyst)
		case received[mark]:
			want = append(want, by[mark], r.analyst)
		case r.absent:
			return nil, fmt.Errorf("%w: item %q was never received, so no analyst has to sign", ErrInvalid, mark)
		}
		if i > 0 && !slices.Equal(signers, want) {
			return nil, fmt.Errorf("%w: items %q and %q need different signers", ErrInvalid, r.marks[0], mark)
		}
		signers = want
	}
	return signers, nil
}

// checkReassignment refuses item.reassigned unless it is well formed, its items allow one list of signers, and
// everyone who signs besides the Team Lead is an active analyst as who tells at the block. A present analyst who
// has another role by now is treated as absent. The signatures are checked by checkSignatures.
func checkReassignment(ctx context.Context, c content, prior []ledger.Block, who userLookup) error {
	r, err := parseReassignment(c.Data)
	if err != nil {
		return err
	}
	if err := checkUserRole(ctx, who, r.analyst, auth.Analyst); err != nil {
		return err
	}
	signers, err := reassignSigners(c, prior)
	if err != nil {
		return err
	}
	for _, id := range signers[1:] {
		if err := checkUserRole(ctx, who, id, auth.Analyst); err != nil {
			return err
		}
	}
	return nil
}

// receivedItems tells which items an items.received block has named since the latest registration.
func receivedItems(prior []ledger.Block) (map[string]bool, error) {
	out := map[string]bool{}
	err := eachBlock(prior, func(n int64, p content) error {
		switch p.Action {
		case actionRegistered, actionResubmitted:
			clear(out)
		case actionReceived:
			a, err := p.action()
			for _, m := range a.Items {
				out[m] = true
			}
			return err
		}
		return nil
	})
	return out, err
}

// writeReassignment sets the new analyst and the status "assigned" on each item the block names.
func writeReassignment(ctx context.Context, tx *sql.Tx, c content, n int64, after State) error {
	r, err := parseReassignment(c.Data)
	if err != nil {
		return err
	}
	as := make([]Assignee, len(r.marks))
	for i, m := range r.marks {
		as[i] = Assignee{Mark: m, Analyst: r.analyst}
	}
	return writeAnalysts(ctx, tx, c.Case, as, n, after)
}
