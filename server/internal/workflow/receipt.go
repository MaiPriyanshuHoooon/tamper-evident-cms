package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// ErrMismatch is the refusal of a step whose evidence does not match what was registered: a seal number
// or a file fingerprint in a receipt, or the two fingerprints of an image (FR-WF-05). The analyst then
// signs item.mismatch, which records the difference. A seal or a report that differs from the one recorded is
// refused the same way at return and at download.
var ErrMismatch = errors.New("workflow: evidence does not match the registered value")

// ErrNotAssigned is the refusal of an analyst who is not the analyst of the item.
var ErrNotAssigned = errors.New("workflow: the item is assigned to another analyst")

const (
	actionReceived = "items.received"
	actionImaged   = "item.imaged"
	actionMismatch = "item.mismatch"

	typeUpload = "digital_files" // the item type whose evidence is an uploaded file
)

// isStep tells whether the action is one of the three steps of F4.5.
func isStep(action string) bool {
	return action == actionReceived || action == actionImaged || action == actionMismatch
}

var (
	receivedKeys = []string{"items", "handed_over_by", "receipts"}
	receiptKeys  = []string{"mark", "seal"}
	sealKeys     = []string{"intact", "seen", "registered"}
	printKeys    = []string{"computed", "registered"}
	imagedKeys   = []string{"items", "imaged", "verified"}
	mismatchKeys = []string{"items", "mismatches"}
	entryKeys    = []string{"mark", "kind"}
	entryValues  = []string{"registered", "seen", "computed", "imaged", "verified"}
	// kindValues is the set of value keys each kind of mismatch entry carries.
	kindValues = map[string][]string{
		"seal":        {"registered", "seen"},
		"fingerprint": {"registered", "computed"},
		"image":       {"imaged", "verified"},
	}
)

// receipt is one item of an items.received block.
type receipt struct {
	mark                 string
	intact               bool
	seen, sealRegistered string
	// print is set exactly for an uploaded file.
	print *struct{ computed, registered [32]byte }
}

// entry is one line of an item.mismatch block. Which values are set depends on the kind.
type entry struct {
	mark, kind           string
	registeredSeal, seen string
	registered, computed [32]byte
}

// step is a parsed items.received, item.imaged or item.mismatch block. Only the fields of its action are set.
type step struct {
	marks    []string
	upload   bool
	receipts []receipt
	imaged   [2][32]byte // imaged, verified
	entries  []entry
}

// regItem is what the latest registration of the case says about one item.
type regItem struct {
	lockHeld bool // a lock PIN, password or pattern is held for it
	upload   bool
	seal     string
	prints   [][32]byte // fingerprints of the documents of kind "other" with this item's mark
}

// checkStep refuses a receipt, an imaging or a mismatch whose data or analyst is wrong, or whose
// evidence differs from the registered value. cur and prior are the state and the blocks of the case before
// this one. The order of the checks is: shape (ErrInvalid), analyst (ErrNotAssigned), registered values
// (ErrInvalid), then the state of each item of a mismatch (ErrOutOfOrder) or the comparison (ErrMismatch).
func checkStep(c cases.Content, cur State, prior *cases.Log) error {
	st, err := parseStep(c)
	if err != nil {
		return err
	}
	if err := checkAnalyst(c.Actor, st.marks, prior); err != nil {
		return err
	}
	reg, err := registeredItems(prior)
	if err != nil {
		return err
	}
	if err := checkRegistered(st, reg); err != nil {
		return err
	}
	// A seal or a fingerprint is compared at receipt, so before it; the two image fingerprints after it.
	for _, en := range st.entries {
		want := ItemAssigned
		if en.kind == "image" {
			want = ItemReceived
		}
		if cur.Items[en.mark] != want {
			return fmt.Errorf("%w: a %s mismatch of item %q in state %q", ErrOutOfOrder, en.kind, en.mark, cur.Items[en.mark])
		}
	}
	return compare(c.Action, st, reg)
}

// ---------- shape ----------

