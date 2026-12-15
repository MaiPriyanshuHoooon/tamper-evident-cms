package workflow

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const actionAssigned = "items.assigned"

// Assignee is one item given to one analyst (FR-WF-04).
type Assignee struct{ Mark, Analyst string }

// roleLookup tells the role of a user and whether the user is active, at the moment of the check.
type roleLookup func(ctx context.Context, userID string) (role auth.Role, active bool, err error)

var (
	assignKeys = []string{"items", "assignments"}
	assignedBy = []string{"mark", "analyst"}
)

// ParseAssignment reads the data of items.assigned: "items" (the marks) and "assignments" (one
// mark and analyst for each). Keys are matched exactly, as in ParseAcceptance. It does not look
// at the case or at users.
func ParseAssignment(data json.RawMessage) (out []Assignee, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", assignKeys, nil)
	if err != nil {
		return nil, err
	}
	marks, err := parseMarks(m["items"])
	if err != nil {
		return nil, err
	}
	listed := make(map[string]bool, len(marks))
	for _, mark := range marks {
		listed[mark] = true
	}
	elems, err := cases.ReadList(m["assignments"], "assignments")
	if err != nil {
		return nil, err
	}
	given := make(map[string]bool, len(elems))
	for i, el := range elems {
		name := fmt.Sprintf("assignments[%d]", i)
		f, err := cases.ReadObject(el, name, assignedBy, nil)
		if err != nil {
			return nil, err
		}
		mark, err := cases.Text(f["mark"], name+".mark")
		if err != nil {
			return nil, err
		}
		analyst, err := cases.Text(f["analyst"], name+".analyst")
		if err != nil {
			return nil, err
		}
		if !listed[mark] {
			return nil, fmt.Errorf("%w: %s: %q is not in items", ErrInvalid, name, mark)
		}
		if given[mark] {
			return nil, fmt.Errorf("%w: %s: mark %q has two analysts", ErrInvalid, name, mark)
		}
		given[mark] = true
		out = append(out, Assignee{Mark: mark, Analyst: analyst})
	}
	if len(out) != len(marks) {
		return nil, fmt.Errorf("%w: every item needs exactly one analyst", ErrInvalid)
	}
	return out, nil
}

// parseMarks reads the "items" of a block: one or more different item marks.
func parseMarks(raw json.RawMessage) ([]string, error) {
	elems, err := cases.ReadList(raw, "items")
	if err != nil {
		return nil, err
	}
	if len(elems) == 0 {
		return nil, fmt.Errorf("%w: items needs at least one item", ErrInvalid)
	}
	out := make([]string, 0, len(elems))
	seen := make(map[string]bool, len(elems))
	for i, el := range elems {
		mark, err := cases.Text(el, fmt.Sprintf("items[%d]", i))
		if err != nil {
			return nil, err
		}
		if seen[mark] {
			return nil, fmt.Errorf("%w: items: mark %q appears twice", ErrInvalid, mark)
		}
		seen[mark] = true
		out = append(out, mark)
	}
	return out, nil
}

// checkAssignment reads the data of items.assigned and refuses an analyst who is not an active
// user of role analyst (FR-WF-04). who tells the users as of the moment of the block.
func checkAssignment(ctx context.Context, data json.RawMessage, who roleLookup) error {
	as, err := ParseAssignment(data)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, a := range as {
		if seen[a.Analyst] {
			continue
		}
		seen[a.Analyst] = true
		role, active, err := who(ctx, a.Analyst)
		if err != nil {
			return err
		}
		if !active || role != auth.Analyst {
			return fmt.Errorf("%w: %q is not an active analyst", ErrInvalid, a.Analyst)
		}
	}
	return nil
}

// writeAssignment sets the analyst, status and last block of each assigned item, and the case
// status and last block; the case status is the state Next gave (D-16).
func writeAssignment(ctx context.Context, tx *sql.Tx, c content, n int64, after State) error {
	as, err := ParseAssignment(c.Data)
	if err != nil {
		return err
	}
	for _, a := range as {
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET analyst = $3, status = $4, last_block = $5 WHERE case_ref = $1 AND mark = $2`,
			c.Case, a.Mark, a.Analyst, string(ItemAssigned), n); err != nil {
			return fmt.Errorf("workflow: write item %s/%s: %w", c.Case, a.Mark, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cases SET status = $2, last_block = $3 WHERE case_ref = $1`,
		c.Case, string(after.Case), n); err != nil {
		return fmt.Errorf("workflow: write case %s: %w", c.Case, err)
	}
	return nil
}

// ApplyAll saves the signed blocks of one click (FR-WF-04): one items.assigned block for each case,
// in the order given, each checked exactly as Apply checks it, in one transaction under the ledger
// lock. If any block is refused, none is saved and no row changes. An empty list, two blocks of one
// case, and any other action are refused with ErrInvalid.
func ApplyAll(ctx context.Context, conn *sql.DB, blocks []ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) ([]ledger.Block, error) {
	if len(blocks) == 0 {
		return nil, fmt.Errorf("%w: no block to save", ErrInvalid)
	}
	var kind Kind
	seen := map[string]bool{}
	for _, s := range blocks {
		c, err := parseContent(s.Content)
		if err != nil {
			return nil, err
		}
		if c.Action != actionAssigned {
			return nil, fmt.Errorf("%w: only %s is saved in one click, not %q", ErrInvalid, actionAssigned, c.Action)
		}
		if seen[c.Case] {
			return nil, fmt.Errorf("%w: two blocks for case %q", ErrInvalid, c.Case)
		}
		seen[c.Case] = true
		if kind, err = precheck(s); err != nil {
			return nil, err
		}
	}
	return ledger.AppendAllChecked(ctx, conn, blocks, savedAt, blockCheck(kind, savedAt, roots, lists))
}
