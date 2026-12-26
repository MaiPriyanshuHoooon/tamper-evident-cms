// Package auditlog is the form of an audit event (FR-LOG-01) and its queue on the main server. The events wait
// in audit_queue until the Auditor server has stored them.
package auditlog

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Event is one audit record (SDS §2.5). It never holds a secret.
type Event struct {
	Time   time.Time
	UserID string
	Role   string
	IP     string
	Action string
	Target string
	Result string
}

// ActionHead is the event of the main server that the Auditor's log or alerts no longer hold what the Auditor
// stated before (FR-AUD-13). The Auditor server raises an alert for it.
const ActionHead = "auditor.head"

// MaxBytes is the largest stored event. Queue keeps every event well below it.
const MaxBytes = 4 << 10

const timeForm = "2006-01-02T15:04:05Z"

// Execer is satisfied by *sql.DB and *sql.Tx, so an event can join a transaction.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Queue stores e as canonical JSON (RFC 8785) in audit_queue. The time is written in UTC, cut to whole seconds.
// Action and result are required. Text that may come from a caller is cut short and made safe to store, so that
// no request can keep its own event out of the log.
//
// An event queued outside a transaction is the event of the request in ctx. After a commit of a transaction that
// queued one, the caller says so with Written.
func Queue(ctx context.Context, x Execer, e Event) error {
	canon, err := Encode(e)
	if err != nil {
		return err
	}
	if _, err := x.ExecContext(ctx, `INSERT INTO audit_queue (event) VALUES ($1)`, canon); err != nil {
		return fmt.Errorf("auditlog: queue: %w", err)
	}
	if _, own := x.(*sql.DB); own {
		Written(ctx)
	}
	return nil
}

// Encode is the stored form of e, the one that Queue writes.
func Encode(e Event) ([]byte, error) {
	if e.Action == "" || e.Result == "" {
		return nil, errors.New("auditlog: action and result are required")
	}
	raw, err := json.Marshal(map[string]string{
		"time":    e.Time.UTC().Truncate(time.Second).Format(timeForm),
		"user_id": clean(e.UserID, 64), "role": clean(e.Role, 32), "ip": clean(e.IP, 64),
		"action": clean(e.Action, 160), "target": shortList(e.Target, 100), "result": clean(e.Result, 80),
	})
	if err != nil {
		return nil, fmt.Errorf("auditlog: encode: %w", err)
	}
	canon, err := ledger.Canonical(raw)
	if err != nil {
		return nil, fmt.Errorf("auditlog: canonical: %w", err)
	}
	return canon, nil
}

// clean makes s text that the databases can hold (no zero byte, valid UTF-8), without control characters, and at
// most max bytes long.
func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, strings.ToValidUTF8(s, string(unicode.ReplacementChar)))
	if len(s) > max {
		s = strings.ToValidUTF8(s[:max], "") // no half character
	}
	return s
}

// shortList is clean for a text of several words, such as case numbers: a text that is too long is cut between
// two words and says how many are left out. A single word that is too long is cut as any text.
func shortList(s string, max int) string {
	all := clean(s, len(s)*len(string(unicode.ReplacementChar))) // no cut: a replaced byte may grow
	if len(all) <= max {
		return all
	}
	words := strings.Split(all, " ")
	for n := len(words) - 1; n > 0; n-- {
		if short := fmt.Sprintf("%s and %d more", strings.Join(words[:n], " "), len(words)-n); len(short) <= max {
			return short
		}
	}
	return clean(all, max)
}

// Parse reads one stored event. It takes only the seven fields, as text, with an action, a result and a time.
func Parse(raw []byte) (Event, error) {
	fail := func(what string) (Event, error) { return Event{}, errors.New("auditlog: not an event: " + what) }
	if len(raw) > MaxBytes {
		return fail("too long")
	}
	var f struct {
		Time   string `json:"time"`
		UserID string `json:"user_id"`
		Role   string `json:"role"`
		IP     string `json:"ip"`
		Action string `json:"action"`
		Target string `json:"target"`
		Result string `json:"result"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return fail("not the expected object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return fail("more than one value")
	}
	at, err := time.Parse(timeForm, f.Time)
	// The databases do not hold every year that the form can write.
	if err != nil || at.Year() < 1970 {
		return fail("time")
	}
	e := Event{Time: at, UserID: f.UserID, Role: f.Role, IP: f.IP, Action: f.Action, Target: f.Target, Result: f.Result}
	if e.Action == "" || e.Result == "" {
		return fail("action and result are required")
	}
	for _, s := range []string{e.UserID, e.Role, e.IP, e.Action, e.Target, e.Result} {
		if strings.ContainsRune(s, 0) {
			return fail("a zero byte")
		}
	}
	return e, nil
}
