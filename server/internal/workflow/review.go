package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	actionReviewApproved = "review.approved"
	actionReviewReturned = "review.returned"
	actionFinalReturned  = "final.returned"
	actionReleased       = "report.released"
)

// ErrSelfReview is returned when the actor wrote a report of the case, or did its technical review, and
// so may not review it (FR-WF-11).
var ErrSelfReview = errors.New("workflow: a person may not review work of the case that he did")

// checkApproved refuses the data of review.approved unless it is exactly an empty object.
func checkApproved(data json.RawMessage) (err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	_, err = cases.ReadObject(data, "data", nil, nil)
	return err
}

// checkSelfReview refuses an actor who did earlier work of the case that the action may not follow (FR-WF-11).
// The technical review (review.approved, review.returned) is refused to an author of a report. The final
// review (final.returned, report.released) is refused to an author and to a technical reviewer. It reads
// the actor of each block of prior, the blocks of the case before this one, not the working tables.
func checkSelfReview(c content, prior []ledger.Block) error {
	barred := []string{actionReport}
	if c.Action == actionFinalReturned || c.Action == actionReleased {
		barred = append(barred, actionReviewApproved, actionReviewReturned)
	}
	for _, b := range prior {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		p, err := parseContent(e.Content)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		if p.Actor == c.Actor && slices.Contains(barred, p.Action) {
			return fmt.Errorf("%w: %q did %s in block %d", ErrSelfReview, c.Actor, p.Action, b.N)
		}
	}
	return nil
}