func parseStep(c cases.Content) (st step, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(c.Data) {
		return st, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	switch c.Action {
	case actionReceived:
		return parseReceived(c.Data)
	case actionImaged:
		return parseImaged(c.Data)
	default:
		return parseMismatch(c.Data)
	}
}

func parseReceived(data json.RawMessage) (st step, err error) {
	m, err := cases.ReadObject(data, "data", receivedKeys, []string{"upload"})
	if err != nil {
		return st, err
	}
	if st.marks, err = parseMarks(m["items"]); err != nil {
		return st, err
	}
	if up, ok := m["upload"]; ok {
		if st.upload, err = cases.Boolean(up, "upload"); err != nil {
			return st, err
		}
		if !st.upload {
			return st, fmt.Errorf("%w: upload is left out for a device", ErrInvalid)
		}
	}
	if _, err = parsePerson(m["handed_over_by"], "handed_over_by"); err != nil {
		return st, err
	}
	elems, err := cases.ReadList(m["receipts"], "receipts")
	if err != nil {
		return st, err
	}
	if len(elems) != len(st.marks) {
		return st, fmt.Errorf("%w: receipts needs exactly one receipt for each item", ErrInvalid)
	}
	seen := map[string]bool{}
	for i, el := range elems {
		r, err := parseReceipt(el, fmt.Sprintf("receipts[%d]", i), st.upload)
		if err != nil {
			return st, err
		}
		if !slices.Contains(st.marks, r.mark) {
			return st, fmt.Errorf("%w: receipts[%d]: %q is not in items", ErrInvalid, i, r.mark)
		}
		if seen[r.mark] {
			return st, fmt.Errorf("%w: receipts[%d]: mark %q appears twice", ErrInvalid, i, r.mark)
		}
		seen[r.mark] = true
		st.receipts = append(st.receipts, r)
	}
	return st, nil
}

func parseReceipt(raw json.RawMessage, name string, upload bool) (r receipt, err error) {
	var optional []string
	if upload {
		optional = []string{"fingerprint"}
	}
	m, err := cases.ReadObject(raw, name, receiptKeys, optional)
	if err != nil {
		return r, err
	}
	if upload && m["fingerprint"] == nil {
		return r, fmt.Errorf("%w: %s: an uploaded file needs its fingerprint", ErrInvalid, name)
	}
	if r.mark, err = cases.Text(m["mark"], name+".mark"); err != nil {
		return r, err
	}
	s, err := cases.ReadObject(m["seal"], name+".seal", sealKeys, nil)
	if err != nil {
		return r, err
	}
	if r.intact, err = cases.Boolean(s["intact"], name+".seal.intact"); err != nil {
		return r, err
	}
	if r.seen, err = cases.Text(s["seen"], name+".seal.seen"); err != nil {
		return r, err
	}
	if r.sealRegistered, err = cases.Text(s["registered"], name+".seal.registered"); err != nil {
		return r, err
	}
	if !upload {
		return r, nil
	}
	f, err := cases.ReadObject(m["fingerprint"], name+".fingerprint", printKeys, nil)
	if err != nil {
		return r, err
	}
	r.print = new(struct{ computed, registered [32]byte })
	if r.print.computed, err = cases.ReadHash(f["computed"], name+".fingerprint.computed"); err != nil {
		return r, err
	}
	r.print.registered, err = cases.ReadHash(f["registered"], name+".fingerprint.registered")
	return r, err
}

func parseImaged(data json.RawMessage) (st step, err error) {
	m, err := cases.ReadObject(data, "data", imagedKeys, nil)
	if err != nil {
		return st, err
	}
	if st.marks, err = parseMarks(m["items"]); err != nil {
		return st, err
	}
	if len(st.marks) != 1 {
		return st, fmt.Errorf("%w: an imaging is of one item", ErrInvalid)
	}
	if st.imaged[0], err = cases.ReadHash(m["imaged"], "imaged"); err != nil {
		return st, err
	}
	st.imaged[1], err = cases.ReadHash(m["verified"], "verified")
	return st, err
}

func parseMismatch(data json.RawMessage) (st step, err error) {
	m, err := cases.ReadObject(data, "data", mismatchKeys, nil)
	if err != nil {
		return st, err
	}
	if st.marks, err = parseMarks(m["items"]); err != nil {
		return st, err
	}
	elems, err := cases.ReadList(m["mismatches"], "mismatches")
	if err != nil {
		return st, err
	}
	named := map[string]bool{}
	for i, el := range elems {
		en, err := parseEntry(el, fmt.Sprintf("mismatches[%d]", i))
		if err != nil {
			return st, err
		}
		if !slices.Contains(st.marks, en.mark) {
			return st, fmt.Errorf("%w: mismatches[%d]: %q is not in items", ErrInvalid, i, en.mark)
		}
		named[en.mark] = true
		st.entries = append(st.entries, en)
	}
	for _, mark := range st.marks {
		if !named[mark] {
			return st, fmt.Errorf("%w: mismatches: no entry for item %q", ErrInvalid, mark)
		}
	}
	return st, nil
}

// parseEntry reads one mismatch entry and refuses it unless its two values really differ.
func parseEntry(raw json.RawMessage, name string) (en entry, err error) {
	m, err := cases.ReadObject(raw, name, entryKeys, entryValues)
	if err != nil {
		return en, err
	}
	if en.mark, err = cases.Text(m["mark"], name+".mark"); err != nil {
		return en, err
	}
	if en.kind, err = cases.JSONString(m["kind"], name+".kind"); err != nil {
		return en, err
	}
	want, ok := kindValues[en.kind]
	if !ok {
		return en, fmt.Errorf("%w: %s.kind must be seal, fingerprint or image", ErrInvalid, name)
	}
	for _, k := range entryValues {
		if _, has := m[k]; has != slices.Contains(want, k) {
			return en, fmt.Errorf("%w: %s: a %s entry has %v, and no other value", ErrInvalid, name, en.kind, want)
		}
	}
	switch en.kind {
	case "seal":
		if en.registeredSeal, err = cases.Text(m["registered"], name+".registered"); err != nil {
			return en, err
		}
		if en.seen, err = cases.Text(m["seen"], name+".seen"); err != nil {
			return en, err
		}
		if en.registeredSeal == en.seen {
			return en, fmt.Errorf("%w: %s: the seal numbers are equal, so this is not a mismatch", ErrInvalid, name)
		}
	case "fingerprint":
		if en.registered, err = cases.ReadHash(m["registered"], name+".registered"); err != nil {
			return en, err
		}
		if en.computed, err = cases.ReadHash(m["computed"], name+".computed"); err != nil {
			return en, err
		}
		if en.registered == en.computed {
			return en, fmt.Errorf("%w: %s: the fingerprints are equal, so this is not a mismatch", ErrInvalid, name)
		}
	case "image":
		if en.registered, err = cases.ReadHash(m["imaged"], name+".imaged"); err != nil {
			return en, err
		}
		if en.computed, err = cases.ReadHash(m["verified"], name+".verified"); err != nil {
			return en, err
		}
		if en.registered == en.computed {
			return en, fmt.Errorf("%w: %s: the fingerprints are equal, so this is not a mismatch", ErrInvalid, name)
		}
	}
	return en, nil
}

// ---------- the ledger: who is assigned, what is registered ----------

// checkAnalyst refuses an actor who is not the analyst of every item, as assignedAnalysts says (not the
// items.analyst working copy).
func checkAnalyst(actor string, marks []string, prior *cases.Log) error {
	by, err := assignedAnalysts(prior)
	if err != nil {
		return err
	}
	for _, mark := range marks {
		if by[mark] != actor {
			return fmt.Errorf("%w: %q is not the analyst of item %q", ErrNotAssigned, actor, mark)
		}
	}
	return nil
}

// assignedAnalysts maps each item mark to the analyst of its latest items.assigned, item.reassigned or
// item.reseal_assigned block.
func assignedAnalysts(prior *cases.Log) (map[string]string, error) {
	by := map[string]string{}
	for _, b := range prior.Blocks {
		var err error
		switch c := b.Content; c.Action {
		case actionResealAssigned:
			var marks []string
			var analyst string
			marks, analyst, err = parseResealAssigned(c.Data)
			for _, m := range marks {
				by[m] = analyst
			}
		case actionReassigned:
			var r reassignment
			r, err = parseReassignment(c.Data)
			for _, m := range r.marks {
				by[m] = r.analyst
			}
		case actionAssigned:
			var as []Assignee
			as, err = ParseAssignment(c.Data)
			for _, a := range as {
				by[a.Mark] = a.Analyst
			}
		}
		if err != nil {
			return nil, damaged(b.N, err)
		}
	}
	return by, nil
}

// registeredItems reads the items of the case from its latest case.registered or case.resubmitted block, with the
// corrections made to it.
func registeredItems(prior *cases.Log) (map[string]regItem, error) {
	var n int64
	for _, b := range prior.Blocks {
		if a := b.Content.Action; a == actionRegistered || a == actionResubmitted {
			n = b.N
		}
	}
	rec, ok, err := prior.Current(n)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("workflow: the case has no registration block")
	}
	d, err := cases.ParseData(rec.Data, rec.SavedAt)
	if err != nil {
		return nil, damaged(n, err)
	}
	out := make(map[string]regItem, len(d.Items))
	for _, it := range d.Items {
		out[it.Mark] = regItem{upload: it.Type == typeUpload, seal: it.SealNo, lockHeld: it.LockHeld}
	}
	for _, doc := range d.Documents {
		if ri, ok := out[doc.Mark]; ok && doc.Kind == "other" {
			ri.prints = append(ri.prints, doc.SHA256)
			out[doc.Mark] = ri
		}
	}
	return out, nil
}

