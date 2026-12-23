package cases

// Reading the registration blocks and the rows they give (FR-LED-04).

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Data is the data of case.registered and of case.resubmitted (FR-CASE-03): both have this one shape.
type Data struct {
	Details   Details
	Documents []Document
	Items     []Item
}

// ParseData reads that data. savedAt is when the block was saved: no date may be after it. It checks the form
// only; CheckStored checks the files.
func ParseData(raw json.RawMessage, savedAt time.Time) (Data, error) {
	var d Data
	m, err := ReadObject(raw, "data", []string{"case", "documents", "items"}, nil)
	if err != nil {
		return d, err
	}
	if d.Details, err = ParseDetails(m["case"], savedAt); err != nil {
		return d, err
	}
	if d.Documents, err = ParseDocuments(m["documents"]); err != nil {
		return d, err
	}
	if d.Items, err = ParseItems(m["items"], savedAt); err != nil {
		return d, err
	}
	return d, CheckDocumentMarks(d.Items, d.Documents)
}

// CheckStored refuses data that names a document or a condition photograph that is not a stored file.
func (d Data) CheckStored(ctx context.Context, tx *sql.Tx) error {
	if err := CheckStored(ctx, tx, d.Documents); err != nil {
		return err
	}
	return checkPhotographs(ctx, tx, d.Items)
}

// Files is every stored file that the data names: its documents and the condition photographs of its items.
func (d Data) Files() []Document {
	out := slices.Clone(d.Documents)
	for _, it := range d.Items {
		for _, p := range it.ConditionSeized.Photographs {
			out = append(out, Document{SHA256: p})
		}
	}
	return out
}

// registration is one parsed case.registered or case.resubmitted block.
type registration struct {
	again     bool // case.resubmitted
	n         int64
	caseRef   string
	actor     string
	role      string
	signed    time.Time // the signed time
	env       ledger.Envelope
	signature ledger.Signature
	raw       json.RawMessage // the data, with the corrections made so far
	data      Data            // raw, read
}

// readBlock is ReadBlock with the error of a refused block.
func readBlock(b ledger.Block) (Block, error) {
	r, err := ReadBlock(b)
	if err != nil {
		return r, refuse(b.N, "%w", err)
	}
	return r, nil
}

// parseRegistration reads a case.registered block and, when resubmissions is true, a case.resubmitted block. It
// returns nil for a block of another action. It checks the form of the block and its data; it does not look at
// the database.
func parseRegistration(b ledger.Block, resubmissions bool) (*registration, error) {
	read, err := readBlock(b)
	if err != nil {
		return nil, err
	}
	e, c := read.Envelope, read.Content
	again := c.Action == actionResubmitted && resubmissions
	if c.Action != actionRegistered && !again {
		return nil, nil
	}
	if c.For != "" { // nobody acts for an IO (FR-AUTH-06)
		return nil, fmt.Errorf("%w: %w", auth.ErrSigner, refuse(b.N, "a registration is not made for another"))
	}
	if c.Role != string(auth.IO) {
		return nil, refuse(b.N, "only an io registers a case, not %q", c.Role)
	}
	if err := checkCaseRef(c.Case, e.SavedAt); err != nil {
		return nil, refuse(b.N, "%w", err)
	}
	if !again && e.CaseSeq != 1 {
		return nil, refuse(b.N, "a registration must be the first block of its case, not number %d", e.CaseSeq)
	}
	if len(e.Signatures) != 1 || e.Session != 0 {
		return nil, refuse(b.N, "a case registration carries exactly one DSC signature")
	}
	if e.Signatures[0].By != c.Actor {
		return nil, refuse(b.N, "signature is by %q, not the actor %q", e.Signatures[0].By, c.Actor)
	}
	r := &registration{again: again, n: b.N, caseRef: c.Case, actor: c.Actor, role: c.Role, signed: c.Time, env: e, signature: e.Signatures[0], raw: c.Data}
	if r.data, err = ParseData(c.Data, e.SavedAt); err != nil {
		return nil, fmt.Errorf("%w: block %d: %w", ErrRefused, b.N, err)
	}
	return r, nil
}

