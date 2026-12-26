package auditor

// The audit log (FR-LOG-01, FR-ADM-02, SDS §2.5, §11): the events of the main server and of this server's own
// pages, in one chain. The main server is not trusted: what it sends is stored once and never changed, and a
// number that is missing or used again is an alert. An entry of this server's own has no number of the main
// server and plays no part in that. Nothing of the log is given back over the link between the servers.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	// AlertAuditLog is a number of the audit log that is missing or used again, or an event of the main server
	// that could not be read.
	AlertAuditLog = "audit_log"

	tableAuditLog = "audit_log"
	tableAlerts   = "alerts"
	maxEventsBody = 4 << 20
)

// AuditEntry is one stored event of the audit log.
type AuditEntry struct {
	No       int64     // the number the main server gave it; 0 for an entry of this server's own pages
	Received time.Time // by the Auditor's clock
	auditlog.Event
}

// link is the code of an entry: it covers the code of the entry before and every stored value.
func link(prev [32]byte, v AuditEntry, again bool) ([32]byte, error) {
	raw, err := json.Marshal([]any{v.No, again, v.Received.UTC().Format(time.RFC3339Nano), v.Time.UTC().Format(time.RFC3339Nano),
		v.UserID, v.Role, v.IP, v.Action, v.Target, v.Result})
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(append(prev[:], raw...)), nil
}

const (
	auditColumns = `main_no, received, again, time, user_id, role, ip, action, target, result, code`
	entryColumns = `coalesce(main_no, 0), received, again, time, user_id, role, ip, action, target, result, code`
)

func scanEntry(rows interface{ Scan(...any) error }, before ...any) (v AuditEntry, again bool, code []byte, err error) {
	var no sql.NullInt64
	err = rows.Scan(append(before, &no, &v.Received, &again, &v.Time, &v.UserID, &v.Role, &v.IP, &v.Action, &v.Target,
		&v.Result, &code)...)
	v.No, v.Received, v.Time = no.Int64, v.Received.UTC(), v.Time.UTC()
	return v, again, code, err
}

// AuditLog returns the audit log in the order received.
//
// limit: all of it at once. The Auditor's screens (F6.14) read it in pages.
func (a *Auditor) AuditLog(ctx context.Context) ([]AuditEntry, error) {
	var out []AuditEntry
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		v, _, _, err := scanEntry(rows)
		out = append(out, v)
		return err
	}, `SELECT `+entryColumns+` FROM public.audit_log ORDER BY event_no`)
	if err != nil {
		return nil, fmt.Errorf("auditor: read the audit log: %w", err)
	}
	return out, nil
}

