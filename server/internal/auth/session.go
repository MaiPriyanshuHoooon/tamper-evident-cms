package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// ErrNoSession is returned when a token does not name a live session of an
// active user. It does not say which of those failed.
var ErrNoSession = errors.New("auth: no session")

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
	return createSession(ctx, s.DB, userID, ip, now)
}

// createSession is the one session insert; Create and Authenticate (in a
// transaction) both use it.
func createSession(ctx context.Context, q rowQuerier, userID, ip string, now time.Time) (string, Session, error) {
	token, err := random32()
	if err != nil {
		return "", Session{}, err
	}
	csrf, err := random32()
	if err != nil {
		return "", Session{}, err
	}
	var role string
	err = q.QueryRowContext(ctx, `
		INSERT INTO sessions (id_hash, user_id, created, last_seen, ip, csrf)
		SELECT $1, user_id, $2, $2, $3, $4 FROM users WHERE user_id = $5 AND active
		RETURNING (SELECT role FROM users WHERE user_id = $5)`,
		tokenHash(token), now.UTC(), ip, csrf, userID).Scan(&role)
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
	return token, Session{UserID: userID, Role: r, CSRF: csrf}, nil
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
		RETURNING s.user_id, u.role, s.csrf`,
		tokenHash(token), now.UTC(), SessionMaxAge.Seconds(), SessionIdle.Seconds()).Scan(&sess.UserID, &role, &sess.CSRF)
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

// End deletes the session. Ending an unknown session is not an error.
func (s Sessions) End(ctx context.Context, token string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = $1`, tokenHash(token)); err != nil {
		return fmt.Errorf("auth: end session: %w", err)
	}
	return nil
}