// checkTime refuses a registration signed too far from its saving (ledger.CheckSignedTime). It is judged where the
// block itself is judged (Register, RebuildRegistrations, CheckRegistration), after the signature, and not by Project: the
// Auditor keeps such a block and marks it late, and later checks of the case still read it.
func (r *registration) checkTime() error {
	if err := ledger.CheckSignedTime(r.signed, r.env.SavedAt); err != nil {
		return refuse(r.n, "%w", err)
	}
	return nil
}

// tables builds the rows of the block. Register, Project and WriteResubmission use it.
func (r *registration) tables() Tables {
	t := Tables{Cases: []CaseRow{{CaseRef: r.caseRef, IO: r.actor, Status: "registered", Details: r.data.Details, LastBlock: r.n}}}
	for _, d := range r.data.Documents {
		t.Files = append(t.Files, FileRow{CaseRef: r.caseRef, Mark: d.Mark, Document: d})
	}
	for _, it := range r.data.Items {
		t.Items = append(t.Items, ItemRow{CaseRef: r.caseRef, Status: "registered", Item: it, LastBlock: r.n})
	}
	return t
}

func (t *Tables) add(o Tables) {
	t.Cases = append(t.Cases, o.Cases...)
	t.Files = append(t.Files, o.Files...)
	t.Items = append(t.Items, o.Items...)
}

// Project builds the case rows from the case.registered, case.resubmitted and
// record.corrected blocks, in order, and refuses a block that breaks the rules.
// The latest version of a case counts: the rows are those it lists, with the
// values of its corrections. LastBlock stays that of the version. Other blocks
// are ignored. It does not check hash links or signatures; workflow.Rebuild does.
func Project(blocks []ledger.Block) (Tables, error) {
	t, _, err := project(blocks, true)
	return t, err
}

// project returns the rows of the latest version of each case, and the parsed blocks. Without resubmissions it
// reads the case.registered blocks only, as they were signed: a rebuild makes the later changes block by block.
func project(blocks []ledger.Block, resubmissions bool) (Tables, []*registration, error) {
	var regs, latest []*registration
	at := map[string]int{} // the place of each case in latest
	for _, b := range blocks {
		r, err := parseRegistration(b, resubmissions)
		if err != nil {
			return Tables{}, nil, err
		}
		if r == nil {
			if !resubmissions {
				continue
			}
			if err := correct(b, latest, at); err != nil {
				return Tables{}, nil, err
			}
			continue
		}
		i, seen := at[r.caseRef]
		switch {
		case r.again && seen:
			latest[i] = r
		case r.again:
			return Tables{}, nil, refuse(b.N, "case %s was never registered", r.caseRef)
		case seen:
			return Tables{}, nil, refuse(b.N, "case %s is already registered", r.caseRef)
		default:
			at[r.caseRef] = len(latest)
			latest = append(latest, r)
		}
		regs = append(regs, r)
	}
	var t Tables
	for _, r := range latest {
		t.add(r.tables())
	}
	return t, regs, nil
}

// correct makes the changes of a record.corrected block that names the latest version of its case. A block of
// another action, or a correction of another block (the acceptance), changes nothing here.
func correct(b ledger.Block, latest []*registration, at map[string]int) error {
	read, err := readBlock(b)
	c := read.Content
	if err != nil || c.Action != actionCorrected {
		return err
	}
	corr, err := ParseCorrection(c.Data)
	if err != nil {
		return refuse(b.N, "%w", err)
	}
	i, seen := at[c.Case]
	if !seen || corr.Block != latest[i].n {
		return nil
	}
	r := latest[i]
	action := actionRegistered
	if r.again {
		action = actionResubmitted
	}
	if r.raw, err = corr.Apply(action, r.raw); err == nil {
		r.data, err = ParseData(r.raw, r.env.SavedAt)
	}
	if err != nil {
		return refuse(b.N, "%w", err)
	}
	return nil
}
