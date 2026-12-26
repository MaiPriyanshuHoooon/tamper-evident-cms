package auditor

// The incident of a hold, and the blocks that record it and end it (FR-ALR-04, FR-AUD-13, SDS §7, ADR-013).
// Their content is made here. A hold block is received only when it is one that was made and signed here, so
// that the main server can neither place nor lift a hold.

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// serverName and serverRole are who hold.placed and hold.ended name: the Auditor server itself, not an officer.
const (
	serverName = users.ServerName
	serverRole = "auditor_server"
)

// Incident is what was found for one hold, and what the Auditor wrote about it. The texts are empty until then.
type Incident struct {
	Alert       int64
	CaseRef     string // "" is the whole ledger
	Began       time.Time
	Differences []Difference
	Account     string // the database account that made the change
	Session     string
	Cause       string
	Restoration string
}

// Record is what the Auditor writes about an incident. Cause and Restoration are required.
type Record struct{ Account, Session, Cause, Restoration string }

// refusedf is a refusal of something asked about a hold.
func refusedf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRefused, fmt.Sprintf(format, args...))
}

// holdsOf returns the holds of one incident, by case number; at least one.
func holdsOf(ctx context.Context, q querier, alert int64) ([]Hold, error) {
	holds, err := readHolds(ctx, q)
	if err != nil {
		return nil, err
	}
	holds = slices.DeleteFunc(holds, func(h Hold) bool { return h.Alert != alert })
	if len(holds) == 0 {
		return nil, refusedf("alert %d has no hold", alert)
	}
	return holds, nil
}

// lasting returns the holds of one incident that still last; at least one.
func lasting(ctx context.Context, q querier, alert int64) ([]Hold, error) {
	holds, err := holdsOf(ctx, q, alert)
	if err != nil {
		return nil, err
	}
	holds = slices.DeleteFunc(holds, func(h Hold) bool { return !h.Released.IsZero() })
	if len(holds) == 0 {
		return nil, refusedf("the hold of alert %d has ended", alert)
	}
	return holds, nil
}

func holdOf(ctx context.Context, q querier, alert int64, caseRef string) (Hold, error) {
	holds, err := holdsOf(ctx, q, alert)
	if err != nil {
		return Hold{}, err
	}
	for _, h := range holds {
		if h.CaseRef == caseRef {
			return h, nil
		}
	}
	return Hold{}, refusedf("alert %d has no hold on %s", alert, scopeName(caseRef))
}

// newestRecord returns the record of the alert that counts, and its number; 0 when none is written.
func (a *Auditor) newestRecord(ctx context.Context, q execer, alert int64) (r Record, id int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT id, account, session, cause, restoration FROM public.incident_records
		WHERE alert_no = $1 ORDER BY id DESC LIMIT 1`, alert).Scan(&id, &r.Account, &r.Session, &r.Cause, &r.Restoration)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, 0, nil
	}
	if err != nil {
		return Record{}, 0, fmt.Errorf("auditor: read the incident record: %w", err)
	}
	return r, id, nil
}

// Incident returns the incident of the alert. When it holds several cases, CaseRef is the first that is still
// held and Differences are those of all of them.
func (a *Auditor) Incident(ctx context.Context, alert int64) (Incident, error) {
	holds, err := holdsOf(ctx, a.conn, alert)
	if err != nil {
		return Incident{}, err
	}
	h := holds[0]
	for _, x := range holds {
		if x.Released.IsZero() {
			h = x
			break
		}
	}
	var detail string
	if err := a.conn.QueryRowContext(ctx, `SELECT detail FROM public.alerts WHERE alert_no = $1`, alert).Scan(&detail); err != nil {
		return Incident{}, fmt.Errorf("auditor: read the alert: %w", err)
	}
	var diffs []Difference
	if err := json.Unmarshal([]byte(detail), &diffs); err != nil {
		return Incident{}, fmt.Errorf("auditor: read the alert: %w", err)
	}
	if !slices.ContainsFunc(holds, func(h Hold) bool { return h.CaseRef == wholeLedger }) {
		diffs = slices.DeleteFunc(diffs, func(d Difference) bool {
			return !slices.ContainsFunc(holds, func(h Hold) bool { return h.CaseRef == d.Case })
		})
	}
	r, _, err := a.newestRecord(ctx, a.conn, alert)
	if err != nil {
		return Incident{}, err
	}
	return Incident{Alert: alert, CaseRef: h.CaseRef, Began: h.Since, Differences: diffs,
		Account: r.Account, Session: r.Session, Cause: r.Cause, Restoration: r.Restoration}, nil
}

// officer returns the record of an active user with the role, from the Auditor's own blocks.
func (a *Auditor) officer(ctx context.Context, q querier, id string, role auth.Role) (users.User, error) {
	u, known, err := a.userNow(ctx, q, id)
	if err != nil {
		return users.User{}, err
	}
	if !known || !u.Active || u.Role != role {
		return users.User{}, refusedf("%q is not an active %s", id, role)
	}
	return u, nil
}

// RecordIncident stores what the Auditor by writes about the incident. A later record takes the place of an
// earlier one; what was signed over the earlier one no longer counts.
func (a *Auditor) RecordIncident(ctx context.Context, alert int64, by string, r Record) error {
	if _, err := lasting(ctx, a.conn, alert); err != nil {
		return err
	}
	if _, err := a.officer(ctx, a.conn, by, auth.Auditor); err != nil {
		return err
	}
	if strings.TrimSpace(r.Cause) == "" || strings.TrimSpace(r.Restoration) == "" {
		return refusedf("the cause and the restoration must be written")
	}
	if _, err := a.conn.ExecContext(ctx, `INSERT INTO public.incident_records
		(alert_no, written_by, account, session, cause, restoration, time) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		alert, by, r.Account, r.Session, r.Cause, r.Restoration, a.now().UTC()); err != nil {
		return fmt.Errorf("auditor: store the incident record: %w", err)
	}
	return nil
}

