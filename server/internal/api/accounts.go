package api

// The users and sessions that the pages of one server sign in against. The main server's are in its database
// (below). The Auditor server serves the same sign-in from its own accounts (package auditor), and the two share
// nothing (CLAUDE.md §6).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// Accounts is what sign-in, account set-up and the router need of one server's users and sessions.
type Accounts interface {
	auth.Store
	// Cookie is the name of the session cookie. Cookies do not tell two ports of one host apart, so each server
	// has its own.
	Cookie() string
	// Alerts is the number of incidents to show the officer. known is false where the number is not shown or
	// cannot be had.
	Alerts(ctx context.Context, role auth.Role) (n int, known bool)
	// Lookup returns the live session of token by this server's clock, or auth.ErrNoSession, and counts as use.
	Lookup(ctx context.Context, token string) (auth.Session, error)
	// SignOut ends the session and records e, both or neither.
	SignOut(ctx context.Context, token string, e auditlog.Event) error
	// Registered returns the user as the working copy has it: the cheap first look.
	Registered(ctx context.Context, userID string) (users.User, bool, error)
	// Current returns the user as the ledger has it.
	Current(ctx context.Context, userID string) (users.User, bool, error)
	// Renewed returns what the officer of sess set alone since the sign-in before this one, the newest first.
	Renewed(ctx context.Context, sess auth.Session) ([]Renewed, error)
}

// Renewed is one factor that an officer set alone (D-75), as /api/me tells it.
type Renewed struct {
	Factor string `json:"factor"` // "password" or "authenticator"
	At     string `json:"at"`
	Block  int64  `json:"block,omitempty"` // of the ledger, on the main server
}

// dbAccounts is Accounts of the main server.
type dbAccounts struct {
	auth.Store
	cfg   Config
	lists *auth.RevocationLists
}

// accounts returns cfg.Accounts, or those of the main server's database.
func (cfg Config) accounts() Accounts {
	if cfg.Accounts != nil {
		return cfg.Accounts
	}
	return dbAccounts{Store: auth.Database(cfg.DB), cfg: cfg, lists: &auth.RevocationLists{DB: cfg.DB}}
}

func (dbAccounts) Cookie() string { return CookieName }

// Alerts counts the incidents whose hold lasts, for the Lab Manager (FR-ALR-01). With no answer of the Auditor
// server no number is given: the page Alerts says that it cannot be reached.
func (d dbAccounts) Alerts(ctx context.Context, role auth.Role) (int, bool) {
	if role != auth.LabManager {
		return 0, false
	}
	incidents, err := d.cfg.Auditor.Incidents(ctx)
	if err != nil {
		slog.Warn("api: the number of alerts is not known", "err", err)
		return 0, false
	}
	return lasting(incidents), true
}

func (d dbAccounts) Lookup(ctx context.Context, token string) (auth.Session, error) {
	return auth.Sessions{DB: d.cfg.DB}.Lookup(ctx, token, time.Now())
}

func (d dbAccounts) SignOut(ctx context.Context, token string, e auditlog.Event) error {
	err := auth.Sessions{DB: d.cfg.DB}.SignOut(ctx, token, func(tx *sql.Tx) error {
		return auditlog.Queue(ctx, tx, e)
	})
	if err == nil {
		auditlog.Written(ctx)
	}
	return err
}

func (d dbAccounts) Registered(ctx context.Context, userID string) (users.User, bool, error) {
	u := users.User{UserID: userID}
	var role string
	var fpr []byte
	err := d.cfg.DB.QueryRowContext(ctx, `SELECT name, role, cert_sha256, active FROM users WHERE user_id = $1`, userID).
		Scan(&u.Name, &role, &fpr, &u.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return users.User{}, false, nil
	}
	if err != nil {
		return users.User{}, false, err
	}
	u.Role = auth.Role(role)
	copy(u.CertSHA256[:], fpr)
	return u, true, nil
}

func (d dbAccounts) Current(ctx context.Context, userID string) (users.User, bool, error) {
	return users.Current(ctx, d.cfg.DB, userID, d.cfg.Roots, d.lists)
}

// Renewed reads the officer's account.renewed blocks, which the owner of this database cannot remove unseen.
//
// The blocks are read from the newest, to the first that is older than the sign-in before.
func (d dbAccounts) Renewed(ctx context.Context, sess auth.Session) ([]Renewed, error) {
	var before sql.NullTime
	if err := d.cfg.DB.QueryRowContext(ctx, `SELECT max(at) FROM sign_ins WHERE user_id = $1 AND no < $2`,
		sess.UserID, sess.SignInNo).Scan(&before); err != nil {
		return nil, fmt.Errorf("read the sign-in before: %w", err)
	}
	rows, err := d.cfg.DB.QueryContext(ctx, `SELECT envelope FROM ledger_blocks WHERE case_ref IS NULL ORDER BY n DESC`)
	if err != nil {
		return nil, fmt.Errorf("read the renewals: %w", err)
	}
	defer rows.Close()
	var out []Renewed
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("read the renewals: %w", err)
		}
		e, err := ledger.ParseEnvelope(raw)
		if err != nil {
			slog.Error("api: a block of no case cannot be read", "err", err) // the Auditor's comparison reports it
			continue
		}
		// The time of a block has whole seconds.
		if before.Valid && e.SavedAt.Before(before.Time.Truncate(time.Second)) {
			break
		}
		var c struct {
			Action, Actor string
			Data          struct{ Factor any }
		}
		// The data of other actions need not fit these fields.
		if json.Unmarshal(e.Content, &c) != nil || c.Action != actionRenewed || c.Actor != sess.UserID {
			continue
		}
		if factor, ok := c.Data.Factor.(string); ok {
			out = append(out, Renewed{Factor: factor, At: e.SavedAt.UTC().Format(stamp), Block: e.N})
		}
	}
	return out, rows.Err()
}
