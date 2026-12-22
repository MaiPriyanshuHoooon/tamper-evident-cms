package cases

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// ErrRefused means a case.registered block breaks the rules for registering a
// case. A refusal of the data shape also wraps ErrInvalid.
var ErrRefused = errors.New("cases: refused")

const (
	actionRegistered  = "case.registered"
	actionResubmitted = "case.resubmitted"
)

// caseRefPattern is the case reference, such as 311/2026 (D-13). No leading zero, so that a case has one number.
var caseRefPattern = regexp.MustCompile(`^[1-9][0-9]{0,5}/([0-9]{4})$`)

// firstCaseYear is the year of the Information Technology Act: no case of the laboratory is older.
const firstCaseYear = 2000

// checkCaseRef refuses a case reference of another form, or of a year before firstCaseYear or after the year of
// saving in India.
func checkCaseRef(ref string, savedAt time.Time) error {
	if m := caseRefPattern.FindStringSubmatch(ref); m != nil {
		if year, _ := strconv.Atoi(m[1]); year >= firstCaseYear && year <= savedAt.In(ist).Year() {
			return nil
		}
	}
	return fmt.Errorf("case reference %q must look like 311/2026: no leading zero, and a year from %d to this year", ref, firstCaseYear)
}

// CaseRow is one row of the cases table.
type CaseRow struct {
	CaseRef, IO, Status string
	Details             Details
	LastBlock           int64
}

// FileRow is one row of the case_files table.
type FileRow struct {
	CaseRef, Mark string
	Document      Document
}

// ItemRow is one row of the items table. Arrival and re-seal data are not set at registration.
type ItemRow struct {
	CaseRef, Status string
	Item            Item
	LastBlock       int64
}

// Tables are the working-copy rows built from case.registered blocks.
type Tables struct {
	Cases []CaseRow
	Files []FileRow
	Items []ItemRow
}

func refuse(n int64, format string, a ...any) error {
	return fmt.Errorf("%w: block %d: %w", ErrRefused, n, fmt.Errorf(format, a...))
}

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

// content is the signed content of a block.
type content struct {
	Action string          `json:"action"`
	Actor  string          `json:"actor"`
	Case   string          `json:"case"`
	Role   string          `json:"role"`
	Data   json.RawMessage `json:"data"`
	Time   time.Time       `json:"time"`
}

// readBlock reads the envelope of a block and its signed content.
func readBlock(b ledger.Block) (e ledger.Envelope, c content, err error) {
	if e, err = ledger.ParseEnvelope(b.Envelope); err != nil {
		return e, c, refuse(b.N, "%w", err)
	}
	if err = json.Unmarshal(e.Content, &c); err != nil {
		return e, c, refuse(b.N, "content: %w", err)
	}
	return e, c, nil
}

