// Package token is the signing program's access to the officer's DSC token
// through its PKCS#11 driver (ADR-017).
//
// The PIN is asked once per sitting: Unlock logs in, and every Sign after it
// uses that login until Lock, Close or removal of the token.
package token

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"sync"
	"time"

	"github.com/miekg/pkcs11"
)

// Errors the signing program tells the officer about.
var (
	ErrNoToken    = errors.New("no token is inserted")
	ErrLocked     = errors.New("the token is locked: enter the PIN")
	ErrWrongPIN   = errors.New("wrong PIN")
	ErrPINBlocked = errors.New("the token PIN is blocked")
)

var errClosed = errors.New("token: already closed")

// sha256Prefix is the DER header of a PKCS#1 DigestInfo for SHA-256 (RFC 8017,
// section 9.2). The hash follows it.
var sha256Prefix = []byte{0x30, 0x31, 0x30, 0x0d, 0x06, 0x09, 0x60, 0x86, 0x48, 0x01,
	0x65, 0x03, 0x04, 0x02, 0x01, 0x05, 0x00, 0x04, 0x20}

// Token is the one DSC token seen by a driver. It is safe for concurrent use.
type Token struct {
	mu     sync.Mutex
	ctx    *pkcs11.Ctx // nil after Close
	open   bool        // a session is open on the token below
	slot   uint
	serial string
	sess   pkcs11.SessionHandle
	// unlocked is true only between a successful login on sess and its end.
	unlocked bool
	// swapped says that another token took the place of the one in use. It is set until the next login.
	swapped bool
}

// Open loads the PKCS#11 driver at the path module. The Token starts locked.
// Only one Token may be open in a process.
func Open(module string) (*Token, error) {
	if module == "" {
		return nil, errors.New("token: no driver path given")
	}
	ctx := pkcs11.New(module)
	if ctx == nil {
		return nil, fmt.Errorf("token: cannot load the PKCS#11 driver %s", module)
	}
	if err := ctx.Initialize(); err != nil {
		ctx.Destroy()
		return nil, fmt.Errorf("token: start the driver %s: %w", module, err)
	}
	return &Token{ctx: ctx}, nil
}

// Close locks the token and unloads the driver. A second Close does nothing.
func (t *Token) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ctx == nil {
		return nil
	}
	err := errors.Join(t.drop(), t.ctx.Finalize())
	t.ctx.Destroy()
	t.ctx = nil
	if err != nil {
		return fmt.Errorf("token: close: %w", err)
	}
	return nil
}

// Present reports whether the token in use is inserted. Another token in its place counts as its removal, also
// if it was put in between two looks, until the next Unlock.
func (t *Token) Present() (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	err := t.check()
	if errors.Is(err, ErrNoToken) {
		return false, nil
	}
	return err == nil && !t.swapped, err
}

// Unlock logs in to the token with the officer's PIN. The PIN is checked even
// if the token is already unlocked; if it is not accepted the token is locked.
func (t *Token) Unlock(pin []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ctx == nil {
		return errClosed
	}
	// An empty PIN is never given to the driver: it could use up a try or start
	// a login on the token's own keypad.
	if len(pin) == 0 {
		if t.unlocked {
			return errors.Join(ErrWrongPIN, t.drop())
		}
		return ErrWrongPIN
	}
	if err := t.look(); err != nil {
		return err
	}
	if t.unlocked {
		if err := t.drop(); err != nil {
			return fmt.Errorf("token: lock before checking the PIN: %w", err)
		}
	}
	if err := t.session(); err != nil {
		return err
	}
	// limit: the pkcs11 library takes the PIN as a string, which cannot be
	// wiped from memory. The upgrade path is our own C_Login call with []byte.
	err := t.ctx.Login(t.sess, pkcs11.CKU_USER, string(pin))
	switch {
	case err == nil:
		t.unlocked, t.swapped = true, false
		return nil
	case isCode(err, pkcs11.CKR_PIN_INCORRECT, pkcs11.CKR_PIN_INVALID, pkcs11.CKR_PIN_LEN_RANGE):
		return ErrWrongPIN
	case isCode(err, pkcs11.CKR_PIN_LOCKED):
		return ErrPINBlocked
	}
	return t.failed("log in", err)
}