// storeEvents stores the events that are not stored yet, raises the alerts and keeps the new head, all or none.
func (a *Auditor) storeEvents(ctx context.Context, events []AuditEntry) error {
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockEvents); err != nil {
		return err
	}
	prev, entries, err := lastLink(ctx, tx)
	if err != nil {
		return err
	}
	var highest int64
	var lastAgain bool
	// The run of numbers used again is that of the main server's own entries.
	err = tx.QueryRowContext(ctx, `SELECT again FROM public.audit_log WHERE main_no IS NOT NULL ORDER BY event_no DESC LIMIT 1`).Scan(&lastAgain)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(main_no), 0) FROM public.audit_log`).Scan(&highest); err != nil {
		return err
	}

	var alerts []string
	var overdue []string // the targets of the new entries that tell of a late receipt
	stored := int64(0)
	received := a.now().UTC().Truncate(time.Second)
	for _, v := range events {
		var used, same bool
		if err := tx.QueryRowContext(ctx, `SELECT count(*) > 0, coalesce(bool_or(time = $2 AND user_id = $3 AND role = $4 AND ip = $5
				AND action = $6 AND target = $7 AND result = $8), false) FROM public.audit_log WHERE main_no = $1`,
			v.No, v.Time, v.UserID, v.Role, v.IP, v.Action, v.Target, v.Result).Scan(&used, &same); err != nil {
			return err
		}
		if same {
			continue // sent again: the answer was lost
		}
		switch {
		case v.No == highest+2:
			alerts = append(alerts, fmt.Sprintf("entry %d of the audit log is missing: it was removed on the main server before it was sent", highest+1))
		case v.No > highest+2:
			alerts = append(alerts, fmt.Sprintf("entries %d to %d of the audit log are missing: they were removed on the main server before they were sent", highest+1, v.No-1))
		case used && !lastAgain: // one alert for one run of numbers used again
			alerts = append(alerts, fmt.Sprintf("the number %d of the audit log was used again with other content: the main database was put back, or written by hand", v.No))
		}
		if v.Action == "audit.unreadable" {
			alerts = append(alerts, fmt.Sprintf("entry %d of the audit log could not be read on the main server: its queue was written by hand", v.No))
		}
		if v.Action == auditlog.ActionHead {
			alerts = append(alerts, "the main server found that this server no longer holds what it stated before ("+v.Target+
				"): the Auditor's database was put back or changed")
		}
		if v.Action == "receipt.overdue" {
			overdue = append(overdue, v.Target)
		}
		v.Received = received
		if err := a.limitAlert(ctx, tx, v, false); err != nil {
			return err
		}
		if err := a.setUpAlert(ctx, tx, v); err != nil {
			return err
		}
		if prev, err = appendEntry(ctx, tx, prev, v, used); err != nil {
			return err
		}
		highest, lastAgain, stored = max(highest, v.No), used, stored+1
	}
	if stored > 0 {
		if err := a.keepHead(ctx, tx, entries+stored, prev); err != nil {
			return err
		}
	}
	for _, reason := range alerts {
		if _, err := a.raise(ctx, tx, AlertAuditLog, nil, reason); err != nil {
			return err
		}
	}
	var late []string
	for _, target := range overdue {
		reason, err := a.overdueOrFailed(ctx, tx, target)
		if err != nil {
			return err
		}
		if reason != "" {
			late = append(late, reason)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, reason := range append(alerts, late...) {
		log.Printf("cms-auditor: alert: %s", reason)
	}
	return nil
}

// lastLink returns the code of the newest entry and the number of entries, from the newest head. tx holds
// lockEvents.
func lastLink(ctx context.Context, tx *sql.Tx) (prev [32]byte, entries int64, err error) {
	var code []byte
	err = tx.QueryRowContext(ctx, `SELECT code FROM public.audit_log ORDER BY event_no DESC LIMIT 1`).Scan(&code)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return prev, 0, err
	}
	copy(prev[:], code)
	err = tx.QueryRowContext(ctx, `SELECT entries FROM public.audit_heads ORDER BY id DESC LIMIT 1`).Scan(&entries)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return prev, 0, err
	}
	return prev, entries, nil
}

// appendEntry adds v after the entry with the code prev and returns its own code.
func appendEntry(ctx context.Context, tx *sql.Tx, prev [32]byte, v AuditEntry, again bool) ([32]byte, error) {
	code, err := link(prev, v, again)
	if err != nil {
		return code, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.audit_log (`+auditColumns+`, alg)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'SHA-256')`,
		sql.NullInt64{Int64: v.No, Valid: v.No != 0}, v.Received, again, v.Time, v.UserID, v.Role, v.IP, v.Action,
		v.Target, v.Result, code[:])
	return code, err
}

func (a *Auditor) keepHead(ctx context.Context, x auditlog.Execer, entries int64, code [32]byte) error {
	_, err := x.ExecContext(ctx, `INSERT INTO public.audit_heads (time, entries, alg, code) VALUES ($1, $2, 'SHA-256', $3)`,
		a.now().UTC(), entries, code[:])
	return err
}

// logOwn adds an event of the Auditor's own to the audit log, in tx, which holds lockEvents.
func (a *Auditor) logOwn(ctx context.Context, tx *sql.Tx, e auditlog.Event) error {
	// The stored form of every event: the same limits on what a field holds.
	raw, err := auditlog.Encode(e)
	if err != nil {
		return err
	}
	v := AuditEntry{Received: a.now().UTC().Truncate(time.Second)}
	if v.Event, err = auditlog.Parse(raw); err != nil {
		return err
	}
	if err := a.limitAlert(ctx, tx, v, true); err != nil {
		return err
	}
	prev, entries, err := lastLink(ctx, tx)
	if err != nil {
		return err
	}
	code, err := appendEntry(ctx, tx, prev, v, false)
	if err != nil {
		return fmt.Errorf("auditor: store an audit entry: %w", err)
	}
	return a.keepHead(ctx, tx, entries+1, code)
}

// floodQuiet is how long no limit of the audit log must have been reached before the next one raises an alert.
const floodQuiet = time.Hour

