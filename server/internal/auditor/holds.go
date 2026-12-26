package auditor

// The holds (FR-ALR-01, FR-ALR-03, SDS §3.6 check 7, §7). Only the Auditor's own checks place one; nothing that
// the main server says does. (A receipt that the main server shows is this server's own signature, not its word.) A hold is one incident, numbered by an alert.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// ErrHeld means that the block is of a case on hold, or that the whole ledger is held: it is stored, it gets no
// receipt until the release and it raises an alert (SDS §3.6 check 7).
var ErrHeld = errors.New("auditor: on hold, the block is kept without a receipt")

const (
	alertHeldBlock = "held_block" // a block kept without a receipt
	alertRefused   = "refused"    // a block that checks 1 to 5 refuse
	alertRestored  = "restored"   // this server was restored from a backup

	// wholeLedger is the case number of a hold of everything.
	wholeLedger = ""
)

// Hold is the hold of one case, or with CaseRef "" of the whole ledger. Released is zero while it lasts. Alert is
// the number of the alert, and of its incident: one finding in two cases gives two holds of one incident. Ended
// is set when it ended by itself (D-74): it refuses nothing, and still waits for the two signatures of a release.
type Hold struct {
	Alert    int64
	CaseRef  string
	Since    time.Time
	Released time.Time
	Ended    time.Time
}