// Lock ends the login, so that the PIN is needed again. Locking a locked token
// does nothing.
func (t *Token) Lock() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ctx == nil {
		return errClosed
	}
	if !t.unlocked {
		return nil
	}
	if err := t.drop(); err != nil {
		return fmt.Errorf("token: lock: %w", err)
	}
	return nil
}

// Chain returns the signing certificate followed by those of its issuers that
// are on the token. It works while the token is locked.
func (t *Token) Chain() ([]*x509.Certificate, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.look(); err != nil {
		return nil, err
	}
	if err := t.session(); err != nil {
		return nil, err
	}
	chain, _, err := t.chain()
	return chain, err
}

// Sign signs the SHA-256 hash of msg with the key of the signing certificate:
// RSA PKCS#1 v1.5, or ECDSA in ASN.1 DER. The signature is returned only if it
// verifies with that certificate.
func (t *Token) Sign(msg []byte) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cert, key, err := t.signingKey()
	if err != nil {
		return nil, err
	}

	digest := sha256.Sum256(msg)
	alg, mech, data := x509.ECDSAWithSHA256, uint(pkcs11.CKM_ECDSA), digest[:]
	if cert.PublicKeyAlgorithm == x509.RSA {
		alg, mech, data = x509.SHA256WithRSA, pkcs11.CKM_RSA_PKCS, slices.Concat(sha256Prefix, digest[:])
	}
	sig, err := t.sign(pkcs11.NewMechanism(mech, nil), key, data)
	if err != nil {
		return nil, err
	}
	if alg == x509.ECDSAWithSHA256 {
		if sig, err = ecdsaDER(sig); err != nil {
			return nil, err
		}
	}
	if err := cert.CheckSignature(alg, msg, sig); err != nil {
		return nil, fmt.Errorf("token: the signature does not match the certificate: %w", err)
	}
	return sig, nil
}

// signingKey returns the signing certificate and the private key of it on the unlocked token. t.mu is held.
func (t *Token) signingKey() (*x509.Certificate, pkcs11.ObjectHandle, error) {
	if err := t.check(); err != nil {
		return nil, 0, err
	}
	if !t.unlocked {
		return nil, 0, ErrLocked
	}
	chain, id, err := t.chain()
	if err != nil {
		return nil, 0, err
	}
	keys, err := t.find(pkcs11.NewAttribute(pkcs11.CKA_CLASS, pkcs11.CKO_PRIVATE_KEY),
		pkcs11.NewAttribute(pkcs11.CKA_ID, id))
	if err != nil {
		return nil, 0, t.failed("find the private key", err)
	}
	if len(keys) != 1 {
		return nil, 0, fmt.Errorf("token: %d private keys for the signing certificate, want 1", len(keys))
	}
	return chain[0], keys[0], nil
}

// sign gives data to the token with one mechanism. t.mu is held.
func (t *Token) sign(mech *pkcs11.Mechanism, key pkcs11.ObjectHandle, data []byte) ([]byte, error) {
	if err := t.ctx.SignInit(t.sess, []*pkcs11.Mechanism{mech}, key); err != nil {
		return nil, t.failed("start signing", err)
	}
	sig, err := t.ctx.Sign(t.sess, data)
	if err != nil {
		return nil, t.failed("sign", err)
	}
	return sig, nil
}

// ecdsaDER turns the r||s that PKCS#11 returns into the ASN.1 DER form.
func ecdsaDER(raw []byte) ([]byte, error) {
	if len(raw) == 0 || len(raw)%2 != 0 {
		return nil, fmt.Errorf("token: ECDSA signature of %d bytes", len(raw))
	}
	half := len(raw) / 2
	der, err := asn1.Marshal(struct{ R, S *big.Int }{
		new(big.Int).SetBytes(raw[:half]), new(big.Int).SetBytes(raw[half:])})
	if err != nil {
		return nil, fmt.Errorf("token: encode ECDSA signature: %w", err)
	}
	return der, nil
}

// isCode reports whether err is one of the PKCS#11 return codes.
func isCode(err error, codes ...uint) bool {
	var code pkcs11.Error
	return errors.As(err, &code) && slices.Contains(codes, uint(code))
}

