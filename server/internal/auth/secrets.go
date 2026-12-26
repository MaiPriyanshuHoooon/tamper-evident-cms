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
// It replaces any earlier row, as one never reset, and sets the last used TOTP step to 0.
func (s Secrets) SetCredentials(ctx context.Context, db *sql.DB, userID, password string, totpSecret []byte) error {
	if len(totpSecret) < minTOTPSecret {
		return errShortTOTPSecret
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	enc, err := s.seal(userID, Stamps{}, hash, totpSecret)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO user_secrets (user_id, password_hash, totp_enc, totp_last_step, password_reset, totp_reset)
		VALUES ($1, $2, $3, 0, 0, 0)
		ON CONFLICT (user_id) DO UPDATE
		SET password_hash = EXCLUDED.password_hash, totp_enc = EXCLUDED.totp_enc, totp_last_step = 0,
		    password_reset = 0, totp_reset = 0`,
		userID, hash, enc)
	if err != nil {
		return fmt.Errorf("auth: store credentials: %w", err)
	}
	return nil
}

// boundTo is what a sealed TOTP secret is tied to. After a reset that is also the resets it was set under and the
// password hash beside it, so that neither can be exchanged for an older one.
func boundTo(userID string, set Stamps, passwordHash string) []byte {
	if set == (Stamps{}) {
		return []byte(userID)
	}
	// No user ID holds a NUL.
	return fmt.Appendf(nil, "%s\x00%d\x00%d\x00%s", userID, set.Password, set.Authenticator, passwordHash)
}

// seal encrypts the TOTP secret of userID under a fresh random nonce.
func (s Secrets) seal(userID string, set Stamps, passwordHash string, totpSecret []byte) ([]byte, error) {
	g, err := s.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("auth: nonce: %w", err)
	}
	return g.Seal(nonce, nonce, totpSecret, boundTo(userID, set, passwordHash)), nil
}

// ErrAlreadySet means the account has a password and an authenticator.
var ErrAlreadySet = errors.New("auth: the account is already set up")

// CreateCredentials stores the password hash and TOTP secret of e.UserID and records e, both or neither, as
// Store.NewCredentials does; it fills c.Sealed. c.Step is the step the officer proved the authenticator with, so
// that the same code cannot sign in.
func (s Secrets) CreateCredentials(ctx context.Context, store Store, c Credentials, totpSecret []byte, e auditlog.Event) error {
	if len(totpSecret) < minTOTPSecret {
		return errShortTOTPSecret
	}
	var err error
	if c.Sealed, err = s.seal(e.UserID, c.Set, c.PasswordHash, totpSecret); err != nil {
		return err
	}
	return store.NewCredentials(ctx, c, e)
}

// Open returns the TOTP secret of a stored account.
func (s Secrets) Open(userID string, a StoredAccount) ([]byte, error) {
	return s.decrypt(userID, a.Set, a.PasswordHash, a.SealedSecret)
}

func (s Secrets) decrypt(userID string, set Stamps, passwordHash string, enc []byte) ([]byte, error) {
	g, err := s.gcm()
	if err != nil {
		return nil, err
	}
	if len(enc) < g.NonceSize() {
		return nil, errors.New("auth: stored TOTP secret is too short")
	}
	plain, err := g.Open(nil, enc[:g.NonceSize()], enc[g.NonceSize():], boundTo(userID, set, passwordHash))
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
	return s.IdentifyIn(ctx, Database(db), userID, a, expected, roots, now)
}

// IdentifyIn is Identify on the accounts of store.
func (s Secrets) IdentifyIn(ctx context.Context, store Store, userID string, a Attempt, expected []byte, roots *x509.CertPool, now time.Time) (Caller, error) {
	stored, found, err := s.load(ctx, store, userID)
	if err != nil || !found {
		return Caller{}, err
	}
	acct, role := stored.Account, stored.Role
	err = CheckToken(ctx, store.Lists(), a, acct.CertSHA256, expected, roots, now)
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
	return (&RevocationLists{DB: db}).CurrentList(ctx, chain, roots, registered, now)
}

// CurrentList is CurrentList on these lists. A caller that holds a transaction gives lists that read in it (In), so
// that it does not wait for a second connection.
func (r *RevocationLists) CurrentList(ctx context.Context, chain []*x509.Certificate, roots *x509.CertPool, registered [32]byte, now time.Time) ([32]byte, error) {
	path, err := signerPath(chain, roots, registered, now)
	if err != nil {
		return [32]byte{}, refuse("certificate")
	}
	leaf, issuer := path[0], path[1]
	hash, crl, err := r.newestFor(ctx, issuer, now, kindOf(leaf))
	switch {
	case errors.Is(err, ErrNoRevocationList):
		return [32]byte{}, refuse("certificate")
	case err != nil:
		return [32]byte{}, err
	case !crl.NextUpdate.IsZero() && crl.NextUpdate.Before(now),
		CheckNotRevoked(leaf, issuer, crl, now) != nil:
		return [32]byte{}, refuse("certificate")
	}
	switch err := authoritiesStand(ctx, r, path[1:], now); {
	case errors.Is(err, ErrRevoked), errors.Is(err, ErrNoRevocationList):
		return [32]byte{}, refuse("certificate")
	case err != nil:
		return [32]byte{}, err
	}
	return hash, nil
}

// unknownUser is recorded in place of a user ID that names no account, because
// people sometimes type a password there.
const unknownUser = "unknown"

// RefuseLimited records an attempt that a limit stopped before any factor was checked.
func (Secrets) RefuseLimited(ctx context.Context, store Store, userID string, c Caller, ip string, now time.Time) error {
	if !c.Known {
		userID = unknownUser
	}
	return store.Record(ctx, auditlog.Event{Time: now, UserID: userID, Role: c.Role, IP: ip, Action: "signin", Result: "refused:limit"})
}

// noAccountHash stands in for the hash of a user who does not exist. Checking a
// password against it costs the same Argon2id work as a real check.
var noAccountHash = fmt.Sprintf("$argon2id$v=%d$%s$%s$%s", argon2.Version, argonParams,
	b64.EncodeToString(make([]byte, argonSaltLen)), b64.EncodeToString(make([]byte, argonKeyLen)))

// Authenticate runs SignIn for userID against the stored account, then checks
// that the certificate is not withdrawn (CurrentList). On success
// it records the used TOTP step, creates the session and records a "signin ok"
// event in one transaction, with the permanent sign-in record. On a refusal it records only the refusal event and
// returns the refusal error. Other errors are returned as they are.
func (s Secrets) Authenticate(ctx context.Context, db *sql.DB, userID string, a Attempt, expected []byte, ip string, roots *x509.CertPool, now time.Time) (string, Session, error) {
	return s.AuthenticateIn(ctx, Database(db), userID, a, expected, ip, roots, now)
}

// AuthenticateIn is Authenticate on the accounts of store.
func (s Secrets) AuthenticateIn(ctx context.Context, store Store, userID string, a Attempt, expected []byte, ip string, roots *x509.CertPool, now time.Time) (string, Session, error) {
	refused := func(userID, role string, cause error) (string, Session, error) {
		e := auditlog.Event{Time: now, UserID: userID, Role: role, IP: ip, Action: "signin", Result: "refused:" + Reason(cause)}
		if err := store.Record(ctx, e); err != nil {
			return "", Session{}, err
		}
		return "", Session{}, cause
	}
	stored, found, err := s.load(ctx, store, userID)
	if err != nil {
		return "", Session{}, err
	}
	if !found {
		_ = CheckPassword(noAccountHash, a.Password) // the work only; there is nothing to match
		return refused(unknownUser, "", refuse("password"))
	}
	acct, role := stored.Account, stored.Role
	// Read after the account: a reset confirmed in between is seen here, and one confirmed later stops
	// StartSession (EndSignIns).
	resets, err := store.Resets(ctx, userID)
	if err != nil {
		return "", Session{}, err
	}
	if stored.Set != resets.Stamps() {
		_ = CheckPassword(noAccountHash, a.Password) // the same work as for any account
		return refused(userID, role, refuse("reset"))
	}
	step, err := SignIn(acct, a, expected, roots, now)
	if err == nil {
		_, err = CurrentList(ctx, store.Lists(), a.Chain, roots, acct.CertSHA256, now)
		if err != nil && !errors.Is(err, ErrSignInRefused) {
			return "", Session{}, err
		}
	}
	if err != nil {
		return refused(userID, role, err)
	}
	acct.Presented = a.Chain[0] // SignIn has checked that it is the registered one
	token, sess, err := store.StartSession(ctx, acct, step, ip, now)
	if errors.Is(err, ErrReplay) {
		return refused(userID, role, refuse("code"))
	}
	if err != nil {
		return "", Session{}, err
	}
	return token, sess, nil
}

// load reads an account and opens its authenticator secret.
func (s Secrets) load(ctx context.Context, store Store, userID string) (StoredAccount, bool, error) {
	var none StoredAccount
	// PostgreSQL text cannot hold a NUL, so no account has such an ID.
	if strings.ContainsRune(userID, 0) {
		return none, false, nil
	}
	stored, found, err := store.Account(ctx, userID)
	if err != nil || !found {
		return none, false, err
	}
	if stored.TOTPSecret, err = s.Open(userID, stored); err != nil {
		return none, false, err
	}
	return stored, true, nil
}
