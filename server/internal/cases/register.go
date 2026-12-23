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

// ValidRef reports whether s has the form of a case reference, such as 311/2026 (D-13).
func ValidRef(s string) bool { return caseRefPattern.MatchString(s) }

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
// file. The rows are written in the block's transaction, and so is what each of also writes.
func Register(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists, also ...ledger.CheckFunc) (ledger.Block, error) {
	return ledger.AppendChecked(ctx, conn, s, savedAt, ledger.Then(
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
			if err := auth.CheckSignature(ctx, lists.In(tx), r.signature, r.env.Content, roots, cert, savedAt); err != nil {
				return fmt.Errorf("%w: block %d: signature: %w", ErrRefused, next.N, err)
			}
			if err := r.checkTime(); err != nil {
				return err
			}
			if err := r.data.CheckStored(ctx, tx); err != nil {
				return fmt.Errorf("%w: block %d: %w", ErrRefused, next.N, err)
			}
			return insert(ctx, tx, r.tables(), false)
		}, also...))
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

// insert writes the rows. Register, a rebuild and WriteResubmission use it; again is true for the last, which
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