// gone reports whether err is a driver's way of saying that the token or the
// session on it no longer exists. SoftHSM answers CKR_GENERAL_ERROR for the
// information of a removed token.
func gone(err error) bool {
	return isCode(err, pkcs11.CKR_TOKEN_NOT_PRESENT, pkcs11.CKR_TOKEN_NOT_RECOGNIZED,
		pkcs11.CKR_DEVICE_REMOVED, pkcs11.CKR_DEVICE_ERROR, pkcs11.CKR_GENERAL_ERROR,
		pkcs11.CKR_SLOT_ID_INVALID, pkcs11.CKR_SESSION_HANDLE_INVALID, pkcs11.CKR_SESSION_CLOSED)
}

// present finds the one initialised token in the driver's slots.
func (t *Token) present() (slot uint, serial string, err error) {
	slots, err := t.ctx.GetSlotList(true)
	if err != nil {
		return 0, "", fmt.Errorf("token: list slots: %w", err)
	}
	found := 0
	for _, s := range slots {
		info, err := t.ctx.GetTokenInfo(s)
		if gone(err) {
			continue
		}
		if err != nil {
			return 0, "", fmt.Errorf("token: read token information: %w", err)
		}
		if info.Flags&pkcs11.CKF_TOKEN_INITIALIZED != 0 {
			slot, serial = s, info.SerialNumber
			found++
		}
	}
	switch found {
	case 0:
		return 0, "", ErrNoToken
	case 1:
		return slot, serial, nil
	}
	return 0, "", fmt.Errorf("token: %d tokens are inserted: leave only one", found)
}

// check finds the token and forgets the session, and with it the login, if it
// is not on that token any more. A token that was taken out and put back must
// be unlocked again.
func (t *Token) check() error {
	if t.ctx == nil {
		return errClosed
	}
	slot, serial, err := t.present()
	stale := err != nil || slot != t.slot || serial != t.serial
	if t.open && !stale {
		info, e := t.ctx.GetSessionInfo(t.sess)
		stale = e != nil || t.unlocked &&
			info.State != pkcs11.CKS_RO_USER_FUNCTIONS && info.State != pkcs11.CKS_RW_USER_FUNCTIONS
	}
	if t.open && stale {
		if e := t.drop(); e != nil && err == nil {
			err = fmt.Errorf("token: close the old session: %w", e)
		}
	}
	if err != nil {
		return err
	}
	t.swapped = t.swapped || t.serial != "" && serial != t.serial
	t.slot, t.serial = slot, serial
	return nil
}

// look is check for an officer who is about to use a token: if none is seen, the driver is started again. Some
// drivers, SoftHSM for one, list the tokens they found when they were started, so one put in later is not there
// until then. Nothing is lost: there is no session without a token. Present does not do this, because it is asked
// every second.
func (t *Token) look() error {
	err := t.check()
	if !errors.Is(err, ErrNoToken) {
		return err
	}
	if e := t.ctx.Finalize(); e != nil && !isCode(e, pkcs11.CKR_CRYPTOKI_NOT_INITIALIZED) {
		return errors.Join(err, fmt.Errorf("token: stop the driver: %w", e))
	}
	if e := t.ctx.Initialize(); e != nil {
		return errors.Join(err, fmt.Errorf("token: start the driver again: %w", e))
	}
	return t.check()
}

// session opens a session on the token found by check, if none is open.
func (t *Token) session() error {
	if t.open {
		return nil
	}
	sess, err := t.ctx.OpenSession(t.slot, pkcs11.CKF_SERIAL_SESSION)
	if err != nil {
		return t.failed("open a session", err)
	}
	t.sess, t.open = sess, true
	return nil
}

// drop logs out and closes the session. Errors that only say the token is
// already gone are not reported: the login went with it.
func (t *Token) drop() error {
	if !t.open {
		return nil
	}
	var out error
	if t.unlocked {
		out = t.ctx.Logout(t.sess)
	}
	closed := t.ctx.CloseSession(t.sess)
	t.open, t.unlocked = false, false
	if gone(out) || isCode(out, pkcs11.CKR_USER_NOT_LOGGED_IN) {
		out = nil
	}
	if gone(closed) {
		closed = nil
	}
	return errors.Join(out, closed)
}

// failed explains a driver error: ErrNoToken if the token was taken out during
// the call.
func (t *Token) failed(doing string, err error) error {
	if _, _, e := t.present(); errors.Is(e, ErrNoToken) {
		return errors.Join(ErrNoToken, t.drop())
	}
	return fmt.Errorf("token: %s: %w", doing, err)
}

