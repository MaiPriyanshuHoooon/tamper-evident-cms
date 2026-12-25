package auditor

// The accounts and sessions of the Auditor's own screens (FR-AUD-09, FR-AUTH-01 to 05): the same sign-in as the
// main server's (package api), over the Auditor's own blocks and database, on its own clock. Nobody but an
// active user with the role auditor has an account here (SDS §11).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// pageCookie is the session cookie of these pages.
const pageCookie = "__Host-cms_auditor_session"

// pageAccounts is api.Accounts on the Auditor server.
type pageAccounts struct{ a *Auditor }

func (p pageAccounts) Cookie() string { return pageCookie }

// Alerts counts the incidents whose hold lasts.
func (p pageAccounts) Alerts(ctx context.Context, _ auth.Role) (int, bool) {
	var n int
	if err := p.a.conn.QueryRowContext(ctx, `SELECT count(DISTINCT h.alert_no) FROM public.holds h WHERE NOT EXISTS
		(SELECT 1 FROM public.releases r WHERE r.alert_no = h.alert_no AND r.case_ref = h.case_ref)`).Scan(&n); err != nil {
		slog.Warn("cms-auditor: the number of alerts is not known", "err", err)
		return 0, false
	}
	return n, true
}
func (p pageAccounts) Lists() *sql.DB { return p.a.conn }

// userNow returns the record of the user as the Auditor's own blocks give it now.
func (a *Auditor) userNow(ctx context.Context, q querier, id string) (users.User, bool, error) {
	_, h, err := a.userRecords(ctx, q)
	if err != nil {
		return users.User{}, false, fmt.Errorf("auditor: %w", err)
	}
	u, known := h.At(int64(1)<<62, id)
	return u, known, nil
}

// Registered returns the user only if he or she is an Auditor: to these pages nobody else exists.
func (p pageAccounts) Registered(ctx context.Context, userID string) (users.User, bool, error) {
	u, known, err := p.a.userNow(ctx, p.a.conn, userID)
	if err != nil || !known || u.Role != auth.Auditor {
		return users.User{}, false, err
	}
	return u, true, nil
}

// Current is Registered: the Auditor's blocks are the ledger, and were checked when they arrived.
func (p pageAccounts) Current(ctx context.Context, userID string) (users.User, bool, error) {
	return p.Registered(ctx, userID)
}

// Resets are those that the Auditor's own blocks hold. They apply to the accounts of this server too: a lost
// device held the entries of both.
func (p pageAccounts) Resets(ctx context.Context, userID string) (auth.Resets, error) {
	blocks, _, err := p.a.userRecords(ctx, p.a.conn)
	if err != nil {
		return auth.Resets{}, fmt.Errorf("auditor: %w", err)
	}
	envelopes := make([][]byte, len(blocks))
	for i, b := range blocks {
		envelopes[i] = b.Envelope
	}
	return auth.ResetsIn(userID, envelopes), nil
}

func (p pageAccounts) Account(ctx context.Context, userID string) (auth.StoredAccount, bool, error) {
	var none auth.StoredAccount
	u, known, err := p.Registered(ctx, userID)
	if err != nil || !known {
		return none, false, err
	}
	s := auth.StoredAccount{Account: auth.Account{UserID: userID, Active: u.Active, CertSHA256: u.CertSHA256}, Role: string(u.Role)}
	err = p.a.conn.QueryRowContext(ctx, `SELECT password_hash, totp_enc, totp_last_step, password_reset, totp_reset
		FROM public.credentials WHERE user_id = $1`, userID).
		Scan(&s.PasswordHash, &s.SealedSecret, &s.LastTOTPStep, &s.Set.Password, &s.Set.Authenticator)
	if errors.Is(err, sql.ErrNoRows) {
		return none, false, nil
	}
	if err != nil {
		return none, false, fmt.Errorf("auditor: load account: %w", err)
	}
	return s, true, nil
}

// inTx runs f and records e in the audit log, all or none.
func (p pageAccounts) inTx(ctx context.Context, e auditlog.Event, f func(*sql.Tx) error) error {
	tx, err := p.a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if f != nil {
		if err := f(tx); err != nil {
			return err
		}
	}
	if err := p.a.recordOwn(ctx, tx, e); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	auditlog.Written(ctx)
	return nil
}

func (p pageAccounts) Record(ctx context.Context, e auditlog.Event) error {
	return p.inTx(ctx, e, nil)
}