// limitAlert raises the alert of an entry that says a limit of the audit log was reached: one for a flood, not one
// for each of its minutes. It is called before v is stored, in tx, which holds lockEvents. The floods of the main
// server and of this server's own addresses, and of each known user, are told apart.
func (a *Auditor) limitAlert(ctx context.Context, tx *sql.Tx, v AuditEntry, own bool) error {
	if v.Action != auditlog.ActionLimit {
		return nil
	}
	var running bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.audit_log
		WHERE action = 'audit.limit' AND user_id = $1 AND (main_no IS NULL) = $2 AND received > $3)`,
		v.UserID, own, v.Received.Add(-floodQuiet)).Scan(&running); err != nil {
		return fmt.Errorf("auditor: the entries of the limit: %w", err)
	}
	if running {
		return nil
	}
	whose := "requests that nobody has signed in for"
	if v.UserID != "" {
		whose = "the user " + v.UserID
	}
	_, err := a.raise(ctx, tx, AlertAuditLog, nil,
		"a limit of the audit log was reached for "+whose+": further entries are only counted")
	return err
}

// recordOwn takes lockEvents and adds the event of a request of this server's own pages, by the Auditor's clock.
func (a *Auditor) recordOwn(ctx context.Context, tx *sql.Tx, e auditlog.Event) error {
	if err := lock(ctx, tx, lockEvents); err != nil {
		return err
	}
	e.Time = a.now()
	return a.logOwn(ctx, tx, e)
}

// overdueOrFailed is overdueAlert. An alert that cannot be made must not refuse the entries, which would stop the
// audit log for good: the failure is logged and is an alert of the audit log itself. err is a fault of the
// transaction, which refuses the entries so that they are sent again.
func (a *Auditor) overdueOrFailed(ctx context.Context, tx *sql.Tx, target string) (reason string, err error) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT overdue`); err != nil {
		return "", err
	}
	reason, failed := a.overdueAlert(ctx, tx, target)
	if failed == nil {
		_, err = tx.ExecContext(ctx, `RELEASE SAVEPOINT overdue`)
		return reason, err
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT overdue; RELEASE SAVEPOINT overdue`); err != nil {
		return "", errors.Join(failed, err)
	}
	log.Printf("cms-auditor: the alert about a late record (%q) could not be made: %v", target, failed)
	reason = fmt.Sprintf("a record of the main server (%q) waited for its receipt, and the alert about it could not be "+
		"made: see the log of cms-auditor", cut(target))
	_, err = a.raise(ctx, tx, AlertAuditLog, nil, reason)
	return reason, err
}

// raise stores one alert.
func (a *Auditor) raise(ctx context.Context, q execer, kind string, diffs []Difference, reason string) (no int64, err error) {
	if diffs == nil {
		diffs = []Difference{}
	}
	detail, err := json.Marshal(diffs)
	if err != nil {
		return 0, err
	}
	err = q.QueryRowContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check, reason)
		VALUES ($1, $2, $3, (SELECT coalesce(max(id), 0) FROM public.checks), $4) RETURNING alert_no`,
		a.now().UTC(), kind, string(detail), reason).Scan(&no)
	if err != nil {
		return 0, fmt.Errorf("store the alert: %w", err)
	}
	return no, nil
}

// checkAuditLog works out the chain of the stored audit log again and compares it with the stored codes, heads
// and signed checkpoints. It writes nothing: storeEvents counts on from the newest head, and a head written here, of the log as it
// was when the check began to read, could come after the head of a later batch.
//
// limit: every entry and every head is read each time.
func (a *Auditor) checkAuditLog(ctx context.Context) ([]Difference, error) {
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	diffs, _, _, err := auditLogDiffs(ctx, a.conn, keys)
	return diffs, err
}

// CheckRestoredAuditLog is that check on a restored copy of the Auditor's database, for the restore drill. It
// returns what the report says of the log.
func CheckRestoredAuditLog(ctx context.Context, conn *sql.DB, key *ecdsa.PublicKey) (string, error) {
	changes, err := ledger.ReadKeyChanges(ctx, conn, ledger.AuditorKeys)
	var keys ledger.Keys
	if err == nil {
		keys, err = ledger.KeysFrom(key, changes, false)
	}
	if err != nil {
		return "", fmt.Errorf("the restored audit log: %w", err)
	}
	diffs, entries, stated, err := auditLogDiffs(ctx, conn, keys)
	if err != nil {
		return "", fmt.Errorf("the restored audit log: %w", err)
	}
	if len(diffs) > 0 {
		return "", fmt.Errorf("the audit log does not agree with its heads and the signed checkpoints: %s %s (%s)",
			diffs[0].Table, diffs[0].Key, diffs[0].What)
	}
	said := "no checkpoint states it"
	if stated > 0 {
		said = fmt.Sprintf("the newest checkpoint that states it names %d", stated)
	}
	return fmt.Sprintf("%d entries; %s", entries, said), nil
}