// restored tells why the hold h may not be ended yet, or nil: a full check made since the hold must have
// finished, and neither it nor any check after it may still find the difference. A hold of the whole ledger
// wants them clean; a hold of a case wants nothing left of that case, and each of its evidence files good when it
// was read last. A fault of the Auditor's own copy stops every release (FR-AUD-13).
func (a *Auditor) restored(ctx context.Context, q reader, h Hold) error {
	var full int64
	err := q.QueryRowContext(ctx, `SELECT c.id FROM public.checks c JOIN public.holds h ON h.alert_no = $1 AND h.case_ref = $2
		WHERE c.kind = $3 AND c.id > h.after_check ORDER BY c.id DESC LIMIT 1`, h.Alert, h.CaseRef, kindFull).Scan(&full)
	if errors.Is(err, sql.ErrNoRows) {
		return refusedf("no full check has finished since the hold")
	}
	if err != nil {
		return fmt.Errorf("auditor: read the checks: %w", err)
	}
	err = each(ctx, q, func(rows *sql.Rows) error {
		var detail string
		if err := rows.Scan(&detail); err != nil {
			return err
		}
		var diffs []Difference
		if err := json.Unmarshal([]byte(detail), &diffs); err != nil {
			return err
		}
		if slices.ContainsFunc(diffs, func(d Difference) bool {
			if forGood(d) {
				return false // it can never be put right, so it stops no release (D-62)
			}
			return h.CaseRef == wholeLedger || d.Case == h.CaseRef || d.Table == tableCopy
		}) {
			return refusedf("a check since the restore still finds a difference")
		}
		return nil
	}, `SELECT al.detail FROM public.checks c JOIN public.alerts al ON al.alert_no = c.alert_no WHERE c.id >= $1`, full)
	if err != nil || h.CaseRef == wholeLedger {
		return err
	}
	return a.filesGood(ctx, q, h.CaseRef)
}

// filesGood refuses while a file that the case names was not good when it was read last.
func (a *Auditor) filesGood(ctx context.Context, q querier, caseRef string) error {
	blocks, err := blocksIn(ctx, q, `case_ref = $1 ORDER BY case_seq`, caseRef)
	if err != nil {
		return err
	}
	shas, err := workflow.NamedFiles(blocks)
	if err != nil {
		return fmt.Errorf("auditor: the files of case %q: %w", caseRef, err)
	}
	last, err := lastChecks(ctx, q, false)
	if err != nil {
		return err
	}
	for _, sha := range shas {
		if l, read := last[hex.EncodeToString(sha[:])]; read && l.result != resultOK {
			return refusedf("an evidence file of the case is still %s", l.result)
		}
	}
	return nil
}

const (
	// limit: a signed record holds at most this many differences, each value cut to this many characters. The
	// alert itself holds all of them.
	maxSignedDifferences = 100
	maxSignedValue       = 200
)

// signedDifferences lists, for the content that the officers sign (FR-ALR-04), what the alert of the hold found of its
// case, and the files of the case that were found bad after it.
func (a *Auditor) signedDifferences(ctx context.Context, h Hold) (list []any, more int64, err error) {
	err = each(ctx, a.conn, func(rows *sql.Rows) error {
		var detail string
		if err := rows.Scan(&detail); err != nil {
			return err
		}
		var diffs []Difference
		if err := json.Unmarshal([]byte(detail), &diffs); err != nil {
			return err
		}
		for _, d := range diffs {
			switch {
			case h.CaseRef != wholeLedger && d.Case != h.CaseRef:
			case len(list) == maxSignedDifferences:
				more++
			default:
				one := map[string]any{"table": d.Table, "case": cut(d.Case), "key": cut(d.Key), "field": cut(d.Field),
					"what": d.What, "right": cut(d.Right), "found": cut(d.Found)}
				if d.Block != 0 { // only a difference of the ledger copy itself names a block
					one["ledger_block"] = d.Block
				}
				list = append(list, one)
			}
		}
		return nil
	}, `SELECT detail FROM public.alerts WHERE alert_no = $1 OR kind = $2 AND alert_no > $1 ORDER BY alert_no`,
		h.Alert, AlertFile)
	if err != nil {
		return nil, 0, fmt.Errorf("auditor: read the alert: %w", err)
	}
	if list == nil {
		list = []any{}
	}
	return list, more, nil
}

