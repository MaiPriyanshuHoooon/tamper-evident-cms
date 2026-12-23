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

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// pageCookie is the session cookie of these pages.
const pageCookie = "cms_auditor_session"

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
func (a *Auditor) userNow(ctx context.Context, id string) (users.User, bool, error) {
	blocks, err := a.blocksOf(ctx, `case_ref IS NULL ORDER BY n`)
	if err != nil {
		return users.User{}, false, err
	}
	h, err := users.HistoryOf(blocks)
	if err != nil {
		return users.User{}, false, fmt.Errorf("auditor: stored user blocks: %w", err)
	}
	u, known := h.At(int64(1)<<62, id)
	return u, known, nil
}

// Registered returns the user only if he or she is an Auditor: to these pages nobody else exists.
func (p pageAccounts) Registered(ctx context.Context, userID string) (users.User, bool, error) {
	u, known, err := p.a.userNow(ctx, userID)
	if err != nil || !known || u.Role != auth.Auditor {
		return users.User{}, false, err
	}
	return u, true, nil
}

// Current is Registered: the Auditor's blocks are the ledger, and were checked when they arrived.
func (p pageAccounts) Current(ctx context.Context, userID string) (users.User, bool, error) {
	return p.Registered(ctx, userID)
}

func (p pageAccounts) HasCredentials(ctx context.Context, userID string) (set bool, err error) {
	err = p.a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.credentials WHERE user_id = $1)`, userID).Scan(&set)
	return set, err
}

func (p pageAccounts) Account(ctx context.Context, userID string) (auth.StoredAccount, bool, error) {
	var none auth.StoredAccount
	u, known, err := p.Registered(ctx, userID)
	if err != nil || !known {
		return none, false, err
	}
	s := auth.StoredAccount{Account: auth.Account{UserID: userID, Active: u.Active, CertSHA256: u.CertSHA256}, Role: string(u.Role)}
	err = p.a.conn.QueryRowContext(ctx, `SELECT password_hash, totp_enc, totp_last_step FROM public.credentials
		WHERE user_id = $1`, userID).Scan(&s.PasswordHash, &s.SealedSecret, &s.LastTOTPStep)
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

func (p pageAccounts) NewCredentials(ctx context.Context, passwordHash string, sealed []byte, step int64, e auditlog.Event) error {
	return p.inTx(ctx, e, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO public.credentials (user_id, password_hash, totp_enc, totp_last_step)
			VALUES ($1, $2, $3, $4) ON CONFLICT (user_id) DO NOTHING`, e.UserID, passwordHash, sealed, step)
		if err != nil {
			return fmt.Errorf("auditor: store credentials: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return fmt.Errorf("auditor: store credentials: %w", err)
		} else if n != 1 {
			return auth.ErrAlreadySet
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
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.page_sessions (id_hash, user_id, created, last_seen, csrf)
			VALUES ($1, $2, $3, $3, $4)`, hash, acct.UserID, now.UTC(), csrf); err != nil {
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
	err := p.a.conn.QueryRowContext(ctx, `UPDATE public.page_sessions SET last_seen = $2
		WHERE id_hash = $1 AND $2 - created <= make_interval(secs => $3) AND $2 - last_seen <= make_interval(secs => $4)
		RETURNING user_id, csrf`, auth.TokenHash(token), p.a.now().UTC(), auth.SessionMaxAge.Seconds(),
		auth.SessionIdle.Seconds()).Scan(&s.UserID, &s.CSRF)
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
	if !known || !u.Active {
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
