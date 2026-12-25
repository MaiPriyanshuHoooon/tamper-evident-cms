package workflow

// A broken seal with the right number (FR-WF-05). The analyst records it in items.received; work on the item waits
// until the Lab Manager signs that it goes on (item.seal_accepted) or that it goes back (item.not_examined).

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

const actionSealAccepted = "item.seal_accepted"

// checkSealAccepted refuses item.seal_accepted unless its data is {"items": [mark], "reasons": [...]} with one
// reason for the one item, and "upload": true exactly for an uploaded file, whose fingerprint was compared at
// receipt. One item for each signature.
func checkSealAccepted(c cases.Content, prior *cases.Log) error {
	marks, upload, err := parseSealAccepted(c)
	if err != nil {
		return err
	}
	reg, err := registeredItems(prior)
	if err != nil {
		return err
	}
	if reg[marks[0]].upload != upload {
		return fmt.Errorf("%w: item %q: upload must be %t for this type of item", ErrInvalid, marks[0], reg[marks[0]].upload)
	}
	return checkSelfReview(c, prior)
}

func parseSealAccepted(c cases.Content) (marks []string, upload bool, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(c.Data) {
		return nil, false, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(c.Data, "data", notExaminedKeys, []string{"upload"})
	if err != nil {
		return nil, false, err
	}
	if marks, err = parseMarks(m["items"]); err != nil {
		return nil, false, err
	}
	if len(marks) != 1 {
		return nil, false, fmt.Errorf("%w: a decision on a seal is of one item", ErrInvalid)
	}
	if up, ok := m["upload"]; ok {
		if upload, err = cases.Boolean(up, "upload"); err != nil {
			return nil, false, err
		}
		if !upload {
			return nil, false, fmt.Errorf("%w: upload is left out for a device", ErrInvalid)
		}
	}
	return marks, upload, checkReasonList(marks, m["reasons"])
}

// recordedBroken reports whether c is a receipt that recorded a broken seal of one of marks.
func recordedBroken(c cases.Content, marks []string) (bool, error) {
	if c.Action != actionReceived {
		return false, nil
	}
	a, err := actionOf(c)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(a.Broken, func(m string) bool { return slices.Contains(marks, m) }), nil
}