func (p pageAccounts) NewCredentials(ctx context.Context, c auth.Credentials, e auditlog.Event) error {
	return p.inTx(ctx, e, func(tx *sql.Tx) error {
		var res sql.Result
		var err error
		if c.Replaces == nil {
			res, err = tx.ExecContext(ctx, `INSERT INTO public.credentials
				(user_id, password_hash, totp_enc, totp_last_step, password_reset, totp_reset)
				VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (user_id) DO NOTHING`,
				e.UserID, c.PasswordHash, c.Sealed, c.Step, c.Set.Password, c.Set.Authenticator)
		} else {
			res, err = tx.ExecContext(ctx, `UPDATE public.credentials SET password_hash = $2, totp_enc = $3,
				totp_last_step = $4, password_reset = $5, totp_reset = $6
				WHERE user_id = $1 AND password_reset = $7 AND totp_reset = $8`,
				e.UserID, c.PasswordHash, c.Sealed, c.Step, c.Set.Password, c.Set.Authenticator,
				c.Replaces.Password, c.Replaces.Authenticator)
		}
		if err != nil {
			return fmt.Errorf("auditor: store credentials: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return fmt.Errorf("auditor: store credentials: %w", err)
		} else if n != 1 {
			return auth.ErrAlreadySet
		}
		// The sessions of before the reset are not live again with the new password.
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.page_sessions WHERE user_id = $1`, e.UserID); err != nil {
			return fmt.Errorf("auditor: store credentials: %w", err)
		}
		return nil
	})
}

func (p pageAccounts) StartSession(ctx context.Context, acct auth.Account, step int64, ip string, now time.Time) (string, auth.Session, error) {
	none := auth.Session{}
	token, hash, err := auth.NewToken()
	if err != nil {
		return "", none, err
	}
	csrf, _, err := auth.NewToken()
	if err != nil {
		return "", none, err
	}
	// The record may have changed since the factors were checked.
	u, known, err := p.Registered(ctx, acct.UserID)
	if err != nil {
		return "", none, err
	}
	if !known || !u.Active || u.CertSHA256 != acct.CertSHA256 {
		return "", none, auth.ErrReplay
	}
	e := auditlog.Event{Time: now, UserID: acct.UserID, Role: string(auth.Auditor), IP: ip, Action: "signin", Result: "ok"}
	err = p.inTx(ctx, e, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE public.credentials SET totp_last_step = $1 WHERE user_id = $2 AND totp_last_step = $3`,
			step, acct.UserID, acct.LastTOTPStep)
		if err != nil {
			return fmt.Errorf("auditor: store TOTP step: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return fmt.Errorf("auditor: store TOTP step: %w", err)
		} else if n != 1 {
			return auth.ErrReplay
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.page_sessions (id_hash, user_id, created, last_seen, csrf, user_block)
			VALUES ($1, $2, $3, $3, $4, $5)`, hash, acct.UserID, now.UTC(), csrf, u.LastBlock); err != nil {
			return fmt.Errorf("auditor: create session: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", none, err
	}
	return token, auth.Session{UserID: acct.UserID, Role: auth.Auditor, CSRF: csrf}, nil
}

// Lookup finds the live session of token. Whether its user is still an active Auditor is read on every call.
func (p pageAccounts) Lookup(ctx context.Context, token string) (auth.Session, error) {
	var s auth.Session
	var seen int64 // the last change of the user when the session began
	err := p.a.conn.QueryRowContext(ctx, `UPDATE public.page_sessions SET last_seen = $2
		WHERE id_hash = $1 AND $2 - created <= make_interval(secs => $3) AND $2 - last_seen <= make_interval(secs => $4)
		RETURNING user_id, csrf, user_block`, auth.TokenHash(token), p.a.now().UTC(), auth.SessionMaxAge.Seconds(),
		auth.SessionIdle.Seconds()).Scan(&s.UserID, &s.CSRF, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Session{}, auth.ErrNoSession
	}
	if err != nil {
		return auth.Session{}, fmt.Errorf("auditor: look up session: %w", err)
	}
	u, known, err := p.Registered(ctx, s.UserID)
	if err != nil {
		return auth.Session{}, err
	}
	// Any confirmed change of the record since the sign-in ends the session (FR-AUTH-05).
	if !known || !u.Active || u.LastBlock != seen {
		return auth.Session{}, auth.ErrNoSession
	}
	// A reset whose block has arrived ends the sessions: none is live while the account waits to be set up again.
	account, found, err := p.Account(ctx, s.UserID)
	if err != nil {
		return auth.Session{}, err
	}
	resets, err := p.Resets(ctx, s.UserID)
	if err != nil {
		return auth.Session{}, err
	}
	if found && account.Set != resets.Stamps() {
		return auth.Session{}, auth.ErrNoSession
	}
	s.Role = u.Role
	return s, nil
}

func (p pageAccounts) SignOut(ctx context.Context, token string, e auditlog.Event) error {
	return p.inTx(ctx, e, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.page_sessions WHERE id_hash = $1`, auth.TokenHash(token)); err != nil {
			return fmt.Errorf("auditor: sign out: %w", err)
		}
		return nil
	})
}

// Renewed reads this server's own audit log, where the renewals made on this server are recorded.
func (p pageAccounts) Renewed(ctx context.Context, sess auth.Session) ([]api.Renewed, error) {
	rows, err := p.a.conn.QueryContext(ctx, `SELECT target, time FROM public.audit_log
		WHERE main_no IS NULL AND user_id = $1 AND action = 'account.renew' AND result = 'ok' AND event_no > COALESCE(
			(SELECT event_no FROM public.audit_log WHERE main_no IS NULL AND user_id = $1 AND action = 'signin' AND result = 'ok'
			 ORDER BY event_no DESC OFFSET 1 LIMIT 1), 0)
		ORDER BY event_no DESC`, sess.UserID)
	if err != nil {
		return nil, fmt.Errorf("auditor: read the renewals: %w", err)
	}
	defer rows.Close()
	var out []api.Renewed
	for rows.Next() {
		var factor string
		var at time.Time
		if err := rows.Scan(&factor, &at); err != nil {
			return nil, fmt.Errorf("auditor: read the renewals: %w", err)
		}
		out = append(out, api.Renewed{Factor: factor, At: at.UTC().Format("2006-01-02T15:04:05Z")})
	}
	return out, rows.Err()
}