// registeredPrint is the one registered fingerprint of an uploaded file.
func (ri regItem) registeredPrint(mark string) ([32]byte, error) {
	if len(ri.prints) != 1 {
		return [32]byte{}, fmt.Errorf("%w: item %q needs exactly one registered fingerprint, the case has %d", ErrInvalid, mark, len(ri.prints))
	}
	return ri.prints[0], nil
}

// ---------- registered values ----------

// checkRegistered refuses a block that names as registered a value that the case.registered block does
// not hold, and an upload that does not fit the item type.
func checkRegistered(st step, reg map[string]regItem) error {
	for _, mark := range st.marks {
		if _, ok := reg[mark]; !ok {
			return fmt.Errorf("%w: %q is not an item of the case", ErrInvalid, mark)
		}
	}
	for _, r := range st.receipts {
		ri := reg[r.mark]
		if ri.upload != st.upload {
			return fmt.Errorf("%w: item %q: upload must be %t for this type of item", ErrInvalid, r.mark, ri.upload)
		}
		if r.sealRegistered != ri.seal {
			return fmt.Errorf("%w: item %q: the registered seal is not the one in the ledger", ErrInvalid, r.mark)
		}
		if r.print != nil {
			want, err := ri.registeredPrint(r.mark)
			if err != nil {
				return err
			}
			if r.print.registered != want {
				return fmt.Errorf("%w: item %q: the registered fingerprint is not the one in the ledger", ErrInvalid, r.mark)
			}
		}
	}
	for _, en := range st.entries {
		ri := reg[en.mark]
		switch en.kind {
		case "seal":
			if en.registeredSeal != ri.seal {
				return fmt.Errorf("%w: item %q: the registered seal is not the one in the ledger", ErrInvalid, en.mark)
			}
		case "fingerprint":
			want, err := ri.registeredPrint(en.mark)
			if err != nil {
				return err
			}
			if !ri.upload || en.registered != want {
				return fmt.Errorf("%w: item %q: no such registered fingerprint in the ledger", ErrInvalid, en.mark)
			}
		case "image":
			if ri.upload {
				return fmt.Errorf("%w: item %q: an uploaded file is not imaged", ErrInvalid, en.mark)
			}
		}
	}
	return nil
}