func cut(s string) string {
	if r := []rune(s); len(r) > maxSignedValue {
		return string(r[:maxSignedValue]) + "..."
	}
	return s
}

// Prepare makes the content of incident.restored or hold.released for the incident, to be signed. by is the
// Auditor who signs first. It is refused until the record is written and the difference is gone.
func (a *Auditor) Prepare(ctx context.Context, alert int64, action, by string) ([]byte, error) {
	if action != actionRestored && action != actionReleased {
		return nil, refusedf("%q is not prepared here", action)
	}
	holds, err := lasting(ctx, a.conn, alert)
	if err != nil {
		return nil, err
	}
	u, err := a.officer(ctx, a.conn, by, auth.Auditor)
	if err != nil {
		return nil, err
	}
	r, record, err := a.newestRecord(ctx, a.conn, alert)
	if err != nil {
		return nil, err
	}
	if record == 0 {
		return nil, refusedf("the incident record is not written")
	}
	h, err := a.nextHold(ctx, holds, action)
	if err != nil {
		return nil, err
	}
	data := map[string]any{
		"alert_no": alert, "since": h.Since.Format(time.RFC3339), "account": r.Account, "session": r.Session,
		"cause": r.Cause, "restoration": r.Restoration,
	}
	// The signatures that follow a hold that ended by itself say so, and lift nothing on the main server (D-74).
	if !h.Ended.IsZero() {
		data["hold_ended"] = h.Ended.Format(time.RFC3339)
	}
	diffs, more, err := a.signedDifferences(ctx, h)
	if err != nil {
		return nil, err
	}
	data["differences"] = diffs
	if more > 0 {
		data["more_differences"] = more
	}
	// Both officers sign the number of blocks and the root of a checkpoint, to compare them with the copy of
	// that checkpoint on removable media (ADR-013 #16).
	if h.CaseRef == wholeLedger {
		// After a restore the main server holds receipts for records that this server lacks until they are sent
		// again (ADR-034). The number would be too small.
		n, err := a.lastBlock(ctx)
		if err != nil {
			return nil, fmt.Errorf("auditor: read the newest block: %w", err)
		}
		held, err := unheld(ctx, a.conn)
		if err != nil {
			return nil, fmt.Errorf("auditor: read the records that have not arrived: %w", err)
		}
		if held > n {
			return nil, refusedf("the main server holds records up to number %d that have not arrived here; try again when they have", held)
		}
		var size int64
		var root []byte
		if err := a.conn.QueryRowContext(ctx, `SELECT size, root FROM public.checkpoints ORDER BY id DESC LIMIT 1`).
			Scan(&size, &root); err != nil {
			return nil, fmt.Errorf("auditor: read the last checkpoint: %w", err)
		}
		data["blocks"], data["root"] = size, hex.EncodeToString(root)
	}
	_, content, err := a.prepare(ctx, a.conn, subject{alert: h.Alert, caseRef: h.CaseRef, record: record}, action,
		string(u.UserID), string(u.Role), data)
	return content, err
}

// nextHold picks, of the holds of one incident, the first whose difference is gone and which does not already
// wait with a signed block of the action.
//
// limit: an incident that holds several cases releases them one after the other, each with its own two
// signatures.
func (a *Auditor) nextHold(ctx context.Context, holds []Hold, action string) (Hold, error) {
	var refused error
	for _, h := range holds {
		err := a.restored(ctx, a.conn, h)
		if err == nil {
			var p prepared
			var known, current bool
			if p, known, err = a.newestPrepared(ctx, h, action); err == nil && known && p.complete() {
				if current, err = a.current(ctx, a.conn, p); err == nil && current && len(holds) > 1 {
					err = refusedf("the block for %s waits to be saved", scopeName(h.CaseRef))
				}
			}
		}
		if err == nil {
			return h, nil
		}
		if !errors.Is(err, ErrRefused) {
			return Hold{}, err
		}
		refused = err
	}
	return Hold{}, refused
}

type execer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// reader is what reads stored rows: the pool, or the transaction the caller holds. A caller that holds one reads
// in it, so that it does not wait for a second connection while it keeps one.
type reader interface {
	querier
	execer
}

// subject is what a prepared content is about: the hold of an alert, or a maintenance window. record is the
// incident record a release was made from.
type subject struct {
	alert   int64
	caseRef string
	window  int64
	clock   int64 // a clock record
	record  int64
}

func orNull(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: n != 0} }

