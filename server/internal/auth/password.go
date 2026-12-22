package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters from ADR-016. A stored hash with other parameters is
// refused, so a weakened hash cannot be slipped in.
const (
	argonMemoryKiB = 65536
	argonTime      = 3
	argonThreads   = 2
	argonSaltLen   = 16
	argonKeyLen    = 32
)

var argonParams = fmt.Sprintf("m=%d,t=%d,p=%d", argonMemoryKiB, argonTime, argonThreads)

var (
	errEmptyPassword = errors.New("password is empty")
	errBadHash       = errors.New("stored password hash is not valid")
	errPasswordWrong = errors.New("password does not match")
)

var b64 = base64.RawStdEncoding

// argonSlots bounds the hashes that run at once. Each uses 64 MiB, so however
// many attempts arrive, hashing takes at most 256 MiB.
//
// limit: an attempt waits for a free slot and does not give up if the caller
// goes away. The limits on wrong attempts keep the queue short.
var argonSlots = make(chan struct{}, 4)

func argonKey(password string, salt []byte) []byte {
	argonSlots <- struct{}{}
	defer func() { <-argonSlots }()
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
}

// HashPassword returns the Argon2id hash of password in PHC form (NFR-SEC-01).
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errEmptyPassword
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: read random salt: %w", err)
	}
	key := argonKey(password, salt)
	return fmt.Sprintf("$argon2id$v=%d$%s$%s$%s", argon2.Version, argonParams, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// CheckPassword returns nil only if password matches the stored PHC hash.
func CheckPassword(stored, password string) error {
	if password == "" {
		return errEmptyPassword
	}
	parts := strings.Split(stored, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" ||
		parts[2] != fmt.Sprintf("v=%d", argon2.Version) || parts[3] != argonParams {
		return errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) != argonSaltLen {
		return errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) != argonKeyLen {
		return errBadHash
	}
	got := argonKey(password, salt)
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return errPasswordWrong
	}
	return nil
}
