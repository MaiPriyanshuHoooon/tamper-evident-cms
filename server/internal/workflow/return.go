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

// ErrNotIO is the refusal of an actor who is not the IO of the case.
var ErrNotIO = errors.New("workflow: the case belongs to another IO")

const actionReturned = "items.returned"

var (
	returnKeys      = []string{"items", "handed_over_by", "returns"}
	returnEntryKeys = []string{"mark", "seal_no"}
)

// checkReturn refuses the data of items.returned (FR-WF-14) unless it is exactly
// {"items": marks, "handed_over_by": person, "returns": [{"mark", "seal_no"}, ...]} with one entry for each mark,
// the actor is the IO of the case, and every seal number is the new one of the latest items.resealed block of the item.
// The order is: shape (ErrInvalid), IO (ErrNotIO), seals (ErrMismatch). prior are the blocks of the case before this
// one. Apply and Rebuild both call it.
func checkReturn(c content, prior []ledger.Block) error {
	seals, err := parseReturns(c.Data)
	if err != nil {
		return err
	}
	if err := checkIO(c.Actor, prior); err != nil {
		return err
	}
	latest, err := latestSeals(prior)
	if err != nil {
		return err
	}
	for mark, seal := range seals {
		if seal != latest[mark] {
			return fmt.Errorf("%w: item %q: seal %q seen, %q was fitted", ErrMismatch, mark, seal, latest[mark])
		}
	}
	return nil
}

// parseReturns reads the data of items.returned and returns the seal number seen on each mark.
func parseReturns(data json.RawMessage) (seals map[string]string, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", returnKeys, nil)
	if err != nil {
		return nil, err
	}
	marks, err := parseMarks(m["items"])
	if err != nil {
		return nil, err
	}
	if _, err = parsePerson(m["handed_over_by"], "handed_over_by"); err != nil {
		return nil, err
	}
	elems, err := cases.ReadList(m["returns"], "returns")
	if err != nil {
		return nil, err
	}
	if len(elems) != len(marks) {
		return nil, fmt.Errorf("%w: returns needs exactly one entry for each item", ErrInvalid)
	}
	seals = make(map[string]string, len(elems))
	for i, el := range elems {
		name := fmt.Sprintf("returns[%d]", i)
		o, err := cases.ReadObject(el, name, returnEntryKeys, nil)
		if err != nil {
			return nil, err
		}
		mark, err := cases.Text(o["mark"], name+".mark")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(marks, mark) {
			return nil, fmt.Errorf("%w: %s: %q is not in items", ErrInvalid, name, mark)
		}
		if _, dup := seals[mark]; dup {
			return nil, fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, mark)
		}
		if seals[mark], err = cases.Text(o["seal_no"], name+".seal_no"); err != nil {
			return nil, err
		}
	}
	return seals, nil
}

// checkIO refuses an actor who is not the IO of the case: the new IO of its latest case.io_changed block, else the
// actor of its case.registered block (not the cases.io working copy).
func checkIO(actor string, prior []ledger.Block) error {
	io, registered := "", false
	for _, b := range prior {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		c, err := parseContent(e.Content)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		switch c.Action {
		case actionRegistered:
			io, registered = c.Actor, true
		case actionIOChanged:
			if _, io, err = parseIOChange(c.Data); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
		}
	}
	if !registered {
		return fmt.Errorf("workflow: the case has no registration block")
	}
	if io != actor {
		return fmt.Errorf("%w: %q is not the IO of the case", ErrNotIO, actor)
	}
	return nil
}

// latestSeals maps each item mark to the new seal number of its latest items.resealed block.
func latestSeals(prior []ledger.Block) (map[string]string, error) {
	out := map[string]string{}
	for _, b := range prior {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		c, err := parseContent(e.Content)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		if c.Action != actionResealed {
			continue
		}
		_, entries, err := parseReseals(c.Data)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		for _, r := range entries {
			out[r.mark] = r.newSeal
		}
	}
	return out, nil
}
