package workflow

import (
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

const actionNotExamined = "item.not_examined"

var (
	notExaminedKeys = []string{"items", "reasons"}
	reasonKeys      = []string{"mark", "reason"}
)

// checkReasons refuses the data of item.not_examined (FR-WF-17), review.returned and final.returned (FR-WF-07) and item.kept
// unless it is exactly {"items": marks, "reasons": [{"mark", "reason"}, ...]} with one non-blank reason for each mark.
func checkReasons(data json.RawMessage) (err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", notExaminedKeys, nil)
	if err != nil {
		return err
	}
	marks, err := parseMarks(m["items"])
	if err != nil {
		return err
	}
	return checkReasonList(marks, m["reasons"])
}

// checkReasonList refuses reasons unless it holds one non-blank reason for each of marks.
func checkReasonList(marks []string, raw json.RawMessage) error {
	elems, err := cases.ReadList(raw, "reasons")
	if err != nil {
		return err
	}
	if len(elems) != len(marks) {
		return fmt.Errorf("%w: reasons needs exactly one reason for each item", ErrInvalid)
	}
	seen := map[string]bool{}
	for i, el := range elems {
		name := fmt.Sprintf("reasons[%d]", i)
		r, err := cases.ReadObject(el, name, reasonKeys, nil)
		if err != nil {
			return err
		}
		mark, err := cases.Text(r["mark"], name+".mark")
		if err != nil {
			return err
		}
		if !slices.Contains(marks, mark) {
			return fmt.Errorf("%w: %s: %q is not in items", ErrInvalid, name, mark)
		}
		if seen[mark] {
			return fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, mark)
		}
		seen[mark] = true
		if _, err := cases.Text(r["reason"], name+".reason"); err != nil {
			return err
		}
	}
	return nil
}