// auditLogDiffs reads the log in conn. entries is how many it holds, stated the number the newest checkpoint with
// one names.
//
// limit: every checkpoint is verified each time, one an hour. Upgrade path: keep the highest number verified.
func auditLogDiffs(ctx context.Context, conn *sql.DB, keys ledger.Keys) (diffs []Difference, entries, stated int64, err error) {
	// One snapshot, so that a batch that arrives meanwhile is in neither the heads nor the entries.
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, 0, err
	}
	defer tx.Rollback() // no effect after Commit
	heads := map[int64][]string{}
	var most int64
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var entries int64
		var code []byte
		if err := rows.Scan(&entries, &code); err != nil {
			return err
		}
		heads[entries], most = append(heads[entries], string(code)), max(most, entries)
		return nil
	}, `SELECT entries, code FROM public.audit_heads`); err != nil {
		return nil, 0, 0, err
	}
	bad := func(key, what string) {
		diffs = append(diffs, Difference{Table: tableAuditLog, Key: key, What: what})
	}
	// The checkpoints lie in the same database, but nobody can write one without the signing key.
	checkpoints, err := readCheckpoints(ctx, tx, `ORDER BY id`)
	if err != nil {
		return nil, 0, 0, err
	}
	for _, c := range checkpoints {
		signed, err := c.signedBy(keys)
		if err != nil {
			return nil, 0, 0, err
		}
		if !signed {
			if len(diffs) == 0 {
				bad("checkpoint "+strconv.FormatInt(c.Size, 10), whatChanged)
			}
			continue
		}
		if c.AuditEntries > 0 {
			heads[c.AuditEntries], most = append(heads[c.AuditEntries], string(c.AuditCode)), max(most, c.AuditEntries)
			stated = c.AuditEntries
		}
	}
	var prev [32]byte
	var count int64
	broken := false
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var eventNo int64
		v, again, code, err := scanEntry(rows, &eventNo)
		if err != nil {
			return err
		}
		count++
		want, err := link(prev, v, again)
		if err != nil {
			return err
		}
		// The first break is reported: every entry after a removed one breaks too.
		wrong := string(code) != string(want[:])
		for _, head := range heads[count] {
			wrong = wrong || head != string(code)
		}
		if wrong && !broken {
			broken = true
			bad(strconv.FormatInt(eventNo, 10), whatChanged)
		}
		copy(prev[:], code)
		return nil
	}, `SELECT event_no, `+entryColumns+` FROM public.audit_log ORDER BY event_no`); err != nil {
		return nil, 0, 0, err
	}
	if count < most {
		bad(fmt.Sprintf("entry %d of %d", count+1, most), whatMissing)
	}
	alerts, err := alertDiffs(ctx, tx)
	if err != nil {
		return nil, 0, 0, err
	}
	diffs = append(diffs, alerts...)
	return diffs, count, stated, nil
}

// alertDiffs works out the chain of the alerts again (migration 0397). The first break is reported: every alert
// after it breaks too. A removal at the end is seen by the main server, which keeps the head (heads.go).
func alertDiffs(ctx context.Context, tx *sql.Tx) (diffs []Difference, err error) {
	var prev []byte
	err = each(ctx, tx, func(rows *sql.Rows) error {
		var no int64
		var code, stored []byte
		if err := rows.Scan(&no, &code, &stored); err != nil {
			return err
		}
		if len(diffs) > 0 {
			return nil
		}
		sum := sha256.Sum256(append(prev, stored...))
		prev = sum[:]
		switch {
		case stored == nil:
			diffs = []Difference{{Table: tableAlerts, Key: strconv.FormatInt(no, 10), What: whatMissing}}
		case !bytes.Equal(code, prev):
			diffs = []Difference{{Table: tableAlerts, Key: strconv.FormatInt(no, 10), What: whatChanged}}
		}
		return nil
	}, `SELECT coalesce(c.alert_no, a.alert_no), c.code, CASE WHEN a.alert_no IS NOT NULL THEN
			convert_to(json_build_array(a.alert_no, extract(epoch FROM a.time), a.kind, a.detail, a.after_check, a.reason,
			a.session, a.from_line)::text, 'UTF8') END
		FROM public.alert_chain c FULL JOIN public.alerts a ON a.alert_no = c.alert_no
		ORDER BY c.no NULLS LAST, a.alert_no`)
	return diffs, err
}

func (a *Auditor) postEvents(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	events, err := readEvents(http.MaxBytesReader(w, r.Body, maxEventsBody))
	if err != nil {
		log.Printf("auditor: audit events refused: %v", err)
		http.Error(w, "the audit events could not be read", http.StatusBadRequest)
		return
	}
	if err := a.storeEvents(r.Context(), events); err != nil {
		log.Printf("auditor: store audit events: %v", err)
		http.Error(w, "the audit events could not be stored", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readEvents reads {"events": [{"no": n, "event": {...}}]}. One entry that is wrong refuses all.
func readEvents(body io.Reader) ([]AuditEntry, error) {
	var f struct {
		Events []struct {
			No    int64           `json:"no"`
			Event json.RawMessage `json:"event"`
		} `json:"events"`
	}
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	out := make([]AuditEntry, len(f.Events))
	for i, v := range f.Events {
		if v.No < 1 {
			return nil, fmt.Errorf("event %d has no number", i)
		}
		e, err := auditlog.Parse(v.Event)
		if err != nil {
			return nil, fmt.Errorf("event %d: %w", v.No, err)
		}
		out[i] = AuditEntry{No: v.No, Event: e}
	}
	return out, nil
}
