package auth

// A forgotten password or a lost authenticator is replaced after two persons have said so in the ledger
// (FR-ADM-04, ADR-042). A stored secret says under which reset it was set; it is good only while that is the
// newest reset the ledger holds. So the old password and code stop working with the confirmation, and an older row
// put back does not bring them again.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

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

// ResetsIn reads the resets of userID from the envelopes of the blocks of no case, in block order. The blocks were
// judged when they were saved. A block that cannot be read is logged and passed over: a damaged ledger is what the
// Auditor finds and holds, and the officers must still sign in to deal with it.
func ResetsIn(userID string, envelopes [][]byte) (out Resets) {
	proposed := map[string]string{} // by the proposal's one-time ID: what it resets
	for _, raw := range envelopes {
		e, err := ledger.ParseEnvelope(raw)
		var c struct {
			Action, ID string
			Data       struct {
				UserID string `json:"user_id"`
				Reset  string `json:"reset"`
				// Of a confirmation.
				Proposal string `json:"proposal"`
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
	return ResetsIn(userID, envelopes), nil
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
