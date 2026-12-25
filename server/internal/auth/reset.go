package auth

// A forgotten password or a lost authenticator is replaced after two persons have said so in the ledger
// (FR-ADM-04, ADR-042). A stored secret says under which reset it was set; it is good only while that is the
// newest reset the ledger holds. So the old password and code stop working with the confirmation, and an older row
// put back does not bring them again.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Reset is the newest reset of one factor. Block is its confirming block, 0 for never, and At the time of that block.
type Reset struct {
	Block int64
	At    time.Time
}

// Resets are those of one account.
type Resets struct{ Password, Authenticator Reset }

// Stamps says under which reset the password and the authenticator of a stored account were set.
type Stamps struct{ Password, Authenticator int64 }

// Stamps are those of secrets set now.
func (r Resets) Stamps() Stamps { return Stamps{r.Password.Block, r.Authenticator.Block} }

// The action of the block by which an officer alone set one factor anew (D-75).
const actionRenewed = "account.renewed"

// ResetsIn reads the resets of userID from the envelopes of the blocks of no case, in block order. The blocks were
// judged when they were saved. A block that cannot be read is logged and passed over: a damaged ledger is what the
// Auditor finds and holds, and the officers must still sign in to deal with it.
func ResetsIn(userID string, envelopes [][]byte) Resets { return resetsIn(userID, envelopes, false) }

// resetsIn is ResetsIn. With renewals, the officer's own renewals count too: the stored account must name the
// block of the newest one. They do not count on the Auditor server, whose secrets are renewed on that server.
func resetsIn(userID string, envelopes [][]byte, renewals bool) (out Resets) {
	proposed := map[string]string{} // by the proposal's one-time ID: what it resets
	for _, raw := range envelopes {
		e, err := ledger.ParseEnvelope(raw)
		var c struct {
			Action, Actor, ID string
			Data              struct {
				UserID string `json:"user_id"`
				Reset  string `json:"reset"`
				// Of a confirmation.
				Proposal string `json:"proposal"`
				// Of a renewal.
				Factor string `json:"factor"`
			}
		}
		if err == nil && json.Unmarshal(e.Content, &c) != nil {
			// The data of other actions need not fit these fields.
			continue
		}
		if err != nil {
			slog.Error("auth: a block of no case cannot be read", "err", err)
			continue
		}
		switch c.Action {
		case actionRenewed:
			// No time: no set-up follows a renewal, so there is no time in which one is allowed.
			if renewals && c.Actor == userID && c.Data.Factor == "password" {
				out.Password = Reset{Block: e.N}
			}
			if renewals && c.Actor == userID && c.Data.Factor == "authenticator" {
				out.Authenticator = Reset{Block: e.N}
			}
		case "user.proposed":
			if c.Data.UserID == userID && c.Data.Reset != "" {
				proposed[c.ID] = c.Data.Reset
			}
		case "user.confirmed":
			what := proposed[c.Data.Proposal]
			now := Reset{Block: e.N, At: e.SavedAt}
			if what == "password" || what == "both" {
				out.Password = now
			}
			if what == "authenticator" || what == "both" {
				out.Authenticator = now
			}
		}
	}
	return out
}

func (d database) Resets(ctx context.Context, userID string) (Resets, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT envelope FROM ledger_blocks WHERE case_ref IS NULL ORDER BY n`)
	if err != nil {
		return Resets{}, fmt.Errorf("auth: read the resets: %w", err)
	}
	defer rows.Close()
	// limit: every block of no case is read at each sign-in. They are the user changes, holds and lists: few. Upgrade
	// path: keep them in memory as the Auditor does.
	var envelopes [][]byte
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return Resets{}, fmt.Errorf("auth: read the resets: %w", err)
		}
		envelopes = append(envelopes, raw)
	}
	if err := rows.Err(); err != nil {
		return Resets{}, fmt.Errorf("auth: read the resets: %w", err)
	}
	return resetsIn(userID, envelopes, true), nil
}

// EndSignIns ends, inside tx, every session of userID, and stops a sign-in that is under way: it stores the code
// step only if the step is still the one it read.
func EndSignIns(ctx context.Context, tx *sql.Tx, userID string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE user_secrets SET totp_last_step = totp_last_step + 1 WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("auth: end sign-ins: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("auth: end sign-ins: %w", err)
	}
	return nil
}

// Renewal is one factor of an account that the officer set anew (D-75).
type Renewal struct {
	Factor       string // "password" or "authenticator"
	PasswordHash string // to store: the new one, or the one kept
	Secret       []byte // the authenticator secret to store: the new one, or the one kept
	Step         int64  // no code of this step or an earlier one signs in afterwards
	Before       StoredAccount
}

// ErrChanged means that the stored account is no longer the one that was judged.
var ErrChanged = errors.New("auth: the account changed meanwhile")

// RenewIn stores on the main server, inside tx, what r renews, under the block that records it: it commits with
// that block. It ends every session of the user and records e.
func (s Secrets) RenewIn(ctx context.Context, tx *sql.Tx, block int64, r Renewal, e auditlog.Event) error {
	set := r.Before.Set
	if r.Factor == "password" {
		set.Password = block
	} else {
		set.Authenticator = block
	}
	sealed, err := s.seal(e.UserID, set, r.PasswordHash, r.Secret)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE user_secrets SET password_hash = $2, totp_enc = $3, totp_last_step = $4,
		password_reset = $5, totp_reset = $6 WHERE user_id = $1 AND totp_enc = $7 AND totp_last_step = $8`,
		e.UserID, r.PasswordHash, sealed, r.Step, set.Password, set.Authenticator, r.Before.SealedSecret, r.Before.LastTOTPStep)
	if err != nil {
		return fmt.Errorf("auth: renew: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("auth: renew: %w", err)
	} else if n != 1 {
		return ErrChanged
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, e.UserID); err != nil {
		return fmt.Errorf("auth: renew: %w", err)
	}
	return auditlog.Queue(ctx, tx, e)
}