// prepare builds the content of a block of this server's own making and stores it.
func (a *Auditor) prepare(ctx context.Context, q execer, of subject, action, actor, role string,
	data map[string]any) (id int64, content []byte, err error) {
	actionID, err := ledger.NewID()
	if err != nil {
		return 0, nil, fmt.Errorf("auditor: prepare %s: %w", action, err)
	}
	content, err = ledger.Content{Action: action, Actor: actor, Case: of.caseRef, Data: data, ID: actionID, Role: role,
		Time: a.now().UTC().Truncate(time.Second)}.Bytes()
	if err != nil {
		return 0, nil, fmt.Errorf("auditor: prepare %s: %w", action, err)
	}
	err = q.QueryRowContext(ctx, `INSERT INTO public.prepared (alert_no, case_ref, action, action_id, content, record, window_id,
			clock_record, time) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		orNull(of.alert), of.caseRef, action, actionID, content, orNull(of.record), orNull(of.window), orNull(of.clock),
		a.now().UTC()).Scan(&id)
	if err != nil {
		return 0, nil, fmt.Errorf("auditor: prepare %s: %w", action, err)
	}
	return id, content, nil
}

// prepared is one stored content of a hold block, with its signatures in order.
type prepared struct {
	id         int64
	alert      int64
	caseRef    string
	action     string
	actionID   string
	content    []byte
	record     int64
	window     int64
	clock      int64
	signatures []ledger.Signature
}

// complete tells whether the block has every signature it needs.
func (p prepared) complete() bool {
	if p.action == actionReleased || isWindowAction(p.action) || p.action == ledger.ActionKeyChanged {
		return len(p.signatures) == 2
	}
	return len(p.signatures) == 1
}

// readPrepared returns the newest stored content that matches where, or false.
func (a *Auditor) readPrepared(ctx context.Context, q reader, where string, args ...any) (prepared, bool, error) {
	var p prepared
	var record sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT id, coalesce(alert_no, 0), case_ref, action, action_id, content, record,
		coalesce(window_id, 0), coalesce(clock_record, 0) FROM public.prepared WHERE `+where+` ORDER BY id DESC LIMIT 1`, args...).
		Scan(&p.id, &p.alert, &p.caseRef, &p.action, &p.actionID, &p.content, &record, &p.window, &p.clock)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return p, false, fmt.Errorf("auditor: read a prepared block: %w", err)
	}
	p.record = record.Int64
	err = each(ctx, q, func(rows *sql.Rows) error {
		var raw string
		var s ledger.Signature
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			return err
		}
		p.signatures = append(p.signatures, s)
		return nil
	}, `SELECT signature FROM public.prepared_signatures WHERE prepared = $1 ORDER BY position`, p.id)
	if err != nil {
		return p, false, fmt.Errorf("auditor: read the signatures: %w", err)
	}
	return p, true, nil
}

// newestPrepared returns the newest content of the action for the hold, or false.
func (a *Auditor) newestPrepared(ctx context.Context, h Hold, action string) (prepared, bool, error) {
	return a.readPrepared(ctx, a.conn, `alert_no = $1 AND case_ref = $2 AND action = $3`, h.Alert, h.CaseRef, action)
}

// current tells whether p still counts: it was made from the incident record that now counts, and whoever signed
// it is still an active officer of the role. The main server saves no block of one who was switched off.
func (a *Auditor) current(ctx context.Context, q reader, p prepared) (bool, error) {
	_, record, err := a.newestRecord(ctx, q, p.alert)
	if err != nil || p.record != record {
		return false, err
	}
	if p.action == actionReleased {
		// A release made before the hold ended by itself would lift on the main server a hold placed since.
		h, err := holdOf(ctx, q, p.alert, p.caseRef)
		if err != nil {
			return false, err
		}
		var made struct {
			Data struct {
				Ended string `json:"hold_ended"`
			} `json:"data"`
		}
		if err := json.Unmarshal(p.content, &made); err != nil {
			return false, fmt.Errorf("auditor: read the prepared content: %w", err)
		}
		if (made.Data.Ended != "") == h.Ended.IsZero() {
			return false, nil
		}
	}
	err = a.signersStand(ctx, q, p)
	if errors.Is(err, ErrRefused) {
		return false, nil
	}
	return err == nil, err
}

// signersStand refuses p when one who signed it is no longer an active officer of the role: an Auditor first,
// then the Lab Manager.
func (a *Auditor) signersStand(ctx context.Context, q reader, p prepared) error {
	for i, s := range p.signatures {
		role := auth.Auditor
		if i == 1 {
			role = auth.LabManager
		}
		if _, err := a.officer(ctx, q, s.By, role); err != nil {
			return err
		}
	}
	return nil
}

func (a *Auditor) storeSignature(ctx context.Context, q writer, p int64, position int, s ledger.Signature) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("auditor: signature: %w", err)
	}
	// The key (prepared, position) lets one of two signatures that arrive together in.
	if _, err := q.ExecContext(ctx, `INSERT INTO public.prepared_signatures (prepared, position, signature, time)
		VALUES ($1, $2, $3, $4)`, p, position, string(raw), a.now().UTC()); err != nil {
		return fmt.Errorf("auditor: store the signature: %w", err)
	}
	return nil
}