// compare refuses a receipt whose seal number or fingerprint is not the registered one, and an imaging
// whose two fingerprints differ. A broken seal with the right number is recorded, not refused.
func compare(action string, st step, reg map[string]regItem) error {
	for _, r := range st.receipts {
		if r.seen != reg[r.mark].seal {
			return fmt.Errorf("%w: item %q: seal %q seen, %q registered", ErrMismatch, r.mark, r.seen, reg[r.mark].seal)
		}
		if r.print != nil && r.print.computed != r.print.registered {
			return fmt.Errorf("%w: item %q: the fingerprint of the file differs", ErrMismatch, r.mark)
		}
	}
	if action == actionImaged && st.imaged[0] != st.imaged[1] {
		return fmt.Errorf("%w: item %q: the fingerprint at imaging and at verification differ", ErrMismatch, st.marks[0])
	}
	return nil
}

// ---------- working rows ----------

// writeStep sets the status and last block of each item the step names, and of the case, to the state
// Next gave (D-16). items.analyst is not changed.
func writeStep(ctx context.Context, tx *sql.Tx, c cases.Content, n int64, after State) error {
	a, err := actionOf(c)
	if err != nil {
		return err
	}
	for _, mark := range a.Items {
		if _, err := tx.ExecContext(ctx, `UPDATE items SET status = $3, last_block = $4 WHERE case_ref = $1 AND mark = $2`,
			c.Case, mark, string(after.Items[mark]), n); err != nil {
			return fmt.Errorf("workflow: write item %s/%s: %w", c.Case, mark, err)
		}
	}
	return writeCase(ctx, tx, c.Case, n, after)
}

// writeCase sets the status and last block of the case to the state Next gave.
func writeCase(ctx context.Context, tx *sql.Tx, caseRef string, n int64, after State) error {
	if _, err := tx.ExecContext(ctx, `UPDATE cases SET status = $2, last_block = $3 WHERE case_ref = $1`,
		caseRef, string(after.Case), n); err != nil {
		return fmt.Errorf("workflow: write case %s: %w", caseRef, err)
	}
	return nil
}
