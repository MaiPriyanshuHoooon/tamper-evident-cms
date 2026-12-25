package api

// The officer is told of a change to his or her account (FR-ADM-04): at the next sign-in after it, in /api/me.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// accountChange is what /api/me says of one change. Its fields are text, as the other fields of /api/me are: the
// newest change in fields of its own, those before it as one text of JSON.
type accountChange struct {
	Block       int64  `json:"block"`
	At          string `json:"at"`
	Role        string `json:"role"`
	Active      bool   `json:"active"`
	ProposedBy  string `json:"proposed_by"`
	ConfirmedBy string `json:"confirmed_by"`
	Reset       string `json:"reset,omitempty"`    // of a reset of sign-in: what was reset
	NewCert     string `json:"new_cert,omitempty"` // the SHA-256 of the certificate, when it was replaced
}

// tell puts the changes, newest first, into the answer of /api/me.
func tell(me map[string]any, changes []accountChange) error {
	if len(changes) == 0 {
		return nil
	}
	c := changes[0]
	me["account_changed_block"] = strconv.FormatInt(c.Block, 10)
	me["account_changed_at"], me["account_changed_role"] = c.At, c.Role
	me["account_changed_active"] = strconv.FormatBool(c.Active)
	me["account_changed_proposed_by"], me["account_changed_confirmed_by"] = c.ProposedBy, c.ConfirmedBy
	if c.Reset != "" {
		me["account_changed_reset"] = c.Reset
	}
	if c.NewCert != "" {
		me["account_changed_new_cert"] = c.NewCert
	}
	if len(changes) > 1 {
		earlier, err := json.Marshal(changes[1:])
		if err != nil {
			return err
		}
		me["account_changes_earlier"] = string(earlier)
	}
	return nil
}

// accountChanges are the confirmed changes of the officer's record saved since the sign-in before this one, the
// newest first. A record whose last block cannot be read gives no notice, so that it does not stop the page: the
// Auditor's comparison is what reports such a block.
func (s *signIns) accountChanges(ctx context.Context, sess *auth.Session) ([]accountChange, error) {
	var envelope []byte
	var before sql.NullTime
	err := s.cfg.DB.QueryRowContext(ctx, `SELECT b.envelope, (SELECT max(at) FROM sign_ins WHERE user_id = u.user_id AND no < $2)
		FROM users u JOIN ledger_blocks b ON b.n = u.last_block WHERE u.user_id = $1`,
		sess.UserID, sess.SignInNo).Scan(&envelope, &before)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the last change of the account: %w", err)
	}
	e, err := ledger.ParseEnvelope(envelope)
	if err != nil {
		slog.Error("api: the last block of a user record cannot be read", "user", sess.UserID, "err", err)
		return nil, nil
	}
	// The time of a block has whole seconds.
	new := func(at time.Time) bool { return !before.Valid || !at.Before(before.Time.Truncate(time.Second)) }
	if !new(e.SavedAt) {
		return nil, nil // so that the older blocks need not be read
	}
	changes, err := s.changesUpTo(ctx, e.N)
	if err != nil {
		return nil, err
	}
	name := func(id string) (string, error) {
		u, found, err := s.accounts.Registered(ctx, id)
		if !found {
			return id, err
		}
		return u.Name, err
	}
	var out []accountChange
	for _, c := range slices.Backward(changes) {
		if c.UserID != sess.UserID || !new(c.At) {
			continue
		}
		a := accountChange{Block: c.Block, At: c.At.UTC().Format(stamp), Role: c.Role, Active: c.Active, Reset: c.Reset,
			NewCert: c.NewCertSHA256}
		if a.ProposedBy, err = name(c.ProposedBy); err != nil {
			return nil, err
		}
		if a.ConfirmedBy, err = name(c.ConfirmedBy); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// changesUpTo are the confirmed changes of users up to block n. A block that cannot be read gives none, as in
// accountChange.
//
// limit: every block of no case up to n is read, as for the resets at each sign-in.
func (s *signIns) changesUpTo(ctx context.Context, n int64) ([]users.Change, error) {
	rows, err := s.cfg.DB.QueryContext(ctx, `SELECT envelope FROM ledger_blocks WHERE case_ref IS NULL AND n <= $1 ORDER BY n`, n)
	if err != nil {
		return nil, fmt.Errorf("read the changes of users: %w", err)
	}
	defer rows.Close()
	var blocks []ledger.Block
	for rows.Next() {
		var b ledger.Block
		if err := rows.Scan(&b.Envelope); err != nil {
			return nil, fmt.Errorf("read the changes of users: %w", err)
		}
		blocks = append(blocks, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the changes of users: %w", err)
	}
	changes, err := users.Changes(blocks)
	if err != nil {
		slog.Error("api: the changes of users cannot be read", "err", err)
		return nil, nil
	}
	return changes, nil
}
