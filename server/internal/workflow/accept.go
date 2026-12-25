package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// ErrInvalid wraps every refusal of a block's data.
var ErrInvalid = errors.New("workflow: invalid data")

// ErrNotBuilt is the refusal of an action of the rules table whose checks are not written yet.
var ErrNotBuilt = errors.New("workflow: the action is not available yet")

// ErrStale is the refusal of an action whose signed time is too old or too far from the time of saving.
var ErrStale = errors.New("workflow: the signature is out of date")

// Person is someone named in the acceptance record. Rank and ID are empty when not given.
type Person struct{ Name, Rank, ID string }

// Checks is the Lab Manager's check of the delivery (FR-WF-02). Notes is empty when none were made.
type Checks struct {
	SealsIntact, DocumentsPresent, ConditionAsDescribed bool
	Notes                                               string
}

// ItemArrival is the condition of one item as it arrived (FR-ITEM-06).
type ItemArrival struct {
	Mark      string
	Condition cases.Condition
}

// Acceptance is the data of case.accepted. Priority is the approved one: critical, urgent or routine.
type Acceptance struct {
	Checks                   Checks
	HandedOverBy, ReceivedBy Person
	Priority                 string
	Items                    []ItemArrival
}

// Rejection is the data of case.rejected.
type Rejection struct{ Reason string }

var (
	acceptKeys = []string{"checks", "handed_over_by", "received_by", "priority", "items"}
	checkKeys  = []string{"seals_intact", "documents_present", "condition_as_described"}
	personKeys = []string{"name"}
	arrivalKey = []string{"mark", "condition_arrived"}
)

// invalid marks an error from the strict readers of package cases as a refusal of the data. Any other error,
// such as one of the database, is left as it is.
func invalid(err error) error {
	if errors.Is(err, ErrInvalid) || !errors.Is(err, cases.ErrInvalid) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrInvalid, err)
}

// ParseAcceptance reads the data of case.accepted. Keys are matched exactly, as in package cases:
// missing, unknown and repeated keys and null values are refused, and an optional field is left
// out when it has no value (D-14). It does not look at the case or the file store.
func ParseAcceptance(data json.RawMessage) (a Acceptance, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return a, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", acceptKeys, nil)
	if err != nil {
		return a, err
	}
	if a.Checks, err = parseChecks(m["checks"]); err != nil {
		return a, err
	}
	if a.HandedOverBy, err = parsePerson(m["handed_over_by"], "handed_over_by"); err != nil {
		return a, err
	}
	if a.ReceivedBy, err = parsePerson(m["received_by"], "received_by"); err != nil {
		return a, err
	}
	if a.Priority, err = cases.JSONString(m["priority"], "priority"); err != nil {
		return a, err
	}
	switch a.Priority {
	case "critical", "urgent", "routine":
	default:
		return a, fmt.Errorf("%w: priority must be critical, urgent or routine", ErrInvalid)
	}
	a.Items, err = parseArrivals(m["items"])
	return a, err
}

func parseChecks(raw json.RawMessage) (c Checks, err error) {
	m, err := cases.ReadObject(raw, "checks", checkKeys, []string{"notes"})
	if err != nil {
		return c, err
	}
	for i, dst := range []*bool{&c.SealsIntact, &c.DocumentsPresent, &c.ConditionAsDescribed} {
		if *dst, err = cases.Boolean(m[checkKeys[i]], checkKeys[i]); err != nil {
			return c, err
		}
	}
	if n, ok := m["notes"]; ok {
		c.Notes, err = cases.Text(n, "notes")
	}
	return c, err
}

func parsePerson(raw json.RawMessage, name string) (p Person, err error) {
	m, err := cases.ReadObject(raw, name, personKeys, []string{"rank", "id"})
	if err != nil {
		return p, err
	}
	if p.Name, err = cases.Text(m["name"], name+".name"); err != nil {
		return p, err
	}
	for k, dst := range map[string]*string{"rank": &p.Rank, "id": &p.ID} {
		if v, ok := m[k]; ok {
			if *dst, err = cases.Text(v, name+"."+k); err != nil {
				return p, err
			}
		}
	}
	return p, nil
}

// parseArrivals reads the list of items with their condition on arrival: at least one, no mark twice.
func parseArrivals(raw json.RawMessage) ([]ItemArrival, error) {
	elems, err := cases.ReadList(raw, "items")
	if err != nil {
		return nil, err
	}
	if len(elems) == 0 {
		return nil, fmt.Errorf("%w: items needs at least one item", ErrInvalid)
	}
	out := make([]ItemArrival, 0, len(elems))
	seen := map[string]bool{}
	for i, el := range elems {
		name := fmt.Sprintf("items[%d]", i)
		m, err := cases.ReadObject(el, name, arrivalKey, nil)
		if err != nil {
			return nil, err
		}
		mark, err := cases.Text(m["mark"], name+".mark")
		if err != nil {
			return nil, err
		}
		if seen[mark] {
			return nil, fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, mark)
		}
		seen[mark] = true
		cond, err := cases.ParseCondition(m["condition_arrived"])
		if err != nil {
			return nil, fmt.Errorf("%s.condition_arrived: %w", name, err)
		}
		out = append(out, ItemArrival{Mark: mark, Condition: cond})
	}
	return out, nil
}