// parseRegistration reads a case.registered block and, when resubmissions is true, a case.resubmitted block. It
// returns nil for a block of another action. It checks the form of the block and its data; it does not look at
// the database.
func parseRegistration(b ledger.Block, resubmissions bool) (*registration, error) {
	e, c, err := readBlock(b)
	if err != nil {
		return nil, err
	}
	again := c.Action == actionResubmitted && resubmissions
	if c.Action != actionRegistered && !again {
		return nil, nil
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
// block itself is judged (Register, Rebuild, CheckRegistration), after the signature, and not by Project: the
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
// are ignored. It does not check hash links or signatures; Rebuild checks the
// signatures.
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
	_, c, err := readBlock(b)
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

// WriteResubmission writes the rows of the new version of case caseRef, saved in block n by io (FR-WF-02): the
// case and item rows are replaced, and an item the version leaves out keeps its row with the status "removed".
// Package workflow has checked the block; it calls this when it saves it and when it rebuilds.
//
// limit: case_files is add-only, so a document listed again keeps the row, mark and kind of the version that
// first listed it, and documents of earlier versions stay. Read the ledger (Project) for what counts now.
func WriteResubmission(ctx context.Context, tx *sql.Tx, caseRef, io string, n int64, d Data) error {
	t := (&registration{n: n, caseRef: caseRef, actor: io, data: d}).tables()
	if err := insert(ctx, tx, t, true); err != nil {
		return err
	}
	marks := make([]string, len(d.Items))
	for i, it := range d.Items {
		marks[i] = it.Mark
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE items SET status = 'removed', last_block = $3 WHERE case_ref = $1 AND mark <> ALL($2::text[]) AND status <> 'removed'`,
		caseRef, marks, n); err != nil {
		return fmt.Errorf("cases: write removed items of %s: %w", caseRef, err)
	}
	return nil
}

// Register saves a case.registered block: the case, its documents and all its
// items, signed once by the io (FR-CASE-03). The block is refused unless the
// actor is an active io whose registered certificate made a valid signature,
// the case reference is new, and every document and photograph is a stored
// file. The rows are written in the block's transaction.
func Register(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) (ledger.Block, error) {
	return ledger.AppendChecked(ctx, conn, s, savedAt,
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			r, err := parseRegistration(next, false)
			if err != nil {
				return err
			}
			if r == nil {
				return refuse(next.N, "not a %s action", actionRegistered)
			}
			role, cert, err := users.ActiveCert(ctx, tx, r.actor)
			if errors.Is(err, users.ErrNotActive) || (err == nil && role != auth.IO) {
				return fmt.Errorf("%w: %w", auth.ErrSigner, refuse(next.N, "%s is not an active io", r.actor))
			}
			if err != nil {
				return fmt.Errorf("cases: read actor: %w", err)
			}
			if err := auth.CheckSignature(ctx, lists, r.signature, r.env.Content, roots, cert, savedAt); err != nil {
				return fmt.Errorf("%w: block %d: signature: %w", ErrRefused, next.N, err)
			}
			if err := r.checkTime(); err != nil {
				return err
			}
			if err := r.data.CheckStored(ctx, tx); err != nil {
				return fmt.Errorf("%w: block %d: %w", ErrRefused, next.N, err)
			}
			return insert(ctx, tx, r.tables(), false)
		})
}

// checkPhotographs refuses an item whose condition photograph is not a stored file, naming the
// item and its photographs. One query checks every distinct photograph.
func checkPhotographs(ctx context.Context, tx *sql.Tx, items []Item) error {
	var docs []Document
	var names []string
	seen := map[[32]byte]bool{}
	for i, it := range items {
		for _, p := range it.ConditionSeized.Photographs {
			if !seen[p] {
				seen[p] = true
				docs = append(docs, Document{SHA256: p})
				names = append(names, fmt.Sprintf("items[%d] photographs", i))
			}
		}
	}
	return checkStored(ctx, tx, docs, names)
}

// Rebuild fills empty cases, case_files and items tables from the ledger. It
// refuses tables that are not empty, a case block that Project refuses, and a
// case block whose signature fails auth.CheckSignature, at its saved_at, against
// the certificate registered for its actor as of that block. Nothing is written then.
func Rebuild(ctx context.Context, conn *sql.DB, roots *x509.CertPool, lists *auth.RevocationLists) error {
	tx, blocks, err := BeginRebuild(ctx, conn)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit
	if err := RebuildRegistrations(ctx, tx, blocks, roots, lists); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("cases: rebuild: commit: %w", err)
	}
	return nil
}

// WriteRegistration writes the rows of a stored case.registered block, without judging it (workflow.WriteRows).
func WriteRegistration(ctx context.Context, tx *sql.Tx, b ledger.Block) error {
	r, err := parseRegistration(b, false)
	if err != nil {
		return err
	}
	if r == nil {
		return refuse(b.N, "not a %s action", actionRegistered)
	}
	return insert(ctx, tx, r.tables(), false)
}

// BeginRebuild starts the transaction of a rebuild. It takes the ledger lock, so no block is added
// while the rows are rebuilt, refuses working tables that are not empty, and returns every block
// after ledger.CheckChain has passed. The caller must roll the transaction back or commit it.
func BeginRebuild(ctx context.Context, conn *sql.DB) (*sql.Tx, []ledger.Block, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("cases: rebuild: begin: %w", err)
	}
	blocks, err := beginRebuild(ctx, tx)
	if err != nil {
		tx.Rollback()
		return nil, nil, err
	}
	return tx, blocks, nil
}

func beginRebuild(ctx context.Context, tx *sql.Tx) ([]ledger.Block, error) {
	// Same lock as ledger saves, so no block is added while we read.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		return nil, fmt.Errorf("cases: rebuild: lock: %w", err)
	}
	var found bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM cases) OR EXISTS (SELECT 1 FROM case_files) OR EXISTS (SELECT 1 FROM items)`).Scan(&found); err != nil {
		return nil, fmt.Errorf("cases: rebuild: %w", err)
	}
	if found {
		return nil, fmt.Errorf("%w: rebuild: the case tables are not empty", ErrRefused)
	}
	blocks, err := readBlocks(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := ledger.CheckChain(blocks); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return blocks, nil
}

// RebuildRegistrations writes the rows of every case.registered block into tx, after the checks
// described at Rebuild. Package workflow calls it inside its own rebuild transaction, and then writes
// each later version of a case at its own block.
func RebuildRegistrations(ctx context.Context, tx *sql.Tx, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) error {
	t, regs, err := project(blocks, false)
	if err != nil {
		return err
	}
	if err := verifyAll(ctx, blocks, regs, roots, lists); err != nil {
		return err
	}
	return insert(ctx, tx, t, false)
}

// verifyAll checks each registration against the user history. users.VerifiedHistory has already checked every
// user block's own signature.
func verifyAll(ctx context.Context, blocks []ledger.Block, regs []*registration, roots *x509.CertPool, lists *auth.RevocationLists) error {
	h, err := users.VerifiedHistory(ctx, blocks, roots, lists)
	if err != nil {
		return fmt.Errorf("%w: users: %w", ErrRefused, err)
	}
	for _, r := range regs {
		if err := r.verify(ctx, h, roots, lists); err != nil {
			return err
		}
	}
	return nil
}

// verify judges a registration that is already saved, from the blocks alone: its actor was an active io at this
// block, with the certificate registered for it just before, the signature passes auth.CheckSignature, and the
// signed time is near the saving. An error that wraps auth.ErrNoCurrentList or ledger.ErrClockSkew means that
// only that check failed.
func (r *registration) verify(ctx context.Context, h users.History, roots *x509.CertPool, lists *auth.RevocationLists) error {
	u, ok := h.At(r.n, r.actor)
	if !ok || !u.Active || string(u.Role) != r.role {
		return fmt.Errorf("%w: %w", auth.ErrSigner, refuse(r.n, "%s was not an active io at this block", r.actor))
	}
	err := auth.CheckSignature(ctx, lists, r.signature, r.env.Content, roots, u.CertSHA256, r.env.SavedAt)
	if err != nil {
		err = fmt.Errorf("%w: block %d: signature: %w", ErrRefused, r.n, err)
		if !errors.Is(err, auth.ErrNoCurrentList) {
			return err
		}
	}
	if late := r.checkTime(); late != nil {
		return late
	}
	return err
}

// CheckRegistration judges one saved case.registered block, as Rebuild does (see verify). h is the user history
// before it. It does not look for the files the block names.
func CheckRegistration(ctx context.Context, b ledger.Block, h users.History, roots *x509.CertPool, lists *auth.RevocationLists) error {
	r, err := parseRegistration(b, false)
	if err != nil {
		return err
	}
	if r == nil {
		return refuse(b.N, "not a %s action", actionRegistered)
	}
	return r.verify(ctx, h, roots, lists)
}

func readBlocks(ctx context.Context, tx *sql.Tx) ([]ledger.Block, error) {
	rows, err := tx.QueryContext(ctx, `SELECT n, coalesce(case_ref, ''), coalesce(case_seq, 0), action_id, alg, code, envelope FROM ledger_blocks ORDER BY n`)
	if err != nil {
		return nil, fmt.Errorf("cases: read blocks: %w", err)
	}
	defer rows.Close()
	var blocks []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		if err := rows.Scan(&b.N, &b.CaseRef, &b.CaseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			return nil, fmt.Errorf("cases: read blocks: %w", err)
		}
		copy(b.Code[:], code)
		blocks = append(blocks, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("cases: read blocks: %w", err)
	}
	return blocks, nil
}

// What a new version of a case does with a row that is already there. A first registration has none of these,
// so a second one of the same case fails.
const (
	replaceCase = ` ON CONFLICT (case_ref) DO UPDATE SET (registered_on, unit, io, offence, exam_required, fir_no, fir_date,
		gd_no, gd_date, order_no, order_date, police_station, sections, court, pending_before_2024_07_01, due_date,
		due_reason, priority_requested, priority_reason, priority_approved, status, last_block) =
		(EXCLUDED.registered_on, EXCLUDED.unit, EXCLUDED.io, EXCLUDED.offence, EXCLUDED.exam_required, EXCLUDED.fir_no,
		EXCLUDED.fir_date, EXCLUDED.gd_no, EXCLUDED.gd_date, EXCLUDED.order_no, EXCLUDED.order_date,
		EXCLUDED.police_station, EXCLUDED.sections, EXCLUDED.court, EXCLUDED.pending_before_2024_07_01,
		EXCLUDED.due_date, EXCLUDED.due_reason, EXCLUDED.priority_requested, EXCLUDED.priority_reason,
		EXCLUDED.priority_approved, EXCLUDED.status, EXCLUDED.last_block)`
	keepFile    = ` ON CONFLICT (case_ref, sha256) DO NOTHING`
	replaceItem = ` ON CONFLICT (case_ref, mark) DO UPDATE SET (type, make, model, colour, serial_no, imei, uin, uid, mac,
		cloud_id, type_fields, seal_no, seized_on, seized_place, seized_by, condition_seized, condition_arrived,
		condition_resealed, lock_held, status, analyst, new_seal_no, kept_reason, last_block) =
		(EXCLUDED.type, EXCLUDED.make, EXCLUDED.model, EXCLUDED.colour, EXCLUDED.serial_no, EXCLUDED.imei, EXCLUDED.uin,
		EXCLUDED.uid, EXCLUDED.mac, EXCLUDED.cloud_id, EXCLUDED.type_fields, EXCLUDED.seal_no, EXCLUDED.seized_on,
		EXCLUDED.seized_place, EXCLUDED.seized_by, EXCLUDED.condition_seized, EXCLUDED.condition_arrived,
		EXCLUDED.condition_resealed, EXCLUDED.lock_held, EXCLUDED.status, EXCLUDED.analyst, EXCLUDED.new_seal_no,
		EXCLUDED.kept_reason, EXCLUDED.last_block)`
)

// insert writes the rows. Register, Rebuild and WriteResubmission use it; again is true for the last, which
// replaces the rows that are there.
func insert(ctx context.Context, tx *sql.Tx, t Tables, again bool) error {
	onCase, onFile, onItem := "", "", ""
	if again {
		onCase, onFile, onItem = replaceCase, keepFile, replaceItem
	}
	for _, c := range t.Cases {
		d := c.Details
		firNo, firDate := refValues(d.FIR)
		gdNo, gdDate := refValues(d.GD)
		orderNo, orderDate := refValues(d.Order)
		var dueDate, dueReason any
		if d.DueDate != nil {
			dueDate, dueReason = *d.DueDate, d.DueReason
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO cases (case_ref, registered_on, unit, io, offence, exam_required, fir_no, fir_date, gd_no, gd_date,
			   order_no, order_date, police_station, sections, court, pending_before_2024_07_01, due_date, due_reason,
			   priority_requested, priority_reason, priority_approved, status, last_block)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, NULL, $21, $22)`+onCase,
			c.CaseRef, d.RegisteredOn, d.Unit, c.IO, d.Offence, d.ExamRequired, firNo, firDate, gdNo, gdDate,
			orderNo, orderDate, d.PoliceStation, d.Sections, d.Court, d.PendingBefore20240701, dueDate, dueReason,
			d.PriorityRequested, d.PriorityReason, c.Status, c.LastBlock)
		if err != nil {
			return fmt.Errorf("cases: write case %s: %w", c.CaseRef, err)
		}
	}
	for _, f := range t.Files {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO case_files (case_ref, mark, sha256, alg, kind, name) VALUES ($1, $2, $3, $4, $5, $6)`+onFile,
			f.CaseRef, nullText(f.Mark), f.Document.SHA256[:], f.Document.Alg, f.Document.Kind, f.Document.Name)
		if err != nil {
			return fmt.Errorf("cases: write document of %s: %w", f.CaseRef, err)
		}
	}
	for _, r := range t.Items {
		it := r.Item
		typeFields, err := json.Marshal(it.TypeFields) // map keys are sorted: one stable form
		if err != nil {
			return fmt.Errorf("cases: write item %s/%s: %w", r.CaseRef, it.Mark, err)
		}
		condition, err := json.Marshal(ConditionJSON(it.ConditionSeized))
		if err != nil {
			return fmt.Errorf("cases: write item %s/%s: %w", r.CaseRef, it.Mark, err)
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO items (case_ref, mark, type, make, model, colour, serial_no, imei, uin, uid, mac, cloud_id, type_fields,
			   seal_no, seized_on, seized_place, seized_by, condition_seized, condition_arrived, condition_resealed,
			   lock_held, status, analyst, new_seal_no, kept_reason, last_block)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14, $15, $16, $17, $18::jsonb,
			   NULL, NULL, $19, $20, NULL, NULL, NULL, $21)`+onItem,
			r.CaseRef, it.Mark, it.Type, nullText(it.Make), nullText(it.Model), nullText(it.Colour), nullText(it.SerialNo),
			nullText(it.IMEI), nullText(it.UIN), nullText(it.UID), nullText(it.MAC), nullText(it.CloudID), string(typeFields),
			it.SealNo, it.SeizedAt, it.SeizedPlace, it.SeizedBy, string(condition),
			it.LockHeld, r.Status, r.LastBlock)
		if err != nil {
			return fmt.Errorf("cases: write item %s/%s: %w", r.CaseRef, it.Mark, err)
		}
	}
	return nil
}

func refValues(r *Ref) (no, date any) {
	if r == nil {
		return nil, nil
	}
	return r.No, r.Date
}

func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ConditionJSON is the stored form of a condition (condition_seized and condition_arrived): fixed field names, photographs as {alg, sha256} objects.
func ConditionJSON(c Condition) any {
	type photo struct {
		Alg    string `json:"alg"`
		SHA256 string `json:"sha256"`
	}
	photos := make([]photo, len(c.Photographs))
	for i, p := range c.Photographs {
		photos[i] = photo{"SHA-256", hex.EncodeToString(p[:])}
	}
	return struct {
		Power       string  `json:"power"`
		Isolation   string  `json:"isolation"`
		Battery     *int    `json:"battery,omitempty"`
		Damage      string  `json:"damage,omitempty"`
		SIMPresent  *bool   `json:"sim_present,omitempty"`
		CardPresent *bool   `json:"card_present,omitempty"`
		Photographs []photo `json:"photographs"`
	}{c.Power, c.Isolation, c.Battery, c.Damage, c.SIMPresent, c.CardPresent, photos}
}
