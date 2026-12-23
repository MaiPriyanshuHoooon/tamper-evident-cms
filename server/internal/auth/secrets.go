package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
)

// Secrets stores sign-in credentials and runs the recorded sign-in.
//
// limit: Key must come from a file with mode 0600 loaded at start (a later
// ticket). The limits on wrong attempts are kept by the sign-in endpoint
// (package api), not here.
type Secrets struct{ Key [32]byte }

func (s Secrets) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(s.Key[:])
	if err != nil {
		return nil, fmt.Errorf("auth: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

const minTOTPSecret = 20 // 160 bits, RFC 4226

var errShortTOTPSecret = errors.New("auth: TOTP secret is shorter than 20 bytes")

// SetCredentials stores the Argon2id hash of password and the TOTP secret,
// encrypted with AES-256-GCM under a fresh random nonce (nonce || ciphertext).
// It replaces any earlier row and resets the last used TOTP step to 0.
func (s Secrets) SetCredentials(ctx context.Context, db *sql.DB, userID, password string, totpSecret []byte) error {
	if len(totpSecret) < minTOTPSecret {
		return errShortTOTPSecret
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	enc, err := s.seal(userID, totpSecret)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO user_secrets (user_id, password_hash, totp_enc, totp_last_step)
		VALUES ($1, $2, $3, 0)
		ON CONFLICT (user_id) DO UPDATE
		SET password_hash = EXCLUDED.password_hash, totp_enc = EXCLUDED.totp_enc, totp_last_step = 0`,
		userID, hash, enc)
	if err != nil {
		return fmt.Errorf("auth: store credentials: %w", err)
	}
	return nil
}

// seal encrypts the TOTP secret of userID under a fresh random nonce.
func (s Secrets) seal(userID string, totpSecret []byte) ([]byte, error) {
	g, err := s.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("auth: nonce: %w", err)
	}
	return g.Seal(nonce, nonce, totpSecret, []byte(userID)), nil
}

// ErrAlreadySet means the account has a password and an authenticator.
var ErrAlreadySet = errors.New("auth: the account is already set up")

// CreateCredentials stores the first password hash and TOTP secret of e.UserID and queues e, in one
// transaction. step is the TOTP step the officer proved the authenticator with, so that the same code cannot
// sign in. It never replaces a stored row: it returns ErrAlreadySet.
func (s Secrets) CreateCredentials(ctx context.Context, db *sql.DB, passwordHash string, totpSecret []byte, step int64, e auditlog.Event) error {
	if len(totpSecret) < minTOTPSecret {
		return errShortTOTPSecret
	}
	enc, err := s.seal(e.UserID, totpSecret)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auth: begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	res, err := tx.ExecContext(ctx, `
		INSERT INTO user_secrets (user_id, password_hash, totp_enc, totp_last_step)
		VALUES ($1, $2, $3, $4) ON CONFLICT (user_id) DO NOTHING`,
		e.UserID, passwordHash, enc, step)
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

func (s Secrets) decrypt(userID string, enc []byte) ([]byte, error) {
	g, err := s.gcm()
	if err != nil {
		return nil, err
	}
	if len(enc) < g.NonceSize() {
		return nil, errors.New("auth: stored TOTP secret is too short")
	}
	plain, err := g.Open(nil, enc[:g.NonceSize()], enc[g.NonceSize():], []byte(userID))
	if err != nil {
		return nil, errors.New("auth: cannot decrypt stored TOTP secret")
	}
	return plain, nil
}

// Caller is what is known about an attempt before it is counted against a limit.
type Caller struct {
	Known    bool   // the user ID typed names an account
	Role     string // of that account
	HasToken bool   // the attempt shows that account's registered DSC token
}

// Identify reports who is trying. It checks no password or code, and records
// nothing.
func (s Secrets) Identify(ctx context.Context, db *sql.DB, userID string, a Attempt, expected []byte, roots *x509.CertPool, now time.Time) (Caller, error) {
	acct, role, found, err := s.load(ctx, db, userID)
	if err != nil || !found {
		return Caller{}, err
	}
	err = CheckToken(ctx, db, a, acct.CertSHA256, expected, roots, now)
	if err != nil && !errors.Is(err, ErrSignInRefused) {
		return Caller{}, err
	}
	return Caller{Known: true, Role: role, HasToken: err == nil}, nil
}

// CheckToken refuses an attempt that does not show the DSC token of the registered certificate: the
// certificate, its signature over the server's challenge, and the rule of CurrentList. It checks no password
// and no code. A refusal wraps ErrSignInRefused; any other error is a fault.
func CheckToken(ctx context.Context, db *sql.DB, a Attempt, registered [32]byte, expected []byte, roots *x509.CertPool, now time.Time) error {
	if err := possession(Account{CertSHA256: registered}, a, expected, roots, now); err != nil {
		return err
	}
	_, err := CurrentList(ctx, db, a.Chain, roots, registered, now)
	return err
}

// CurrentList applies to a certificate in use the rule a signature has (CheckSignature): it passes
// CheckCertificate, and the newest stored revocation list of its issuer is current and does not revoke it. It
// returns the SHA-256 of that list. It refuses as "certificate"; any other error is a fault.
func CurrentList(ctx context.Context, db *sql.DB, chain []*x509.Certificate, roots *x509.CertPool, registered [32]byte, now time.Time) ([32]byte, error) {
	path, err := signerPath(chain, roots, registered, now)
	if err != nil {
		return [32]byte{}, refuse("certificate")
	}
	leaf, issuer := path[0], path[1]
	hash, crl, err := (&RevocationLists{DB: db}).NewestAt(ctx, issuer, now)
	switch {
	case errors.Is(err, ErrNoRevocationList):
		return [32]byte{}, refuse("certificate")
	case err != nil:
		return [32]byte{}, err
	case !crl.NextUpdate.IsZero() && crl.NextUpdate.Before(now),
		CheckNotRevoked(leaf, issuer, crl, now) != nil:
		return [32]byte{}, refuse("certificate")
	}
	return hash, nil
}

// unknownUser is recorded in place of a user ID that names no account, because
// people sometimes type a password there.
const unknownUser = "unknown"

// RefuseLimited records an attempt that a limit stopped before any factor was checked.
func (Secrets) RefuseLimited(ctx context.Context, db *sql.DB, userID string, c Caller, ip string, now time.Time) error {
	if !c.Known {
		userID = unknownUser
	}
	return auditlog.Queue(ctx, db, auditlog.Event{Time: now, UserID: userID, Role: c.Role, IP: ip, Action: "signin", Result: "refused:limit"})
}

// noAccountHash stands in for the hash of a user who does not exist. Checking a
// password against it costs the same Argon2id work as a real check.
var noAccountHash = fmt.Sprintf("$argon2id$v=%d$%s$%s$%s", argon2.Version, argonParams,
	b64.EncodeToString(make([]byte, argonSaltLen)), b64.EncodeToString(make([]byte, argonKeyLen)))

// Authenticate runs SignIn for userID against the stored account, then checks
// that the certificate is not withdrawn (CurrentList). On success
// it records the used TOTP step, creates the session and queues a "signin ok"
// event in one transaction, with the permanent sign-in record. On a refusal it queues only the refusal event and
// returns the refusal error. Other errors are returned as they are.
func (s Secrets) Authenticate(ctx context.Context, db *sql.DB, userID string, a Attempt, expected []byte, ip string, roots *x509.CertPool, now time.Time) (string, Session, error) {
	acct, role, found, err := s.load(ctx, db, userID)
	if err != nil {
		return "", Session{}, err
	}
	if !found {
		_ = CheckPassword(noAccountHash, a.Password) // the work only; there is nothing to match
		return "", Session{}, s.refused(ctx, db, unknownUser, "", ip, now, refuse("password"))
	}
	step, err := SignIn(acct, a, expected, roots, now)
	if err == nil {
		_, err = CurrentList(ctx, db, a.Chain, roots, acct.CertSHA256, now)
		if err != nil && !errors.Is(err, ErrSignInRefused) {
			return "", Session{}, err
		}
	}
	if err != nil {
		return "", Session{}, s.refused(ctx, db, userID, role, ip, now, err)
	}
	token, sess, err := s.record(ctx, db, acct, step, ip, now)
	if errors.Is(err, errReplay) {
		return "", Session{}, s.refused(ctx, db, userID, role, ip, now, refuse("code"))
	}
	if err != nil {
		return "", Session{}, err
	}
	return token, sess, nil
}

// errReplay means another sign-in used the TOTP step first.
var errReplay = errors.New("auth: TOTP step already used")

func (s Secrets) load(ctx context.Context, db *sql.DB, userID string) (acct Account, role string, found bool, err error) {
	// PostgreSQL text cannot hold a NUL, so no account has such an ID.
	if strings.ContainsRune(userID, 0) {
		return Account{}, "", false, nil
	}
	var fpr, enc []byte
	err = db.QueryRowContext(ctx, `
		SELECT u.active, u.role, u.cert_sha256, k.password_hash, k.totp_enc, k.totp_last_step
		FROM users u JOIN user_secrets k ON k.user_id = u.user_id
		WHERE u.user_id = $1`, userID).
		Scan(&acct.Active, &role, &fpr, &acct.PasswordHash, &enc, &acct.LastTOTPStep)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, "", false, nil
	}
	if err != nil {
		return Account{}, "", false, fmt.Errorf("auth: load account: %w", err)
	}
	acct.UserID = userID
	if copy(acct.CertSHA256[:], fpr) != len(acct.CertSHA256) {
		return Account{}, "", false, errors.New("auth: stored certificate fingerprint has the wrong length")
	}
	if acct.TOTPSecret, err = s.decrypt(userID, enc); err != nil {
		return Account{}, "", false, err
	}
	return acct, role, true, nil
}

// refused queues the refusal event and returns cause, or the queue error if that fails.
func (Secrets) refused(ctx context.Context, db *sql.DB, userID, role, ip string, now time.Time, cause error) error {
	e := auditlog.Event{Time: now, UserID: userID, Role: role, IP: ip, Action: "signin", Result: "refused:" + Reason(cause)}
	if err := auditlog.Queue(ctx, db, e); err != nil {
		return err
	}
	return cause
}

// record stores the used step, the session and the "ok" event in one transaction.
func (Secrets) record(ctx context.Context, db *sql.DB, acct Account, step int64, ip string, now time.Time) (string, Session, error) {
	tx, err := db.BeginTx(ctx, nil)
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
		return "", Session{}, errReplay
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
