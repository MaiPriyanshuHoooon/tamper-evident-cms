package auditor

// Changes of users that somebody has to look at (M2 audit S1, S2). The Super Admin and the Lab Manager together can
// change any record, the Auditor's too (FR-ADM-05), so the Auditor server says so when the block arrives.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// AlertAuditorChanged is a change to the record of a user who is, or was, an Auditor.
const AlertAuditorChanged = "auditor_changed"

// AlertCertificateAndReset is one account with a new certificate and, within 7 days, a reset of its sign-in (either
// first) or a new password or authenticator set by its officer (after the certificate).
const AlertCertificateAndReset = "certificate_and_reset"

// AlertSecondSetUp is a password and authenticator set up again with no reset between.
const AlertSecondSetUp = "second_setup"

// takeoverWindow is how close a new certificate and new sign-in secrets of one account are to be an alert.
const takeoverWindow = 7 * 24 * time.Hour

// actionRenewed is the block of an officer's own new password or authenticator.
const actionRenewed = "account.renewed"

// userAlerts raises the alerts of block b, which tx has just stored, if it confirms a change of a user or says that
// an officer set a new password or authenticator.
//
// limit: every block of no case is read again for each of them. They are few.
func (a *Auditor) userAlerts(ctx context.Context, tx *sql.Tx, b ledger.Block) error {
	if b.CaseRef != "" {
		return nil
	}
	blocks, err := storedBlocks(ctx, tx, `SELECT envelope FROM public.blocks WHERE case_ref IS NULL AND n <= $1 ORDER BY n`, b.N)
	if err != nil {
		return err
	}
	changes, err := users.Changes(blocks)
	if err != nil {
		return err
	}
	if len(changes) == 0 || changes[len(changes)-1].Block != b.N {
		return a.renewalAlert(ctx, tx, b, changes)
	}
	c, earlier := changes[len(changes)-1], changes[:len(changes)-1]
	auditor := string(auth.Auditor)
	// The first Auditor of a ledger is made at installation, before which there was nobody to take over.
	if (c.Role == auditor || c.WasRole == auditor) &&
		slices.ContainsFunc(earlier, func(e users.Change) bool { return e.Role == auditor }) {
		if err := a.changeAlert(ctx, tx, AlertAuditorChanged, c, "the record of an Auditor was changed"); err != nil {
			return err
		}
	}
	// A new token and new secrets are all that another person needs to work as this user.
	other := func(e users.Change) bool {
		return e.UserID == c.UserID && c.At.Sub(e.At) <= takeoverWindow &&
			(c.Reset != "" && e.NewCertSHA256 != "" || c.NewCertSHA256 != "" && e.Reset != "")
	}
	if slices.ContainsFunc(earlier, other) {
		return a.changeAlert(ctx, tx, AlertCertificateAndReset, c, "a new certificate and a reset of sign-in within 7 days")
	}
	return nil
}

// renewalAlert raises the alert of block b if it is account.renewed of a user whose certificate was replaced no
// more than takeoverWindow before: whoever holds the new token sets the next secret with it.
func (a *Auditor) renewalAlert(ctx context.Context, tx *sql.Tx, b ledger.Block, changes []users.Change) error {
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		return fmt.Errorf("auditor: read block %d: %w", b.N, err)
	}
	var c struct {
		Action, Actor string
		Data          struct {
			Factor string `json:"factor"`
		}
	}
	if err := json.Unmarshal(e.Content, &c); err != nil {
		return fmt.Errorf("auditor: read block %d: %w", b.N, err)
	}
	if c.Action != actionRenewed {
		return nil
	}
	for _, earlier := range slices.Backward(changes) {
		if earlier.UserID == c.Actor && earlier.NewCertSHA256 != "" && e.SavedAt.Sub(earlier.At) <= takeoverWindow {
			reason := fmt.Sprintf("a new certificate in block %d and a new %s set in block %d within 7 days: user %s, role %s",
				earlier.Block, c.Data.Factor, b.N, earlier.UserID, earlier.Role)
			if _, err := a.raise(ctx, tx, AlertCertificateAndReset, nil, reason); err != nil {
				return err
			}
			log.Printf("cms-auditor: alert: %s", reason)
			return nil
		}
	}
	return nil
}

// changeAlert stores one alert about the confirmed change c.
func (a *Auditor) changeAlert(ctx context.Context, tx *sql.Tx, kind string, c users.Change, what string) error {
	parts := []string{fmt.Sprintf("%s in block %d: user %s, role %s", what, c.Block, c.UserID, c.Role)}
	if c.WasRole == "" {
		parts = append(parts, "a new user")
	}
	if !c.Active {
		parts = append(parts, "deactivated")
	}
	if c.NewCertSHA256 != "" {
		parts = append(parts, "certificate replaced, SHA-256 "+c.NewCertSHA256)
	}
	if c.Reset != "" {
		parts = append(parts, "reset of "+c.Reset)
	}
	parts = append(parts, "proposed by "+c.ProposedBy, "confirmed by "+c.ConfirmedBy)
	reason := strings.Join(parts, ", ")
	if _, err := a.raise(ctx, tx, kind, nil, reason); err != nil {
		return err
	}
	log.Printf("cms-auditor: alert: %s", reason)
	return nil
}

// setUpAlert raises the alert of entry v of the main server's audit log, if it says that a user set up a password
// and authenticator again although no reset has been confirmed since the set-up before (M2 audit S7). The main
// server allows that only where the stored account is gone. It is called before v is stored, in tx.
func (a *Auditor) setUpAlert(ctx context.Context, tx *sql.Tx, v AuditEntry) error {
	if v.Action != "account.setup" || v.Result != "ok" {
		return nil
	}
	var last sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT max(time) FROM public.audit_log
		WHERE main_no IS NOT NULL AND action = 'account.setup' AND result = 'ok' AND user_id = $1`, v.UserID).Scan(&last); err != nil {
		return fmt.Errorf("auditor: the set-ups before: %w", err)
	}
	if !last.Valid {
		return nil
	}
	blocks, _, err := a.userRecords(ctx, tx)
	if err != nil {
		return err
	}
	envelopes := make([][]byte, len(blocks))
	for i, b := range blocks {
		envelopes[i] = b.Envelope
	}
	resets := auth.ResetsIn(v.UserID, envelopes)
	// The time of a block has whole seconds.
	since := last.Time.Truncate(time.Second)
	if !resets.Password.At.Before(since) || !resets.Authenticator.At.Before(since) {
		return nil
	}
	reason := fmt.Sprintf("user %s set up a password and authenticator again, and no reset was confirmed since the set-up "+
		"before: the stored account was removed on the main server, or the main database was put back", v.UserID)
	if _, err := a.raise(ctx, tx, AlertSecondSetUp, nil, reason); err != nil {
		return err
	}
	log.Printf("cms-auditor: alert: %s", reason)
	return nil
}
