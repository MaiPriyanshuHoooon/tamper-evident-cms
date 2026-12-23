package auth

// Where the accounts and sessions of one server are kept. The main server keeps them in the tables of its own
// database (Database, below); the Auditor server keeps its own, and they share nothing (CLAUDE.md §6).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
)

// Store is the accounts and sessions of one server, as sign-in and account set-up use them.
type Store interface {
	// Account returns the account of userID, and false if there is none with a password.
	Account(ctx context.Context, userID string) (StoredAccount, bool, error)
	// NewCredentials stores the first password and sealed authenticator secret of e.UserID and records e, both
	// or neither. It returns ErrAlreadySet rather than replace.
	NewCredentials(ctx context.Context, passwordHash string, sealed []byte, step int64, e auditlog.Event) error
	// StartSession stores the used TOTP step, a session and the "signin ok" event, all or none. It returns
	// ErrReplay when the step was used meanwhile.
	StartSession(ctx context.Context, acct Account, step int64, ip string, now time.Time) (string, Session, error)
	// Record puts one event into the audit log.
	Record(ctx context.Context, e auditlog.Event) error
	// Lists is the database that holds this server's lists of cancelled certificates.
	Lists() *sql.DB
}

// StoredAccount is an account as it is stored: the authenticator secret is still sealed.
type StoredAccount struct {
	Account      // TOTPSecret is empty
	Role         string
	SealedSecret []byte
}

// ErrReplay means another sign-in used the TOTP step first.
var ErrReplay = errors.New("auth: TOTP step already used")

// Database is the Store of the main server.
func Database(db *sql.DB) Store { return database{db} }

type database struct{ db *sql.DB }

func (d database) Lists() *sql.DB { return d.db }

func (d database) Account(ctx context.Context, userID string) (a StoredAccount, found bool, err error) {
	var fpr []byte
	err = d.db.QueryRowContext(ctx, `
		SELECT u.active, u.role, u.cert_sha256, k.password_hash, k.totp_enc, k.totp_last_step
		FROM users u JOIN user_secrets k ON k.user_id = u.user_id
		WHERE u.user_id = $1`, userID).
		Scan(&a.Active, &a.Role, &fpr, &a.PasswordHash, &a.SealedSecret, &a.LastTOTPStep)
	if errors.Is(err, sql.ErrNoRows) {
		return StoredAccount{}, false, nil
	}
	if err != nil {
		return StoredAccount{}, false, fmt.Errorf("auth: load account: %w", err)
	}
	a.UserID = userID
	if copy(a.CertSHA256[:], fpr) != len(a.CertSHA256) {
		return StoredAccount{}, false, errors.New("auth: stored certificate fingerprint has the wrong length")
	}
	return a, true, nil
}

func (d database) NewCredentials(ctx context.Context, passwordHash string, sealed []byte, step int64, e auditlog.Event) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auth: begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	res, err := tx.ExecContext(ctx, `
		INSERT INTO user_secrets (user_id, password_hash, totp_enc, totp_last_step)
		VALUES ($1, $2, $3, $4) ON CONFLICT (user_id) DO NOTHING`,
		e.UserID, passwordHash, sealed, step)
	if err != nil {
		return fmt.Errorf("auth: store credentials: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("auth: store credentials: %w", err)
	} else if n != 1 {
		return ErrAlreadySet
	}
	if err := auditlog.Queue(ctx, tx, e); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auth: commit: %w", err)
	}
	auditlog.Written(ctx)
	return nil
}

func (d database) Record(ctx context.Context, e auditlog.Event) error {
	return auditlog.Queue(ctx, d.db, e)
}

// StartSession stores the used step, the session and the "ok" event in one transaction.
func (d database) StartSession(ctx context.Context, acct Account, step int64, ip string, now time.Time) (string, Session, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return "", Session{}, fmt.Errorf("auth: begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	res, err := tx.ExecContext(ctx,
		`UPDATE user_secrets SET totp_last_step = $1 WHERE user_id = $2 AND totp_last_step = $3`,
		step, acct.UserID, acct.LastTOTPStep)
	if err != nil {
		return "", Session{}, fmt.Errorf("auth: store TOTP step: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return "", Session{}, fmt.Errorf("auth: store TOTP step: %w", err)
	} else if n != 1 {
		return "", Session{}, ErrReplay
	}
	token, sess, err := createSession(ctx, tx, acct.UserID, ip, now)
	if err != nil {
		return "", Session{}, err
	}
	e := auditlog.Event{Time: now, UserID: acct.UserID, Role: string(sess.Role), IP: ip, Action: "signin", Result: "ok"}
	if err := auditlog.Queue(ctx, tx, e); err != nil {
		return "", Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", Session{}, fmt.Errorf("auth: commit: %w", err)
	}
	auditlog.Written(ctx)
	return token, sess, nil
}
