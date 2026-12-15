package auth

import (
	"crypto/x509"
	"errors"
	"time"
)

// ErrSignInRefused is the one error a failed sign-in returns. Its text never
// says which factor failed (FR-AUTH-01); use Reason for the audit trail only.
var ErrSignInRefused = errors.New("sign-in refused")

// refusal carries the reason for the audit log. It is not part of Error().
type refusal struct{ reason string }

func (refusal) Error() string    { return ErrSignInRefused.Error() }
func (refusal) Unwrap() error    { return ErrSignInRefused }
func refuse(reason string) error { return refusal{reason} }

// Reason returns "password", "code", "certificate", "signature" or "inactive"
// for a sign-in refusal, and "" for any other error. Log it; never show it.
func Reason(err error) string {
	var r refusal
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

// Account is what sign-in needs to know about a user.
type Account struct {
	UserID       string
	Active       bool
	PasswordHash string
	TOTPSecret   []byte
	LastTOTPStep int64
	CertSHA256   [32]byte
}

// Attempt is what the user presents: password, code, DSC chain and a signature
// over the server's challenge.
type Attempt struct {
	Password     string
	Code         string
	Chain        []*x509.Certificate
	Challenge    []byte
	ChallengeSig []byte
}

// SignIn checks all factors and returns the TOTP step used, which the caller
// must store as the account's LastTOTPStep. On any failure it returns step 0
// and an error for which errors.Is(err, ErrSignInRefused) is true.
func SignIn(acct Account, a Attempt, roots *x509.CertPool, now time.Time) (int64, error) {
	if !acct.Active {
		return 0, refuse("inactive")
	}
	if err := CheckPassword(acct.PasswordHash, a.Password); err != nil {
		return 0, refuse("password")
	}
	step, err := CheckTOTP(acct.TOTPSecret, a.Code, now, acct.LastTOTPStep)
	if err != nil {
		return 0, refuse("code")
	}
	if err := CheckCertificate(a.Chain, roots, acct.CertSHA256, now); err != nil {
		return 0, refuse("certificate")
	}
	if err := VerifySignature(a.Chain[0], a.Challenge, a.ChallengeSig); err != nil {
		return 0, refuse("signature")
	}
	return step, nil
}