// lifted is when the hold stopped refusing work; zero while it does.
func (h Hold) lifted() time.Time {
	if h.Ended.IsZero() {
		return h.Released
	}
	return h.Ended
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readHolds(ctx context.Context, q querier) ([]Hold, error) {
	var out []Hold
	err := each(ctx, q, func(rows *sql.Rows) error {
		var h Hold
		var released, ended sql.NullTime
		if err := rows.Scan(&h.Alert, &h.CaseRef, &h.Since, &released, &ended); err != nil {
			return err
		}
		h.Since = h.Since.UTC()
		if released.Valid {
			h.Released = released.Time.UTC()
		}
		if ended.Valid {
			h.Ended = ended.Time.UTC()
		}
		out = append(out, h)
		return nil
	}, `SELECT h.alert_no, h.case_ref, h.since, r.time, e.time FROM public.holds h
		LEFT JOIN public.releases r ON r.alert_no = h.alert_no AND r.case_ref = h.case_ref
		LEFT JOIN public.hold_ends e ON e.alert_no = h.alert_no AND e.case_ref = h.case_ref
		ORDER BY h.since, h.alert_no, h.case_ref`)
	if err != nil {
		return nil, fmt.Errorf("auditor: read holds: %w", err)
	}
	return out, nil
}

// Holds returns every hold, the oldest first.
func (a *Auditor) Holds(ctx context.Context) ([]Hold, error) { return readHolds(ctx, a.conn) }

// heldScopes is what is on hold now: case numbers, and "" for the whole ledger, sorted.
func heldScopes(ctx context.Context, q querier) ([]string, error) {
	holds, err := readHolds(ctx, q)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, h := range holds {
		if h.lifted().IsZero() {
			out = append(out, h.CaseRef)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// scope is what a difference holds (SDS §7, D-54): a changed case row or an older record holds its case. A
// changed user, the newest record of the ledger (number newest), a record whose rows cannot be worked out and a
// fault of the Auditor's own copy hold everything.
func scope(d Difference, newest int64) string {
	if d.Table == tableCopy || d.Field == fieldRecord || d.Table == tableBlocks && d.Field != fieldSignature && d.Block >= newest {
		return wholeLedger
	}
	return d.Case
}

// place puts a hold on every scope of the differences that has none, all under the alert of the check that found
// them: they are one incident. tx holds lockRows.
func (a *Auditor) place(ctx context.Context, tx *sql.Tx, diffs []Difference, alert, newest int64) error {
	held, err := heldScopes(ctx, tx)
	if err != nil {
		return err
	}
	scopes, err := scopesOf(ctx, tx, diffs, newest)
	if err != nil {
		return err
	}
	for _, s := range scopes {
		if slices.Contains(held, s) {
			continue
		}
		held = append(held, s)
		// A check that finds again exactly what an earlier alert named gives that alert. If its hold of this scope
		// has been released, what is found now is a new incident.
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.holds WHERE alert_no = $1 AND case_ref = $2)`,
			alert, s).Scan(&used); err != nil {
			return fmt.Errorf("auditor: place a hold: %w", err)
		}
		if used {
			if alert, err = a.insertAlert(ctx, tx, AlertMismatch, diffs); err != nil {
				return err
			}
		}
		if err := a.insertHold(ctx, tx, alert, s); err != nil {
			return err
		}
	}
	return nil
}

// maxCaseHolds is the most cases that one finding holds one by one.
const maxCaseHolds = 50

// scopesOf is what the differences of one finding hold, each scope once. A difference can name any text as its
// case: one that is no case number, or a case of which the Auditor holds no block, holds the whole ledger. So do
// more than maxCaseHolds cases at once, as one hold (M6 A5).
func scopesOf(ctx context.Context, tx *sql.Tx, diffs []Difference, newest int64) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, d := range diffs {
		s := scope(d, newest)
		if seen[s] {
			continue
		}
		seen[s] = true
		if s != wholeLedger {
			known := false
			if cases.ValidRef(s) {
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.blocks WHERE case_ref = $1)`, s).
					Scan(&known); err != nil {
					return nil, fmt.Errorf("auditor: place a hold: %w", err)
				}
			}
			if !known {
				s = wholeLedger
			}
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if len(out) > maxCaseHolds {
		return []string{wholeLedger}, nil
	}
	return out, nil
}

// insertHold places one hold.
func (a *Auditor) insertHold(ctx context.Context, tx *sql.Tx, alert int64, caseRef string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.holds (alert_no, case_ref, since, after_check)
		VALUES ($1, $2, $3, (SELECT coalesce(max(id), 0) FROM public.checks))`, alert, caseRef, a.now().UTC()); err != nil {
		return fmt.Errorf("auditor: place a hold: %w", err)
	}
	log.Printf("cms-auditor: alert %d: hold on %s", alert, scopeName(caseRef))
	return nil
}

func scopeName(caseRef string) string {
	if caseRef == wholeLedger {
		return "the whole ledger"
	}
	return fmt.Sprintf("case %q", caseRef)
}

func (a *Auditor) insertAlert(ctx context.Context, tx *sql.Tx, kind string, diffs []Difference) (no int64, err error) {
	detail, err := json.Marshal(diffs)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
		VALUES ($1, $2, $3, (SELECT coalesce(max(id), 0) FROM public.checks)) RETURNING alert_no`,
		a.now().UTC(), kind, string(detail)).Scan(&no)
	if err != nil {
		return 0, fmt.Errorf("auditor: store the alert: %w", err)
	}
	return no, nil
}

// alertOnce stores an alert of the kind about one block, unless the same one is stored.
func (a *Auditor) alertOnce(ctx context.Context, tx *sql.Tx, kind string, d Difference) error {
	detail, err := json.Marshal([]Difference{d})
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
		SELECT $1::timestamptz, $2::text, $3::text, (SELECT coalesce(max(id), 0) FROM public.checks)
		WHERE NOT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $2::text AND detail = $3::text)`,
		a.now().UTC(), kind, string(detail))
	if err != nil {
		return fmt.Errorf("auditor: store the alert: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("auditor: store the alert: %w", err)
	}
	if n > 0 {
		log.Printf("cms-auditor: alert: block %d: %s (%s)", d.Block, kind, d.Field)
	}
	return nil
}

// refusedAlert raises the alert for a block that checks 1 to 5 refuse: one alert for one block, however often it
// is sent. It places no hold (D-54); the comparison holds what it finds on the main server itself.
func (a *Auditor) refusedAlert(ctx context.Context, envelope []byte, check int) error {
	sum := sha256.Sum256(envelope)
	d := Difference{Table: tableBlocks, What: whatAdded, Field: fmt.Sprintf("check %d", check), Found: hex.EncodeToString(sum[:])}
	if e, err := ledger.ParseEnvelope(envelope); err == nil {
		d.Block = e.N
		d.Case, _, _ = ledger.ReadContent(e.Content) // the envelope parsed, so the content reads
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auditor: alert for a refused block: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	if err := a.alertOnce(ctx, tx, alertRefused, d); err != nil {
		return err
	}
	return tx.Commit()
}

// onHold is check 7: whether block b gets no receipt now. noCase are the blocks of no case before it. The hold
// blocks themselves, and replacing the certificate of the Auditor or the Lab Manager, pass.
func onHold(ctx context.Context, tx *sql.Tx, noCase []ledger.Block, b ledger.Block, e ledger.Envelope) (bool, error) {
	held, err := heldScopes(ctx, tx)
	if err != nil {
		return false, err
	}
	whole := slices.Contains(held, wholeLedger)
	if !whole && (b.CaseRef == "" || !slices.Contains(held, b.CaseRef)) {
		return false, nil
	}
	if isSystemAction(actionName(e.Content)) {
		return false, nil
	}
	if b.CaseRef == "" {
		replaces, err := users.ReplacesOversightCert(noCase, e.Content)
		return !replaces, err
	}
	return true, nil
}

func actionName(content []byte) string {
	var c struct {
		Action string `json:"action"`
	}
	if json.Unmarshal(content, &c) != nil {
		return ""
	}
	return c.Action
}

// isSystemAction tells the blocks that this server makes itself: those of a hold, of a maintenance window and of
// the monthly comparison of the clock.
func isSystemAction(action string) bool {
	return serverSigned(action) || action == actionRestored || action == actionReleased || isWindowAction(action) ||
		action == actionClockCompared || action == ledger.ActionKeyChanged
}

const (
	actionHoldPlaced = "hold.placed"
	actionRestored   = "incident.restored"
	actionReleased   = "hold.released"
	// actionHoldEnded says that the hold ended by itself (D-74). It is no release.
	actionHoldEnded = "hold.ended"
)

// serverSigned tells the hold blocks that this server signs with its own key and no officer signs.
func serverSigned(action string) bool { return action == actionHoldPlaced || action == actionHoldEnded }
