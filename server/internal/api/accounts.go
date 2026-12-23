package api

// The users and sessions that the pages of one server sign in against. The main server's are in its database
// (below). The Auditor server serves the same sign-in from its own accounts (package auditor), and the two share
// nothing (CLAUDE.md §6).

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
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
	// HasCredentials tells whether a password is set.
	HasCredentials(ctx context.Context, userID string) (bool, error)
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

func (d dbAccounts) HasCredentials(ctx context.Context, userID string) (set bool, err error) {
	err = d.cfg.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user_secrets WHERE user_id = $1)`, userID).Scan(&set)
	return set, err
}
