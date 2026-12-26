package feed

// The Auditor's signed statement of the newest heads of its audit log and alerts, taken each hour and kept here
// (FR-AUD-13). A later statement that is lower, or that no longer has a kept head, means that the Auditor's
// records were put back or changed: that is an alert.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// headsEvery is how often a statement is taken.
const headsEvery = time.Hour

// CheckHeads takes a statement when the newest kept one is an hour old, by the Sender's clock, or there is none.
// It keeps it and returns what of the kept one the Auditor no longer has, "" for nothing; that is also an audit
// event "auditor.head", which the Auditor server makes an alert. The statement is compared with the newest kept
// one only, so one change is alerted once. Nothing waits for it: no work is refused when the Auditor is away.
func (s *Sender) CheckHeads(ctx context.Context) (string, error) {
	fail := func(err error) (string, error) {
		return "", fmt.Errorf("feed: the heads of the Auditor's log: %w", err)
	}
	keys, err := s.Keys(ctx)
	if err != nil {
		return fail(err)
	}
	kept, at, err := s.keptHeads(ctx, keys)
	if err != nil {
		return fail(err)
	}
	now := s.now()
	if kept != nil && now.Sub(at) < headsEvery {
		return "", nil
	}
	if kept == nil {
		kept = &ledger.HeadsStatement{}
	}
	query := url.Values{"audit_log": {strconv.FormatInt(kept.Audit.Number, 10)}, "alerts": {strconv.FormatInt(kept.Alerts.Number, 10)}}
	status, answer, err := s.ask(ctx, http.MethodGet, query.Encode(), nil, "heads")
	if err != nil {
		return fail(err)
	}
	if status != http.StatusOK {
		return fail(fmt.Errorf("the Auditor answered status %d: %.300q", status, answer))
	}
	var a ledger.HeadsAnswer
	if err := json.Unmarshal(answer, &a); err != nil {
		return fail(fmt.Errorf("the answer could not be read: %w", err))
	}
	got, ok := signedHeads(keys, a)
	if !ok || got.KeptAudit.Number != kept.Audit.Number || got.KeptAlerts.Number != kept.Alerts.Number {
		return fail(errors.New("the answer is not the Auditor's signed answer to this question"))
	}

	var wrong []string
	for _, c := range []struct {
		what              string
		kept, now, atKept ledger.Head
	}{{"audit log", kept.Audit, got.Audit, got.KeptAudit}, {"alerts", kept.Alerts, got.Alerts, got.KeptAlerts}} {
		switch {
		case c.now.Number < c.kept.Number:
			wrong = append(wrong, fmt.Sprintf("%s: %d kept, %d now", c.what, c.kept.Number, c.now.Number))
		case c.atKept.Code != c.kept.Code:
			wrong = append(wrong, fmt.Sprintf("%s: entry %d changed", c.what, c.kept.Number))
		}
	}
	problem := strings.Join(wrong, "; ")

	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback() // no effect after Commit
	if _, err := tx.ExecContext(ctx, `INSERT INTO auditor_heads (received_at, statement, sig) VALUES ($1, $2, $3)`,
		now.UTC(), a.Statement, a.Sig); err != nil {
		return fail(err)
	}
	if problem != "" {
		if err := auditlog.Queue(ctx, tx, auditlog.Event{Time: now, Action: auditlog.ActionHead, Target: problem, Result: "alert"}); err != nil {
			return fail(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	return problem, nil
}

// signedHeads reads an answer; ok says that the Auditor signed it, with a key that counted at the time it states.
func signedHeads(keys ledger.Keys, a ledger.HeadsAnswer) (s ledger.HeadsStatement, ok bool) {
	if err := json.Unmarshal(a.Statement, &s); err != nil || s.Kind != ledger.HeadsKind || s.Alg != ledger.Alg {
		return s, false
	}
	stated, err := time.Parse(time.RFC3339, s.Time)
	return s, err == nil && keys.Signed(a.Statement, a.Sig, math.MaxInt64, stated)
}

// keptHeads is the newest kept statement that the Auditor signed, and when it was taken. A row that it did not
// sign, which only a change by hand can make, is passed over. nil when there is none.
//
// limit: whoever can write to the main database can add an older genuine statement again, and so hide what was
// changed on the Auditor since then. That takes both servers. Upgrade path: take the one with the latest signed time.
func (s *Sender) keptHeads(ctx context.Context, keys ledger.Keys) (*ledger.HeadsStatement, time.Time, error) {
	rows, err := s.conn.QueryContext(ctx, `SELECT received_at, statement, sig FROM auditor_heads ORDER BY received_at DESC`)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var at time.Time
		var a ledger.HeadsAnswer
		if err := rows.Scan(&at, &a.Statement, &a.Sig); err != nil {
			return nil, time.Time{}, err
		}
		if st, ok := signedHeads(keys, a); ok {
			return &st, at, nil
		}
	}
	return nil, time.Time{}, rows.Err()
}
