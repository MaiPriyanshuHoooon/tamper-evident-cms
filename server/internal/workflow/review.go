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

// checkReleased refuses the data of report.released unless it is exactly {"items": [entry, ...]} with one
// entry for every item of the case, once each. An item that is reported has {"mark", "report"}, and the
// report must be the fingerprint of the report file of its latest report.signed block in prior. An item that is
// not examined has {"mark", "not_examined": true}. The order of the entries is free.
func checkReleased(data json.RawMessage, cur State, prior []ledger.Block) (err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", []string{"items"}, nil)
	if err != nil {
		return err
	}
	elems, err := cases.ReadList(m["items"], "items")
	if err != nil {
		return err
	}
	if len(elems) != len(cur.Items) {
		return fmt.Errorf("%w: items must be exactly the %d items of the case", ErrInvalid, len(cur.Items))
	}
	latest, err := latestReports(prior)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, el := range elems {
		name := fmt.Sprintf("items[%d]", i)
		mark, err := releasedMark(el, name)
		if err != nil {
			return err
		}
		state, ok := cur.Items[mark]
		if !ok {
			return fmt.Errorf("%w: %s: %q is not an item of the case", ErrInvalid, name, mark)
		}
		if seen[mark] {
			return fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, mark)
		}
		seen[mark] = true
		if err := checkReleasedEntry(el, name, mark, state, latest); err != nil {
			return err
		}
	}
	return nil
}

// releasedMark reads the mark of one entry of report.released, whatever the other key is.
func releasedMark(el json.RawMessage, name string) (string, error) {
	m, err := cases.ReadObject(el, name, []string{"mark"}, []string{"report", "not_examined"})
	if err != nil {
		return "", err
	}
	return cases.Text(m["mark"], name+".mark")
}

// checkReleasedEntry checks the one entry of an item against the state of the item.
func checkReleasedEntry(el json.RawMessage, name, mark string, state ItemState, latest map[string][32]byte) error {
	switch state {
	case ItemReported:
		m, err := cases.ReadObject(el, name, []string{"mark", "report"}, nil)
		if err != nil {
			return err
		}
		h, err := cases.ReadHash(m["report"], name+".report")
		if err != nil {
			return err
		}
		if want, ok := latest[mark]; !ok || h != want {
			return fmt.Errorf("%w: %s: report is not the latest signed report of item %q", ErrInvalid, name, mark)
		}
	case ItemNotExamined:
		m, err := cases.ReadObject(el, name, []string{"mark", "not_examined"}, nil)
		if err != nil {
			return err
		}
		if string(m["not_examined"]) != "true" {
			return fmt.Errorf("%w: %s.not_examined must be true", ErrInvalid, name)
		}
	default:
		return fmt.Errorf("%w: %s: item %q is %s, not reported or not examined", ErrInvalid, name, mark, state)
	}
	return nil
}

// latestReports maps each item mark to the report file of the latest report.signed block of prior that names it.
func latestReports(prior []ledger.Block) (map[string][32]byte, error) {
	latest := map[string][32]byte{}
	for _, b := range prior {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		p, err := parseContent(e.Content)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		if p.Action != actionReport {
			continue
		}
		_, _, reports, err := parseReport(p.Data)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		for mark, h := range reports {
			latest[mark] = h
		}
	}
	return latest, nil
}