func sameSignature(a, b ledger.Signature) bool {
	return a.By == b.By && a.Sig == b.Sig && slices.Equal(a.Certs, b.Certs) && slices.Equal(a.CRLs, b.CRLs)
}

// Sign takes one signature over prepared content. A release and the two texts of a maintenance window are
// signed by an Auditor first and then by the Lab Manager; incident.restored by the Auditor alone. The second
// signature of a release may come days later. A signature that is already stored is taken as done. A refusal
// wraps ErrRefused.
func (a *Auditor) Sign(ctx context.Context, content []byte, s ledger.Signature) error {
	p, known, err := a.readPrepared(ctx, a.conn, `content = $1 AND action NOT IN ('hold.placed', 'hold.ended')`, content)
	if err != nil {
		return err
	}
	if !known {
		return refusedf("this content was not prepared here")
	}
	if slices.ContainsFunc(p.signatures, func(x ledger.Signature) bool { return sameSignature(x, s) }) {
		return nil
	}
	if isWindowAction(p.action) {
		return a.signWindow(ctx, p, s)
	}
	if p.action == ledger.ActionKeyChanged {
		return a.signKeyChange(ctx, p, s)
	}
	if p.action == actionClockCompared {
		return a.signClockRecord(ctx, p, s)
	}
	h, err := holdOf(ctx, a.conn, p.alert, p.caseRef)
	if err != nil {
		return err
	}
	if !h.Released.IsZero() {
		return refusedf("the hold of alert %d has ended", p.alert)
	}
	newest, _, err := a.newestPrepared(ctx, h, p.action)
	if err != nil {
		return err
	}
	return a.takeSignature(ctx, a.conn, p, newest, s, func() error { return a.restored(ctx, a.conn, h) })
}

