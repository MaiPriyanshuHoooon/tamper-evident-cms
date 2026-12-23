package audittest

import (
	"crypto/ecdsa"
	"crypto/x509"
)

// Officer gives the certificate and key of officer certificate n, for a test in which the officer's token makes
// a TLS handshake (F6.15).
func (p *PKI) Officer(n byte) (*x509.Certificate, *ecdsa.PrivateKey) {
	p.t.Helper()
	o := p.officer(n)
	return o.cert, o.key.(*ecdsa.PrivateKey)
}
