package auth

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 authenticator apps use HMAC-SHA1; not used as a collision-resistant hash.
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

const (
	totpPeriod = 30 // seconds per step
	totpDigits = 6
	totpWindow = 1 // steps accepted either side of now
)

var (
	errTOTPFormat = errors.New("code must be six digits")
	errTOTPWrong  = errors.New("code does not match")
)

// totpAt returns the six-digit code for one step (RFC 6238 over RFC 4226).
func totpAt(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", bin%1000000)
}

// TOTPCode returns the code that is valid at time t.
func TOTPCode(secret []byte, t time.Time) string {
	return totpAt(secret, t.Unix()/totpPeriod)
}

// CheckTOTP accepts code if it matches the step at now or one step either side,
// and that step is later than lastStep. It returns the matched step.
//
// limit: the caller must store the returned step per account and pass it back
// as lastStep on the next sign-in; without that a code can be replayed within
// its window. The account store comes in F2.3/F2.4.
func CheckTOTP(secret []byte, code string, now time.Time, lastStep int64) (int64, error) {
	if len(code) != totpDigits {
		return 0, errTOTPFormat
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return 0, errTOTPFormat
		}
	}
	cur := now.Unix() / totpPeriod
	matched := int64(0)
	found := 0
	// Every step in the window is compared, so timing does not show which matched.
	for step := cur - totpWindow; step <= cur+totpWindow; step++ {
		eq := subtle.ConstantTimeCompare([]byte(code), []byte(totpAt(secret, step)))
		if eq == 1 && step > lastStep {
			matched, found = step, 1
		}
	}
	if found == 0 {
		return 0, errTOTPWrong
	}
	return matched, nil
}