// writer reads and stores: the pool, or the transaction the caller holds.
type writer interface {
	reader
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// takeSignature checks and stores the next signature of p through q. newest is the newest content of the same
// action and subject, and may is the rule of the subject, asked once the signer is known to be the officer due.
func (a *Auditor) takeSignature(ctx context.Context, q writer, p, newest prepared, s ledger.Signature, may func() error) error {
	if err := a.signersStand(ctx, q, p); errors.Is(err, ErrRefused) {
		return refusedf("an officer who signed this content is no longer active (%v); prepare it again", err)
	} else if err != nil {
		return err
	}
	current, err := a.current(ctx, q, p)
	if err != nil {
		return err
	}
	if newest.id != p.id || !current {
		return refusedf("the content was prepared before the newest record; prepare it again")
	}
	if p.complete() {
		return refusedf("the content has all its signatures")
	}
	role := auth.Auditor
	if len(p.signatures) == 1 {
		role = auth.LabManager
	}
	u, err := a.officer(ctx, q, s.By, role)
	if err != nil {
		return err
	}
	// The main server saves a block only when its first signature is by the actor named in it (checkHold).
	if len(p.signatures) == 0 {
		var made struct {
			Actor string `json:"actor"`
		}
		if err := json.Unmarshal(p.content, &made); err != nil {
			return fmt.Errorf("auditor: read the prepared content: %w", err)
		}
		if s.By != made.Actor {
			return refusedf("%s prepared this content and signs it first; prepare it again to sign it yourself", made.Actor)
		}
	}
	if err := may(); err != nil {
		return err
	}
	lists := a.lists
	if tx, held := q.(*sql.Tx); held {
		lists = lists.In(tx)
	}
	if err := auth.CheckSignature(ctx, lists, s, p.content, a.roots, u.CertSHA256, a.now().UTC()); err != nil {
		if errors.Is(err, auth.ErrListStore) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return a.storeSignature(ctx, q, p.id, len(p.signatures)+1, s)
}

// placed returns the block of h that this server signs alone, hold.placed or hold.ended, making and signing it
// once: its one-time ID stays the same however often it is offered.
func (a *Auditor) placed(ctx context.Context, h Hold, action string) (prepared, error) {
	p, known, err := a.newestPrepared(ctx, h, action)
	if err != nil || known && p.complete() {
		return p, err
	}
	if !known {
		p.alert, p.caseRef, p.action = h.Alert, h.CaseRef, action
		p.id, p.content, err = a.prepare(ctx, a.conn, subject{alert: h.Alert, caseRef: h.CaseRef}, action,
			serverName, serverRole, map[string]any{"alert_no": h.Alert, "since": h.Since.Format(time.RFC3339)})
		if err != nil {
			return p, err
		}
		if _, p.actionID, err = ledger.ReadContent(p.content); err != nil {
			return p, fmt.Errorf("auditor: %s: %w", action, err)
		}
	}
	key, err := a.signer(ctx)
	if err != nil {
		return p, err
	}
	sig, err := key.sign(p.content)
	if err != nil {
		return p, fmt.Errorf("auditor: sign %s: %w", action, err)
	}
	s := ledger.Signature{By: serverName, Certs: []string{}, CRLs: []string{}, Sig: base64.StdEncoding.EncodeToString(sig)}
	if err := a.storeSignature(ctx, a.conn, p.id, 1, s); err != nil {
		return p, err
	}
	p.signatures = []ledger.Signature{s}
	return p, nil
}

// signedByServer tells whether the one signature of a hold.placed or hold.ended block is this server's.
func (a *Auditor) signedByServer(ctx context.Context, q querier, e ledger.Envelope) bool {
	keys, err := a.keys(ctx, q)
	return err == nil && len(e.Signatures) == 1 && keys.SignedBy(e.Content, e.Signatures[0], e.N)
}

// SystemBlocks returns the blocks that the main server must add to the ledger and that this server does not yet
// hold: for each hold that is not released and whose difference is gone, hold.placed, then hold.ended when it ends
// by itself, and incident.restored and hold.released once signed; and the signed texts of the maintenance windows.
func (a *Auditor) SystemBlocks(ctx context.Context) ([]ledger.Signed, error) {
	holds, err := a.Holds(ctx)
	if err != nil {
		return nil, err
	}
	out := []ledger.Signed{}
	for _, h := range holds {
		if !h.Released.IsZero() {
			continue
		}
		if err := a.restored(ctx, a.conn, h); errors.Is(err, ErrRefused) {
			continue // nothing is added before the records are put right
		} else if err != nil {
			return nil, err
		}
		placed, err := a.placed(ctx, h, actionHoldPlaced)
		if errors.Is(err, errNoKey) {
			continue // hold.placed is signed once the change of key is recorded
		}
		if err != nil {
			return nil, err
		}
		blocks := []prepared{placed}
		for _, action := range []string{actionRestored, actionReleased} {
			p, known, err := a.newestPrepared(ctx, h, action)
			if err != nil {
				return nil, err
			}
			if !known || !p.complete() {
				continue
			}
			current, err := a.current(ctx, a.conn, p)
			if err != nil {
				return nil, err
			}
			if current {
				blocks = append(blocks, p)
			}
		}
		// A release that has both signatures lifts the hold itself.
		if h.Ended.IsZero() && !slices.ContainsFunc(blocks, func(p prepared) bool { return p.action == actionReleased }) {
			ends, err := a.mayEnd(ctx, a.conn, h)
			if err != nil {
				return nil, err
			}
			if ends {
				end, err := a.placed(ctx, h, actionHoldEnded)
				switch {
				case errors.Is(err, errNoKey): // signed once the change of key is recorded
				case err != nil:
					return nil, err
				default:
					blocks = slices.Insert(blocks, 1, end)
				}
			}
		}
		for _, p := range blocks {
			var received bool
			if err := a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.blocks WHERE action_id = $1)`, p.actionID).
				Scan(&received); err != nil {
				return nil, fmt.Errorf("auditor: system blocks: %w", err)
			}
			if !received {
				out = append(out, ledger.Signed{Content: p.content, Signatures: p.signatures})
			}
		}
	}
	own, err := a.ownSystemBlocks(ctx)
	return append(out, own...), err
}

// ownSystemBlocks are the fully signed texts that belong to no hold and have not arrived as blocks.
//
// limit: one whose signer was switched off before the main server saved it is never a block; the window and its
// signatures stay on this server, and CheckUnsaved says so.
func (a *Auditor) ownSystemBlocks(ctx context.Context) ([]ledger.Signed, error) {
	var ids []int64
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	}, `SELECT p.id FROM public.prepared p WHERE p.alert_no IS NULL
		AND NOT EXISTS (SELECT 1 FROM public.blocks b WHERE b.action_id = p.action_id) ORDER BY p.id`); err != nil {
		return nil, fmt.Errorf("auditor: system blocks: %w", err)
	}
	var out []ledger.Signed
	for _, id := range ids {
		p, _, err := a.readPrepared(ctx, a.conn, `id = $1`, id)
		if err != nil {
			return nil, err
		}
		if !p.complete() {
			continue
		}
		if err := a.signersStand(ctx, a.conn, p); errors.Is(err, ErrRefused) {
			continue
		} else if err != nil {
			return nil, err
		}
		// A change of key is offered only while it stands, as at GET /key-change/block.
		if p.action == ledger.ActionKeyChanged {
			newest, _, found, err := a.proposal(ctx)
			if err != nil {
				return nil, err
			}
			if !found || newest.actionID != p.actionID {
				continue
			}
		}
		out = append(out, ledger.Signed{Content: p.content, Signatures: p.signatures})
	}
	return out, nil
}

// unsavedAfter is how long the main server has to save a signed text of no hold. It asks every few seconds.
const unsavedAfter = time.Hour

// CheckUnsaved alerts, once for each, a signed text of no hold that has not arrived as a block for an hour: the
// main server cannot save it, or does not.
func (a *Auditor) CheckUnsaved(ctx context.Context) error {
	var found []Difference
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var action, id string
		if err := rows.Scan(&action, &id); err != nil {
			return err
		}
		found = append(found, Difference{Table: tableBlocks, What: whatMissing,
			Field: "the signed " + action + " is not in the ledger", Found: id})
		return nil
	}, `SELECT p.action, p.action_id FROM public.prepared p
		CROSS JOIN LATERAL (SELECT count(*) AS n, max(time) AS last FROM public.prepared_signatures WHERE prepared = p.id) s
		WHERE p.alert_no IS NULL AND s.n >= CASE p.action WHEN $1 THEN 1 ELSE 2 END AND s.last < $2
		AND NOT EXISTS (SELECT 1 FROM public.blocks b WHERE b.action_id = p.action_id) ORDER BY p.id`,
		actionClockCompared, a.now().Add(-unsavedAfter).UTC()); err != nil {
		return fmt.Errorf("auditor: the signed texts that are not saved: %w", err)
	}
	if len(found) == 0 {
		return nil
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auditor: the signed texts that are not saved: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	for _, d := range found {
		if err := a.alertOnce(ctx, tx, alertRefused, d); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: the signed texts that are not saved: %w", err)
	}
	return nil
}

// madeHere checks check 4 of a hold block: its content and signatures are those this server made and took. It
// returns a *Refusal otherwise. The time rule of signed actions does not apply to it (SDS §3.6).
func (a *Auditor) madeHere(ctx context.Context, q reader, e ledger.Envelope) (prepared, error) {
	p, known, err := a.readPrepared(ctx, q, `content = $1`, []byte(e.Content))
	if err != nil {
		return p, err
	}
	if !known || !p.complete() || !slices.EqualFunc(p.signatures, e.Signatures, sameSignature) {
		return p, &Refusal{Check: 4, Err: errors.New("the hold block was not made and signed here")}
	}
	return p, nil
}

// applyHoldBlock does what a received hold block brings about, in the transaction that stores it as block b.
//
// hold.released ends the hold only if it was signed here, the difference has not come back and the record it was
// signed over still counts. The block is authentic, so it is kept either way: refusing it would stop the chain
// for good.
func (a *Auditor) applyHoldBlock(ctx context.Context, tx *sql.Tx, b ledger.Block, e ledger.Envelope) error {
	action := actionName(e.Content)
	if !isSystemAction(action) {
		return nil
	}
	p, err := a.madeHere(ctx, tx, e)
	var lost *Refusal
	switch {
	case errors.As(err, &lost):
		return a.takeLostHold(ctx, tx, b, action)
	case err != nil:
		return err
	case action != actionReleased && action != actionHoldEnded:
		return nil
	}
	// A comparison that is finishing writes what it found under this lock: what it found is read after it, and the
	// release is stored before the next one writes.
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	h, err := holdOf(ctx, tx, p.alert, p.caseRef)
	if err != nil {
		return err
	}
	if action == actionHoldEnded {
		return a.endHold(ctx, tx, b, h)
	}
	current, err := a.current(ctx, tx, p)
	if err != nil {
		return err
	}
	err = a.restored(ctx, tx, h)
	if err != nil && !errors.Is(err, ErrRefused) {
		return err
	}
	if !h.Released.IsZero() || !current || err != nil {
		return a.alertOnce(ctx, tx, alertRefused, Difference{Table: tableBlocks, Block: b.N, Case: h.CaseRef,
			What: whatAdded, Field: "hold.released did not lift the hold"})
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.releases (alert_no, case_ref, block, time) VALUES ($1, $2, $3, $4)`,
		p.alert, p.caseRef, b.N, a.now().UTC()); err != nil {
		return fmt.Errorf("auditor: release the hold: %w", err)
	}
	return nil
}

// endHold does what a received hold.ended block brings about: the hold stops refusing work, when it still may. As a
// release that no longer counts, the block is kept either way.
func (a *Auditor) endHold(ctx context.Context, tx *sql.Tx, b ledger.Block, h Hold) error {
	ends, err := a.mayEnd(ctx, tx, h)
	if err != nil {
		return err
	}
	if !ends {
		return a.alertOnce(ctx, tx, alertRefused, Difference{Table: tableBlocks, Block: b.N, Case: h.CaseRef,
			What: whatAdded, Field: "hold.ended did not end the hold"})
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.hold_ends (alert_no, case_ref, block, time) VALUES ($1, $2, $3, $4)`,
		h.Alert, h.CaseRef, b.N, a.now().UTC()); err != nil {
		return fmt.Errorf("auditor: end the hold: %w", err)
	}
	log.Printf("cms-auditor: alert %d: the hold on %s ended by itself: the records are back and match; the two signatures are missing",
		h.Alert, scopeName(h.CaseRef))
	return nil
}

// A server restored from a backup no longer knows the hold blocks it made after the backup, and the main server
// sends them again. While the whole ledger is held for the restore they are taken when their signatures show
// where they come from; refused, they would stop the chain for good. They lift nothing. holdBlock is check 4 of
// every hold block.
func (a *Auditor) holdBlock(ctx context.Context, q reader, noCase []ledger.Block, b ledger.Block, e ledger.Envelope,
	lists *auth.RevocationLists) error {
	// A change of key brings in a key that this server has, and no other (ADR-049).
	if actionName(e.Content) == ledger.ActionKeyChanged {
		c, err := ledger.ReadKeyChange(b.Envelope)
		var keys ledger.Keys
		if err == nil {
			if keys, err = a.keys(ctx, q); err != nil {
				return err
			}
			err = a.ownChange(keys, c)
		}
		if err != nil {
			return refuse(4, "%w", err)
		}
	}
	_, err := a.madeHere(ctx, q, e)
	var unknown *Refusal
	if !errors.As(err, &unknown) {
		return err
	}
	restoredHold, qerr := a.heldForRestore(ctx, q)
	if qerr != nil {
		return qerr
	}
	if !restoredHold {
		return err
	}
	if serverSigned(actionName(e.Content)) {
		if a.signedByServer(ctx, q, e) {
			return nil
		}
		return err
	}
	roles := []auth.Role{auth.Auditor}
	if a := actionName(e.Content); a == actionReleased || isWindowAction(a) || a == ledger.ActionKeyChanged {
		roles = append(roles, auth.LabManager)
	}
	if len(e.Signatures) != len(roles) {
		return err
	}
	h, herr := users.HistoryOf(noCase)
	if herr != nil {
		return fmt.Errorf("stored user blocks: %w", herr)
	}
	for i, s := range e.Signatures {
		u, known := h.At(b.N, s.By)
		if !known || !u.Active || u.Role != roles[i] {
			return err
		}
		// A list issued after the signing refuses nothing here either (D-62). One issued by then does: this block
		// comes from the main server, not from what this server received.
		serr := auth.CheckStoredSignature(ctx, lists, s, e.Content, a.roots, u.CertSHA256, e.SavedAt)
		if serr != nil && !errors.Is(serr, auth.ErrNoCurrentList) {
			return err
		}
	}
	return nil
}

// takeLostHold places the hold of a case again when its hold.placed block comes back to a restored server, so
// that it can be released as any other.
func (a *Auditor) takeLostHold(ctx context.Context, tx *sql.Tx, b ledger.Block, action string) error {
	if action != actionHoldPlaced || b.CaseRef == "" {
		return nil
	}
	held, err := heldScopes(ctx, tx)
	if err != nil || slices.Contains(held, b.CaseRef) {
		return err
	}
	no, err := a.insertAlert(ctx, tx, alertRestored, []Difference{})
	if err != nil {
		return err
	}
	return a.insertHold(ctx, tx, no, b.CaseRef)
}

// heldForRestore tells whether a hold placed by Restored lasts.
func (a *Auditor) heldForRestore(ctx context.Context, q execer) (held bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.holds h JOIN public.alerts al ON al.alert_no = h.alert_no
		LEFT JOIN public.releases r ON r.alert_no = h.alert_no AND r.case_ref = h.case_ref
		WHERE al.kind = $1 AND h.case_ref = '' AND r.alert_no IS NULL)`, alertRestored).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("auditor: read holds: %w", err)
	}
	return held, nil
}

// Restored is called after this server's database was restored from a backup: the backup may lack blocks, holds
// and releases, so the whole ledger is held until both officers sign (FR-AUD-13). Calling it again before the
// next check adds nothing.
func (a *Auditor) Restored(ctx context.Context) error {
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auditor: restored: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	var held bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.holds h JOIN public.alerts al ON al.alert_no = h.alert_no
		LEFT JOIN public.releases r ON r.alert_no = h.alert_no AND r.case_ref = h.case_ref
		WHERE al.kind = $1 AND h.case_ref = '' AND r.alert_no IS NULL
		AND h.after_check = (SELECT coalesce(max(id), 0) FROM public.checks))`,
		alertRestored).Scan(&held); err != nil {
		return fmt.Errorf("auditor: restored: %w", err)
	}
	if held {
		return nil
	}
	no, err := a.insertAlert(ctx, tx, alertRestored, []Difference{})
	if err != nil {
		return err
	}
	if err := a.insertHold(ctx, tx, no, wholeLedger); err != nil {
		return err
	}
	return tx.Commit()
}

// wentBack places the hold of Restored when this server finds by itself that it has lost block n: it holds its own
// receipt for a block that it does not have, so nobody need have run `cms-auditor restored`. While a hold for a
// restore lasts it adds nothing. It commits nothing; tx is the caller's.
func (a *Auditor) wentBack(ctx context.Context, tx *sql.Tx, n int64) error {
	if held, err := a.heldForRestore(ctx, tx); err != nil || held {
		return err
	}
	// Looked at again under the lock, so that the comparison and a block that arrives place one hold.
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	if held, err := a.heldForRestore(ctx, tx); err != nil || held {
		return err
	}
	no, err := a.insertAlert(ctx, tx, alertRestored, []Difference{{Table: tableBlocks, Block: n, What: whatMissing}})
	if err != nil {
		return err
	}
	log.Printf("cms-auditor: alert: a receipt of this server is for block %d or a later one, which it does not have: its database went back", n)
	return a.insertHold(ctx, tx, no, wholeLedger)
}
