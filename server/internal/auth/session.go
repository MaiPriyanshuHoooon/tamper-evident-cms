package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// ErrNoSession is returned when a token does not name a live session of an
// active user. It does not say which of those failed.
var ErrNoSession = errors.New("auth: no session")

// ErrNoSignIn is returned when a number is not a live sign-in of the user.
var ErrNoSignIn = errors.New("auth: no live sign-in with this number")

// Session lifetimes (D-11): a session ends this long after it was created, or
// after this long without use.
const (
	SessionMaxAge = 12 * time.Hour
	SessionIdle   = 2 * time.Hour
)

// Session is what a request needs to know about the signed-in user. Role is
// read from the users table on every Lookup, so a role change applies at once.
type Session struct {
	UserID string
	Role   Role
	CSRF   string
	// SignInNo is the number of the permanent sign-in record, which a session
	// action carries in its block (ADR-014).
	SignInNo int64
}

// Sessions stores sessions in the working-copy database. Only the SHA-256 of
// the token is stored (FR-AUTH-03).
type Sessions struct{ DB *sql.DB }

func random32() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// rowQuerier is satisfied by *sql.DB and *sql.Tx.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Create starts a session for an active user and returns the secret token,
// which the caller sets in the cookie. It is never stored or logged.
func (s Sessions) Create(ctx context.Context, userID, ip string, now time.Time) (string, Session, error) {
	return createSession(ctx, s.DB, userID, ip, now, nil)
}

// createSession is the one session insert; Create and Authenticate (in a
// transaction) both use it. One statement writes the permanent sign-in record
// and the session, so neither exists without the other. With the DSC of the sign-in the record keeps its
// fingerprint and end date, not the certificate, for the reminder that it ends soon (ADR-054).
func createSession(ctx context.Context, q rowQuerier, userID, ip string, now time.Time, dsc *x509.Certificate) (string, Session, error) {
	token, err := random32()
	if err != nil {
		return "", Session{}, err
	}
	csrf, err := random32()
	if err != nil {
		return "", Session{}, err
	}
	var role string
	var no int64
	var fingerprint, notAfter any // NULL without a DSC
	if dsc != nil {
		sum := sha256.Sum256(dsc.Raw)
		fingerprint, notAfter = sum[:], dsc.NotAfter.UTC()
	}
	err = q.QueryRowContext(ctx, `
		WITH record AS (
			INSERT INTO sign_ins (user_id, at, ip, cert_sha256, cert_not_after)
			SELECT user_id, $2, $3, $6, $7 FROM users WHERE user_id = $5 AND active
			RETURNING no
		)
		INSERT INTO sessions (id_hash, user_id, created, last_seen, ip, csrf, sign_in)
		SELECT $1, $5, $2, $2, $3, $4, no FROM record
		RETURNING sign_in, (SELECT role FROM users WHERE user_id = $5)`,
		tokenHash(token), now.UTC(), ip, csrf, userID, fingerprint, notAfter).Scan(&no, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Session{}, ErrNoSession
	}
	if err != nil {
		return "", Session{}, fmt.Errorf("auth: create session: %w", err)
	}
	r, err := ParseRole(role)
	if err != nil {
		return "", Session{}, err
	}
	return token, Session{UserID: userID, Role: r, CSRF: csrf, SignInNo: no}, nil
}

// Lookup finds the live session for token (not past SessionMaxAge or SessionIdle; the
// check is in the UPDATE, so an expired row is not refreshed), joins the user's current role and
// active flag, and records now as its last use.
func (s Sessions) Lookup(ctx context.Context, token string, now time.Time) (Session, error) {
	var sess Session
	var role string
	err := s.DB.QueryRowContext(ctx, `
		UPDATE sessions s SET last_seen = $2
		FROM users u
		WHERE s.id_hash = $1 AND u.user_id = s.user_id AND u.active
		  AND $2 - s.created <= make_interval(secs => $3) AND $2 - s.last_seen <= make_interval(secs => $4)
		RETURNING s.user_id, u.role, s.csrf, s.sign_in`,
		tokenHash(token), now.UTC(), SessionMaxAge.Seconds(), SessionIdle.Seconds()).Scan(&sess.UserID, &role, &sess.CSRF, &sess.SignInNo)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("auth: look up session: %w", err)
	}
	if sess.Role, err = ParseRole(role); err != nil {
		return Session{}, err
	}
	return sess, nil
}

// CheckSignIn is nil only if no is the number of a sign-in of userID that is
// live at the time at: its session still exists, began at or before at, and is
// inside SessionMaxAge and SessionIdle then. It is not a use of the session.
// The time of a block has whole seconds, so the start is compared in whole
// seconds too.
func CheckSignIn(ctx context.Context, q rowQuerier, no int64, userID string, at time.Time) error {
	var one int
	err := q.QueryRowContext(ctx, `
		SELECT 1 FROM sessions
		WHERE sign_in = $1 AND user_id = $2 AND date_trunc('second', created) <= $3
		  AND $3 - created <= make_interval(secs => $4) AND $3 - last_seen <= make_interval(secs => $5)`,
		no, userID, at.UTC(), SessionMaxAge.Seconds(), SessionIdle.Seconds()).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoSignIn
	}
	if err != nil {
		return fmt.Errorf("auth: check sign-in: %w", err)
	}
	return nil
}

// SignOut deletes the session and runs record in the same transaction, so that a sign-out and its record are
// saved together or not at all.
func (s Sessions) SignOut(ctx context.Context, token string, record func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auth: sign out: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = $1`, tokenHash(token)); err != nil {
		return fmt.Errorf("auth: sign out: %w", err)
	}
	if err := record(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auth: sign out: %w", err)
	}
	return nil
}

// End deletes the session. Ending an unknown session is not an error.
func (s Sessions) End(ctx context.Context, token string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = $1`, tokenHash(token)); err != nil {
		return fmt.Errorf("auth: end session: %w", err)
	}
	return nil
}

// NewToken returns a new secret of a session and the SHA-256 under which it is stored.
func NewToken() (token string, hash []byte, err error) {
	if token, err = random32(); err != nil {
		return "", nil, err
	}
	return token, tokenHash(token), nil
}

// TokenHash is the SHA-256 under which the session of token is stored.
func TokenHash(token string) []byte { return tokenHash(token) }