// ParseRejection reads the data of case.rejected: a reason that is not blank.
func ParseRejection(data json.RawMessage) (r Rejection, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return r, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", []string{"reason"}, nil)
	if err != nil {
		return r, err
	}
	r.Reason, err = cases.Text(m["reason"], "reason")
	return r, err
}

// checkContent refuses an action whose data is wrong for the case it is made on, or whose actor is not the
// officer of the case it needs. An action it does not know is refused with ErrNotBuilt. cur and prior are the
// state and the blocks of the case before this one, who tells the users as of the block, and savedAt is when the
// block was saved.
func checkContent(ctx context.Context, files fileStore, c cases.Content, savedAt time.Time, cur State, prior *cases.Log, who userLookup) error {
	if err := checkBothSides(c, prior); err != nil {
		return err
	}
	switch c.Action {
	case actionCorrected:
		return checkCorrection(ctx, c, prior, who)
	case actionResubmitted:
		return checkResubmission(ctx, files, c, savedAt, prior)
	case actionReassigned:
		return checkReassignment(ctx, c, prior, who)
	case actionRevealed:
		return checkReveal(c, prior)
	case actionReceived, actionImaged, actionMismatch:
		return checkStep(ctx, files, c, cur, prior)
	case actionSealAccepted:
		return checkSealAccepted(c, prior)
	case actionNotExamined, actionReviewReturned, actionFinalReturned:
		if err := checkReasons(c.Data); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	case actionReviewApproved, actionReleased:
		if err := checkReleased(c.Data, cur, prior); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	case actionDownloaded:
		return checkDownload(c, prior)
	case actionReopened:
		return checkReopen(c, prior)
	case actionComment:
		return checkComment(c, prior)
	case actionRetention:
		return checkRetention(c, prior)
	case actionErasure:
		if err := checkErasure(ctx, files, c, savedAt, prior, who); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	case actionReport:
		return checkReport(ctx, files, c, cur, prior)
	case actionResealed:
		return checkReseal(ctx, files, c, prior)
	case actionKept:
		return checkReasons(c.Data)
	case actionReturned:
		return checkReturn(c, prior)
	case actionAssigned:
		return checkAssignment(ctx, c.Data, who)
	case actionResealAssigned:
		return checkResealAssigned(ctx, c.Data, who)
	case actionIOChanged:
		return checkIOChange(ctx, c, who)
	case actionRejected:
		if _, err := ParseRejection(c.Data); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	case actionAccepted:
		if err := checkAcceptance(ctx, files, c.Data, cur); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	}
	return fmt.Errorf("%w: %s", ErrNotBuilt, c.Action)
}

// checkAcceptance refuses the data of case.accepted unless the marks are exactly the case's items and every
// photograph is a stored file.
func checkAcceptance(ctx context.Context, files fileStore, data json.RawMessage, cur State) error {
	a, err := ParseAcceptance(data)
	if err != nil {
		return err
	}
	if len(a.Items) != len(cur.Items) {
		return fmt.Errorf("%w: items must be exactly the %d items of the case", ErrInvalid, len(cur.Items))
	}
	var photos []cases.Document
	for _, it := range a.Items {
		if _, ok := cur.Items[it.Mark]; !ok {
			return fmt.Errorf("%w: %q is not an item of the case", ErrInvalid, it.Mark)
		}
		for _, p := range it.Condition.Photographs {
			photos = append(photos, cases.Document{SHA256: p})
		}
	}
	return invalid(files.check(ctx, photos))
}

// checkComment refuses the data of comment.added unless it is exactly {"text": text}, an IO who is not the IO
// of the case, and an analyst with no item of the case.
func checkComment(c cases.Content, prior *cases.Log) error {
	m, err := cases.ReadObject(c.Data, "data", []string{"text"}, nil)
	if err == nil {
		_, err = cases.Text(m["text"], "text")
	}
	if err != nil {
		return invalid(err)
	}
	switch auth.Role(c.Role) {
	case auth.IO:
		return checkIO(c.Actor, prior)
	case auth.Analyst:
		by, err := assignedAnalysts(prior)
		if err != nil {
			return err
		}
		if !slices.Contains(slices.Collect(maps.Values(by)), c.Actor) {
			return fmt.Errorf("%w: %q has no item of the case", ErrNotAssigned, c.Actor)
		}
	}
	return nil
}
