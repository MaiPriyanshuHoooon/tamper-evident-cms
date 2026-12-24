package api

// The officer is told of a change to his or her account (FR-ADM-04): at the next sign-in after it, in /api/me.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// accountChange is what /api/me says of the change. Its fields are text, as the other fields of /api/me are.
type accountChange struct {
	At, Role, ProposedBy, ConfirmedBy string
	Reset                             string // of a reset of sign-in: what was reset
	Active                            bool
}

func (c *accountChange) add(me map[string]any) {
	me["account_changed_at"], me["account_changed_role"] = c.At, c.Role
	me["account_changed_active"] = strconv.FormatBool(c.Active)
	me["account_changed_proposed_by"], me["account_changed_confirmed_by"] = c.ProposedBy, c.ConfirmedBy
	if c.Reset != "" {
		me["account_changed_reset"] = c.Reset
	}
}

// accountChange is the change that put the officer's record in force, if it was saved since the sign-in before this
// one; nil otherwise. A record whose last block cannot be read gives no notice, so that it does not stop the page:
// the Auditor's comparison is what reports such a block.
func (s *signIns) accountChange(ctx context.Context, sess *auth.Session) (*accountChange, error) {
	var confirmation ledger.Block
	var before sql.NullTime
	err := s.cfg.DB.QueryRowContext(ctx, `SELECT b.envelope, (SELECT max(at) FROM sign_ins WHERE user_id = u.user_id AND no < $2)
		FROM users u JOIN ledger_blocks b ON b.n = u.last_block WHERE u.user_id = $1`,
		sess.UserID, sess.SignInNo).Scan(&confirmation.Envelope, &before)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the last change of the account: %w", err)
	}
	e, err := ledger.ParseEnvelope(confirmation.Envelope)
	if err != nil {
		slog.Error("api: the last block of a user record cannot be read", "user", sess.UserID, "err", err)
		return nil, nil
	}
	var content struct {
		Data struct {
			Proposal string `json:"proposal"`
		} `json:"data"`
	}
	if err := json.Unmarshal(e.Content, &content); err != nil {
		return nil, fmt.Errorf("read the last change of the account: %w", err)
	}
	// The time of a block has whole seconds.
	if before.Valid && e.SavedAt.Before(before.Time.Truncate(time.Second)) {
		return nil, nil
	}
	var proposal ledger.Block
	err = s.cfg.DB.QueryRowContext(ctx, `SELECT envelope FROM ledger_blocks WHERE action_id = $1`,
		content.Data.Proposal).Scan(&proposal.Envelope)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // the last block of the record is not a confirmation
	}
	if err != nil {
		return nil, fmt.Errorf("read the proposal of the last change: %w", err)
	}
	changes, err := users.Changes([]ledger.Block{proposal, confirmation})
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	c := changes[0]
	name := func(id string) (string, error) {
		u, found, err := s.accounts.Registered(ctx, id)
		if !found {
			return id, err
		}
		return u.Name, err
	}
	out := &accountChange{At: c.At.UTC().Format(stamp), Role: c.Role, Active: c.Active, Reset: c.Reset}
	if out.ProposedBy, err = name(c.ProposedBy); err != nil {
		return nil, err
	}
	if out.ConfirmedBy, err = name(c.ConfirmedBy); err != nil {
		return nil, err
	}
	return out, nil
}
