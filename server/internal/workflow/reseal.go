package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	actionResealed = "items.resealed"
	actionKept     = "item.kept"
)

var (
	resealKeys      = []string{"items", "reseals"}
	resealEntryKeys = []string{"mark", "new_seal_no", "seal_impression", "condition_resealed"}
)

// reseal is one entry of an items.resealed block.
type reseal struct {
	mark, newSeal string
	impression    [32]byte
	condition     cases.Condition
}

// checkReseal refuses the data of items.resealed (FR-WF-13) unless it is exactly
// {"items": marks, "reseals": [{"mark", "new_seal_no", "seal_impression", "condition_resealed"}, ...]} with one
// entry for each mark. The order is: shape (ErrInvalid), analyst (ErrNotAssigned), then the values (ErrInvalid):
// the item is not an uploaded file, the new seal number is no registered or new seal number of the case (letter
// case ignored), and the impression and every condition photograph are stored files. prior are the blocks of the case before this one. Apply and Rebuild both call it.
func checkReseal(ctx context.Context, tx *sql.Tx, c content, prior []ledger.Block) error {
	marks, entries, err := parseReseals(c.Data)
	if err != nil {
		return err
	}
	if err := checkAnalyst(c.Actor, marks, prior); err != nil {
		return err
	}
	reg, err := registeredItems(prior)
	if err != nil {
		return err
	}
	latest, err := latestSeals(prior)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, ri := range reg {
		used[strings.ToLower(ri.seal)] = true
	}
	for _, seal := range latest {
		used[strings.ToLower(seal)] = true
	}
	var files []cases.Document
	for _, r := range entries {
		ri, ok := reg[r.mark]
		if !ok {
			return fmt.Errorf("%w: %q is not an item of the case", ErrInvalid, r.mark)
		}
		if ri.upload {
			return fmt.Errorf("%w: item %q is an uploaded file and has no seal to renew", ErrInvalid, r.mark)
		}
		if used[strings.ToLower(r.newSeal)] {
			return fmt.Errorf("%w: item %q: seal number %q is already used in this case", ErrInvalid, r.mark, r.newSeal)
		}
		used[strings.ToLower(r.newSeal)] = true
		files = append(files, cases.Document{SHA256: r.impression})
		for _, p := range r.condition.Photographs {
			files = append(files, cases.Document{SHA256: p})
		}
	}
	return invalid(cases.CheckStored(ctx, tx, files))
}

// parseReseals reads the data of items.resealed and returns the marks and the entry of each.
func parseReseals(data json.RawMessage) (marks []string, entries []reseal, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, nil, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", resealKeys, nil)
	if err != nil {
		return nil, nil, err
	}
	if marks, err = parseMarks(m["items"]); err != nil {
		return nil, nil, err
	}
	elems, err := cases.ReadList(m["reseals"], "reseals")
	if err != nil {
		return nil, nil, err
	}
	if len(elems) != len(marks) {
		return nil, nil, fmt.Errorf("%w: reseals needs exactly one entry for each item", ErrInvalid)
	}
	seen := map[string]bool{}
	for i, el := range elems {
		name := fmt.Sprintf("reseals[%d]", i)
		o, err := cases.ReadObject(el, name, resealEntryKeys, nil)
		if err != nil {
			return nil, nil, err
		}
		var r reseal
		if r.mark, err = cases.Text(o["mark"], name+".mark"); err != nil {
			return nil, nil, err
		}
		if !slices.Contains(marks, r.mark) {
			return nil, nil, fmt.Errorf("%w: %s: %q is not in items", ErrInvalid, name, r.mark)
		}
		if seen[r.mark] {
			return nil, nil, fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, r.mark)
		}
		seen[r.mark] = true
		if r.newSeal, err = cases.SealNumber(o["new_seal_no"], name+".new_seal_no"); err != nil {
			return nil, nil, err
		}
		if r.impression, err = cases.ReadHash(o["seal_impression"], name+".seal_impression"); err != nil {
			return nil, nil, err
		}
		if r.condition, err = cases.ParseCondition(o["condition_resealed"]); err != nil {
			return nil, nil, err
		}
		entries = append(entries, r)
	}
	return marks, entries, nil
}

// checkKept refuses the data of item.kept unless it has the shape of item.not_examined (a reason for each item).
func checkKept(data json.RawMessage) error { return checkReasons(data) }

// writeReseal sets status, new seal number, condition and last block of each item the block names, and the case row.
func writeReseal(ctx context.Context, tx *sql.Tx, c content, n int64, after State) error {
	_, entries, err := parseReseals(c.Data)
	if err != nil {
		return err
	}
	for _, r := range entries {
		cond, err := json.Marshal(cases.ConditionJSON(r.condition))
		if err != nil {
			return fmt.Errorf("workflow: write item %s/%s: %w", c.Case, r.mark, err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET status = $3, new_seal_no = $4, condition_resealed = $5::jsonb, last_block = $6 WHERE case_ref = $1 AND mark = $2`,
			c.Case, r.mark, string(after.Items[r.mark]), r.newSeal, string(cond), n); err != nil {
			return fmt.Errorf("workflow: write item %s/%s: %w", c.Case, r.mark, err)
		}
	}
	return writeCase(ctx, tx, c.Case, n, after)
}

// writeKept sets status, kept reason and last block of each item the block names, and the case row.
func writeKept(ctx context.Context, tx *sql.Tx, c content, n int64, after State) error {
	var d struct {
		Reasons []struct{ Mark, Reason string } `json:"reasons"`
	}
	if err := json.Unmarshal(c.Data, &d); err != nil {
		return fmt.Errorf("workflow: write kept %s: %w", c.Case, err)
	}
	for _, r := range d.Reasons {
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET status = $3, kept_reason = $4, last_block = $5 WHERE case_ref = $1 AND mark = $2`,
			c.Case, r.Mark, string(after.Items[r.Mark]), r.Reason, n); err != nil {
			return fmt.Errorf("workflow: write item %s/%s: %w", c.Case, r.Mark, err)
		}
	}
	return writeCase(ctx, tx, c.Case, n, after)
}