// find returns the objects on the token that match the attributes.
func (t *Token) find(match ...*pkcs11.Attribute) (all []pkcs11.ObjectHandle, err error) {
	if err := t.ctx.FindObjectsInit(t.sess, match); err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, t.ctx.FindObjectsFinal(t.sess)) }()
	for {
		some, _, err := t.ctx.FindObjects(t.sess, 32)
		if err != nil || len(some) == 0 {
			return all, err
		}
		all = append(all, some...)
	}
}

// chain picks the signing certificate and its issuers from the token. It also
// returns the CKA_ID that the certificate shares with its key pair.
func (t *Token) chain() ([]*x509.Certificate, []byte, error) {
	objects, err := t.find(pkcs11.NewAttribute(pkcs11.CKA_CLASS, pkcs11.CKO_CERTIFICATE))
	if err != nil {
		return nil, nil, t.failed("list certificates", err)
	}
	var (
		certs      []*x509.Certificate
		unreadable error // told to the officer if no certificate can be used
		signing    []*x509.Certificate
		ids        [][]byte // CKA_ID of signing[i]
	)
	for _, o := range objects {
		attrs, err := t.ctx.GetAttributeValue(t.sess, o, []*pkcs11.Attribute{
			pkcs11.NewAttribute(pkcs11.CKA_VALUE, nil), pkcs11.NewAttribute(pkcs11.CKA_ID, nil)})
		if err != nil {
			return nil, nil, t.failed("read a certificate", err)
		}
		cert, err := x509.ParseCertificate(attrs[0].Value)
		if err != nil {
			unreadable = fmt.Errorf("a certificate on the token cannot be read: %w", err)
			continue
		}
		certs = append(certs, cert)

		id := attrs[1].Value
		if len(id) == 0 || !signs(cert) {
			continue
		}
		// Private keys are hidden until login, so the public key object shows
		// that the token holds the pair.
		// limit: a token that stores no public key object is not supported.
		keys, err := t.find(pkcs11.NewAttribute(pkcs11.CKA_CLASS, pkcs11.CKO_PUBLIC_KEY),
			pkcs11.NewAttribute(pkcs11.CKA_ID, id))
		if err != nil {
			return nil, nil, t.failed("find the public key", err)
		}
		if len(keys) > 0 {
			signing = append(signing, cert)
			ids = append(ids, id)
		}
	}

	now := time.Now()
	best, tie := -1, false
	for i, c := range signing {
		switch {
		case !validAt(c, now):
		case best < 0 || c.NotBefore.After(signing[best].NotBefore):
			best, tie = i, false
		case c.NotBefore.Equal(signing[best].NotBefore) && !c.Equal(signing[best]):
			tie = true
		}
	}
	switch {
	case len(signing) == 0:
		return nil, nil, errors.Join(errors.New("token: no signing certificate with its key is on the token"), unreadable)
	case best < 0:
		return nil, nil, errors.Join(errors.New("token: no signing certificate on the token is valid today"), unreadable)
	case tie:
		return nil, nil, errors.New("token: two signing certificates of the same date: cannot choose")
	}
	return issuers(signing[best], certs, now), ids[best], nil
}

// signs reports whether c is an officer's signing certificate, not a CA or an
// encryption certificate.
func signs(c *x509.Certificate) bool {
	return !c.IsCA && c.KeyUsage&x509.KeyUsageCertSign == 0 &&
		c.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) != 0 &&
		(c.PublicKeyAlgorithm == x509.RSA || c.PublicKeyAlgorithm == x509.ECDSA)
}

func validAt(c *x509.Certificate, at time.Time) bool {
	return !at.Before(c.NotBefore) && !at.After(c.NotAfter)
}

// issuers returns leaf followed by the certificates that signed it, as far as
// they are among certs. Of several for one step, a currently valid one wins.
// The server decides whether the chain is trusted.
func issuers(leaf *x509.Certificate, certs []*x509.Certificate, now time.Time) []*x509.Certificate {
	chain := []*x509.Certificate{leaf}
	for c := leaf; !bytes.Equal(c.RawIssuer, c.RawSubject); {
		var next *x509.Certificate
		for _, p := range certs {
			if bytes.Equal(p.RawSubject, c.RawIssuer) && !slices.ContainsFunc(chain, p.Equal) &&
				c.CheckSignatureFrom(p) == nil && (next == nil || !validAt(next, now)) {
				next = p
			}
		}
		if next == nil {
			break
		}
		chain = append(chain, next)
		c = next
	}
	return chain
}
