// Package pin accepts exactly one TLS certificate from the other side. The main
// server and the Auditor server each hold the SHA-256 of the other's
// certificate, so no certificate authority can put a third party between them.
package pin

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"errors"
	"time"
)

// Verify is a tls.Config.VerifyConnection. The connection is accepted only when
// the peer's certificate has this SHA-256 (over its DER bytes) and is inside its
// validity dates. crypto/tls calls VerifyConnection on every connection, resumed
// ones included, and has already checked that the peer holds the private key.
func Verify(fingerprint [32]byte) func(tls.ConnectionState) error {
	return func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("pin: the other side sent no certificate")
		}
		cert := cs.PeerCertificates[0]
		sum := sha256.Sum256(cert.Raw)
		if subtle.ConstantTimeCompare(sum[:], fingerprint[:]) != 1 {
			return errors.New("pin: the other side's certificate is not the installed one")
		}
		if now := time.Now(); now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
			return errors.New("pin: the other side's certificate is outside its validity dates")
		}
		return nil
	}
}
