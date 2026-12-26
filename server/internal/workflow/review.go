package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

const (
	actionAccepted       = "case.accepted"
	actionRejected       = "case.rejected"
	actionReviewApproved = "review.approved"
	actionReviewReturned = "review.returned"
	actionFinalReturned  = "final.returned"
	actionReleased       = "report.released"
	actionDownloaded     = "report.downloaded"
	actionComment        = "comment.added"
)

// ErrSelfReview is returned when the actor did earlier work of the case that the action may not follow (FR-WF-11).
var ErrSelfReview = errors.New("workflow: a person may not review work of the case that he did")

// checkSelfReview refuses an actor who did earlier work of the case that the action may not follow (FR-WF-11).
// Whoever registered the case or was its IO may not accept, reject, review or release it. The technical review is
// also refused to an author of a report and to whoever signed a mismatch in the case, and the final review to an
// author and to a technical reviewer. Both are refused to whoever was ever the analyst of an item, that is, signed
// its receipt, or was named by a change of analyst in a reopened case (AnalystBy), also when the item was then given to
// another analyst (D-77). "Not
// examined", and "work goes on" after a broken seal, are refused to an author of a report, to whoever signed a
// mismatch of one of the items and to whoever recorded its broken seal. An erasure
// removes the files of the examination, so neither of its two signers may have taken part in it; the Lab Manager
// is also judged as at the final review. It reads prior, the blocks of the case before this one, not the working
// tables.
func checkSelfReview(c cases.Content, prior *cases.Log) error {
	var barred []string
	var marks []string // the items of item.not_examined and item.seal_accepted
	var second string  // the second signer of erasure.ordered
	switch c.Action {
	case actionReviewApproved, actionReviewReturned:
		barred = []string{actionReport, actionMismatch, actionReceived}
	case actionFinalReturned, actionReleased:
		barred = []string{actionReport, actionReviewApproved, actionReviewReturned, actionReceived}
	case actionNotExamined, actionSealAccepted:
		a, err := actionOf(c)
		if err != nil {
			return err
		}
		barred, marks = []string{actionReport}, a.Items
	case actionErasure:
		o, err := parseErasure(c.Data)
		if err != nil {
			return err
		}
		barred = []string{actionReceived, actionImaged, actionMismatch, actionReport, actionResealed}
		second = o.TeamLead
	}
	if c.Action != actionNotExamined && c.Action != actionSealAccepted {
		ios, err := caseIOs(prior)
		if err != nil {
			return err
		}
		for _, who := range []string{c.Actor, second} {
			if slices.Contains(ios, who) {
				return fmt.Errorf("%w: %q is or was the IO of the case", ErrSelfReview, who)
			}
		}
	}
	reopened := false
	for _, b := range prior.Blocks {
		p := b.Content
		reopened = reopened || p.Action == actionReopened
		// The Team Lead signs a change of analyst, so the actor of the block says nothing of who was named.
		if p.Action == actionReassigned && slices.Contains(barred, actionReceived) {
			who, _, err := AnalystBy(p, reopened)
			if err != nil {
				return damaged(b.N, err)
			}
			if who != "" && (who == c.Actor || who == second) {
				return fmt.Errorf("%w: %q was named analyst of an item of the reopened case in block %d", ErrSelfReview, who, b.N)
			}
		}
		if p.Actor != c.Actor && p.Actor != second {
			continue
		}
		did := slices.Contains(barred, p.Action) || c.Action == actionErasure && p.Actor == c.Actor &&
			(p.Action == actionReviewApproved || p.Action == actionReviewReturned)
		if p.Action == actionMismatch && marks != nil {
			a, err := actionOf(p)
			if err != nil {
				return damaged(b.N, err)
			}
			did = slices.ContainsFunc(a.Items, func(m string) bool { return slices.Contains(marks, m) })
		}
		if marks != nil && !did { // who recorded the broken seal does not decide on it
			broken, err := recordedBroken(p, marks)
			if err != nil {
				return damaged(b.N, err)
			}
			did = broken
		}
		if did {
			return fmt.Errorf("%w: %q did %s in block %d", ErrSelfReview, p.Actor, p.Action, b.N)
		}
	}
	return nil
}

// AnalystBy tells whom block c made the analyst of which items, so that he or she reviews nothing of the case
// (FR-WF-11, D-77): the signer of items.received, and, in a reopened case, whom item.reassigned named, because the
// item keeps its state there and no receipt follows. reopened says whether a case.reopened block is among c and the
// blocks before it. "" for any other block.
func AnalystBy(c cases.Content, reopened bool) (analyst string, marks []string, err error) {
	switch {
	case c.Action == actionReceived:
		a, err := actionOf(c)
		return c.Actor, a.Items, err
	case c.Action == actionReassigned && reopened:
		r, err := parseReassignment(c.Data)
		return r.analyst, r.marks, err
	}
	return "", nil, nil
}

