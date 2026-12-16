package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ErrInvalid wraps every refusal of a block's data.
var ErrInvalid = errors.New("workflow: invalid data")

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

// invalid marks an error from the strict readers of package cases as a refusal of the data.
func invalid(err error) error {
	if err == nil || errors.Is(err, ErrInvalid) {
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

// checkContent refuses a decision whose data is wrong for the case it is made on. For an
// acceptance the marks must be exactly the case's items, and every photograph a stored file. For an
// assignment every analyst must be an active analyst, as who tells. For a receipt, an imaging and a
// mismatch the analyst and the registered values are read from prior, the blocks of the case before this one.
func checkContent(ctx context.Context, tx *sql.Tx, c content, cur State, prior []ledger.Block, who roleLookup) error {
	switch c.Action {
	case actionReceived, actionImaged, actionMismatch:
		return checkStep(c, prior)
	case actionNotExamined, actionReviewReturned, actionFinalReturned:
		if err := checkReasons(c.Data); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	case actionReviewApproved:
		if err := checkApproved(c.Data); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	case actionReleased:
		if err := checkReleased(c.Data, cur, prior); err != nil {
			return err
		}
		return checkSelfReview(c, prior)
	case actionReport:
		return checkReport(ctx, tx, c, prior)
	case actionResealed:
		return checkReseal(ctx, tx, c, prior)
	case actionKept:
		return checkKept(c.Data)
	case actionReturned:
		return checkReturn(c, prior)
	case actionAssigned:
		return checkAssignment(ctx, c.Data, who)
	case actionResealAssigned:
		return checkResealAssigned(ctx, c.Data, who)
	case actionIOChanged:
		return checkIOChange(ctx, c, who)
	case "case.rejected":
		_, err := ParseRejection(c.Data)
		return err
	case "case.accepted":
		a, err := ParseAcceptance(c.Data)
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
		if err := cases.CheckStored(ctx, tx, photos); err != nil {
			if errors.Is(err, cases.ErrInvalid) {
				return invalid(err)
			}
			return err
		}
	}
	return nil
}
