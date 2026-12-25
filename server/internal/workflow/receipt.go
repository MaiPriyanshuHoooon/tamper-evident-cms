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
	// photos are the photographs of a broken seal (FR-WF-05).
	photos []cases.Document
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

// checkStep refuses a receipt, an imaging or a mismatch whose data or analyst is wrong, or whose
// evidence differs from the registered value. cur and prior are the state and the blocks of the case before
// this one. The order of the checks is: shape (ErrInvalid), analyst (ErrNotAssigned), registered values
// (ErrInvalid), then the state of each item of a mismatch (ErrOutOfOrder) or the comparison (ErrMismatch).
func checkStep(ctx context.Context, files fileStore, c cases.Content, cur State, prior *cases.Log) error {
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
	if err := compare(c.Action, st, reg); err != nil {
		return err
	}
	return invalid(files.check(ctx, st.photos()))
}

// photos are the photographs that the receipts of a step name.
func (st step) photos() (docs []cases.Document) {
	for _, r := range st.receipts {
		docs = append(docs, r.photos...)
	}
	return docs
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
	// A broken seal has also a note and photographs.
	var broken struct {
		Intact *bool `json:"intact"`
	}
	var more []string
	if json.Unmarshal(m["seal"], &broken) == nil && broken.Intact != nil && !*broken.Intact {
		more = []string{"note", "photographs"}
	}
	s, err := cases.ReadObject(m["seal"], name+".seal", sealKeys, more)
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
	// With another number it is a mismatch, which is refused and recorded as item.mismatch.
	if !r.intact && r.seen == r.sealRegistered {
		if _, err = cases.Text(s["note"], name+".seal.note"); err != nil {
			return r, err
		}
		photos, err := cases.ReadList(s["photographs"], name+".seal.photographs")
		if err != nil {
			return r, err
		}
		if len(photos) == 0 {
			return r, fmt.Errorf("%w: %s.seal: a broken seal needs at least one photograph", ErrInvalid, name)
		}
		for i, p := range photos {
			sha, err := cases.ReadHash(p, fmt.Sprintf("%s.seal.photographs[%d]", name, i))
			if err != nil {
				return r, err
			}
			r.photos = append(r.photos, cases.Document{SHA256: sha})
		}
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
// whose two fingerprints differ. A broken seal with the right number is recorded, not refused; the item then waits
// for the Lab Manager (FR-WF-05).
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

// writeRelease writes the status of each item the release changes, the reopened ones and the uploaded files it
// keeps (D-76), and the case row.
func writeRelease(ctx context.Context, tx *sql.Tx, c cases.Content, n int64, prior *cases.Log, after State) error {
	marks, err := reopenedMarks(prior)
	if err != nil {
		return err
	}
	_, kept, err := parseReleaseList(c.Data)
	if err != nil {
		return err
	}
	for _, mark := range append(marks, kept...) {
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