// parseReleaseList reads the data of report.released, review.approved and report.downloaded: exactly
// {"items": [entry, ...]}, an entry being {"mark", "report"} or {"mark", "not_examined": true}, no mark twice.
// It maps each mark to the fingerprint of its report file, nil for an item not examined. kept are the marks of the
// entries that also say "kept": true, which only a release may (checkReleased).
func parseReleaseList(data json.RawMessage) (out map[string]*[32]byte, kept []string, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, nil, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", []string{"items"}, nil)
	if err != nil {
		return nil, nil, err
	}
	elems, err := cases.ReadList(m["items"], "items")
	if err != nil {
		return nil, nil, err
	}
	out = make(map[string]*[32]byte, len(elems))
	for i, el := range elems {
		name := fmt.Sprintf("items[%d]", i)
		e, err := cases.ReadObject(el, name, []string{"mark"}, []string{"report", "not_examined", "kept"})
		if err != nil {
			return nil, nil, err
		}
		mark, err := cases.Text(e["mark"], name+".mark")
		if err != nil {
			return nil, nil, err
		}
		if _, dup := out[mark]; dup {
			return nil, nil, fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, mark)
		}
		if keep, ok := e["kept"]; ok {
			if string(keep) != "true" {
				return nil, nil, fmt.Errorf("%w: %s.kept must be true", ErrInvalid, name)
			}
			kept = append(kept, mark)
		}
		report, hasReport := e["report"]
		marker, hasMarker := e["not_examined"]
		switch {
		case hasReport == hasMarker:
			return nil, nil, fmt.Errorf("%w: %s needs either report or not_examined", ErrInvalid, name)
		case hasMarker && string(marker) != "true":
			return nil, nil, fmt.Errorf("%w: %s.not_examined must be true", ErrInvalid, name)
		case hasReport:
			h, err := cases.ReadHash(report, name+".report")
			if err != nil {
				return nil, nil, err
			}
			out[mark] = &h
		default:
			out[mark] = nil
		}
	}
	return out, kept, nil
}

// checkReleased refuses the data of review.approved and report.released unless it has one entry for every item of
// the case: for a reported item the report file of its latest report.signed block in prior, for an item not
// examined the marker. While the case is reopened, an item that was not reopened keeps the entry it was released
// with. The order of the entries is free. In a release, "kept" may stand on an uploaded file only (D-76).
func checkReleased(c cases.Content, cur State, prior *cases.Log) error {
	list, kept, err := parseReleaseList(c.Data)
	if err != nil {
		return err
	}
	if len(kept) > 0 {
		if c.Action != actionReleased {
			return fmt.Errorf("%w: only a release keeps an item", ErrInvalid)
		}
		reg, err := registeredItems(prior)
		if err != nil {
			return err
		}
		for _, mark := range kept {
			if !reg[mark].upload {
				return fmt.Errorf("%w: item %q is not an uploaded file, and only those are kept with a release", ErrInvalid, mark)
			}
		}
	}
	if len(list) != len(cur.Items) {
		return fmt.Errorf("%w: items must be exactly the %d items of the case", ErrInvalid, len(cur.Items))
	}
	latest, err := latestReports(prior)
	if err != nil {
		return err
	}
	var released map[string]*[32]byte
	if len(cur.Reopened) > 0 {
		if released, err = lastReleased(prior); err != nil {
			return err
		}
	}
	for mark, report := range list {
		_, again := cur.Reopened[mark]
		switch state := cur.Items[mark]; {
		case released != nil && !again:
			want, ok := released[mark]
			if !ok || (report == nil) != (want == nil) || want != nil && *report != *want {
				return fmt.Errorf("%w: item %q is not listed as it was released", ErrInvalid, mark)
			}
		case state == ItemReported && report != nil:
			if want, ok := latest[mark]; !ok || *report != want {
				return fmt.Errorf("%w: report is not the latest signed report of item %q", ErrInvalid, mark)
			}
		case state == ItemNotExamined && report == nil:
		default:
			return fmt.Errorf("%w: item %q is %q and its entry does not say so", ErrInvalid, mark, state)
		}
	}
	return nil
}

// checkDownload refuses a report.downloaded block unless the actor is the IO of the case and the data lists what
// the latest report.released block of prior lists. The order is: shape (ErrInvalid), IO (ErrNotIO), the items
// (ErrInvalid), the fingerprints (ErrMismatch).
func checkDownload(c cases.Content, prior *cases.Log) error {
	got, kept, err := parseReleaseList(c.Data)
	if err != nil {
		return err
	}
	if len(kept) > 0 {
		return fmt.Errorf("%w: a download keeps no item", ErrInvalid)
	}
	if err := checkIO(c.Actor, prior); err != nil {
		return err
	}
	released, err := lastReleased(prior)
	if err != nil {
		return err
	}
	if len(got) != len(released) {
		return fmt.Errorf("%w: items must be exactly the %d items released", ErrInvalid, len(released))
	}
	for mark, want := range released {
		report, ok := got[mark]
		if !ok || (report == nil) != (want == nil) {
			return fmt.Errorf("%w: item %q is not listed as it was released", ErrInvalid, mark)
		}
		if want != nil && *report != *want {
			return fmt.Errorf("%w: item %q: not the report that was released", ErrMismatch, mark)
		}
	}
	return nil
}

// checkKeptAll refuses a release, before it is signed, that does not keep every uploaded file of the case (D-76).
// Check alone asks this: every block that a user of the server saves was prepared by it. A release signed before D-76
// keeps none, and Rebuild and the Auditor must still take it.
func checkKeptAll(c cases.Content, prior *cases.Log) error {
	_, kept, err := parseReleaseList(c.Data)
	if err != nil {
		return err
	}
	reg, err := registeredItems(prior)
	if err != nil {
		return err
	}
	for mark, item := range reg {
		if item.upload && !slices.Contains(kept, mark) {
			return fmt.Errorf("%w: item %q is an uploaded file: the release must keep it", ErrInvalid, mark)
		}
	}
	return nil
}

// latestReports maps each item mark to the report file of the latest report.signed block of prior that names it.
func latestReports(prior *cases.Log) (map[string][32]byte, error) {
	latest := map[string][32]byte{}
	for _, b := range prior.Blocks {
		if b.Content.Action != actionReport {
			continue
		}
		_, _, reports, _, err := parseReport(b.Content.Data)
		if err != nil {
			return nil, damaged(b.N, err)
		}
		maps.Copy(latest, reports)
	}
	return latest, nil
}
