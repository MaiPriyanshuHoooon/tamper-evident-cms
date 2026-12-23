package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

var (
	errNoChain       = errors.New("certificate chain is empty")
	errNotRegistered = errors.New("certificate is not the registered one")
	errKeyUsage      = errors.New("certificate is not one for signing")
)

// CheckCertificate accepts chain[0] only if it is a certificate that may sign
// (not an authority's), chains to roots at time at, and its SHA-256
// fingerprint equals the one registered for the officer.
// chain[1:] are intermediates.
func CheckCertificate(chain []*x509.Certificate, roots *x509.CertPool, registered [32]byte, at time.Time) error {
	_, err := verifiedChain(chain, roots, registered, at)
	return err
}

// verifiedChain does the work of CheckCertificate and returns the path that
// verified, leaf first. path[1] is the certificate that signed the leaf.
func verifiedChain(chain []*x509.Certificate, roots *x509.CertPool, registered [32]byte, at time.Time) ([]*x509.Certificate, error) {
	if len(chain) == 0 || chain[0] == nil {
		return nil, errNoChain
	}
	leaf := chain[0]
	if leaf.IsCA || leaf.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) == 0 {
		return nil, errKeyUsage
	}
	inter := x509.NewCertPool()
	for _, c := range chain[1:] {
		if c != nil {
			inter.AddCert(c)
		}
	}
	paths, err := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: inter,
		CurrentTime:   at,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil {
		return nil, fmt.Errorf("auth: verify certificate: %w", err)
	}
	got := sha256.Sum256(leaf.Raw)
	if subtle.ConstantTimeCompare(got[:], registered[:]) != 1 {
		return nil, errNotRegistered
	}
	return paths[0], nil
}

// NoIssuerWords tells an officer what the token lacks when NoPathToRoot is true.
const NoIssuerWords = "The token must also hold the certificate of the authority that issued it."

// NoPathToRoot tells whether err says that no path leads from the certificate to an installed root.
func NoPathToRoot(err error) bool {
	var unknown x509.UnknownAuthorityError
	return errors.As(err, &unknown)
}

// SignatureCerts is what a block stores of the certificates of a signature (SDS §3): the path that verifies at
// time at from the signer, chain[0], up to a root, as base64. chain[1:] are the intermediates the token holds; it
// need not hold the root. So a block can be checked later with the root alone. issuer is the certificate that
// signed chain[0]. Who may use the certificate is checked when the block is saved.
func SignatureCerts(chain []*x509.Certificate, roots *x509.CertPool, at time.Time) (certs []string, issuer *x509.Certificate, err error) {
	if len(chain) == 0 {
		return nil, nil, errNoChain
	}
	path, err := signerPath(chain, roots, sha256.Sum256(chain[0].Raw), at)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range path {
		certs = append(certs, base64.StdEncoding.EncodeToString(c.Raw))
	}
	return certs, path[1], nil
}

// VerifySignature checks that sig is the officer's SHA-256 signature over msg,
// made with the key in cert (RSA PKCS#1 v1.5 or ECDSA).
func VerifySignature(cert *x509.Certificate, msg, sig []byte) error {
	var alg x509.SignatureAlgorithm
	switch cert.PublicKeyAlgorithm {
	case x509.RSA:
		alg = x509.SHA256WithRSA
	case x509.ECDSA:
		alg = x509.ECDSAWithSHA256
	default:
		return errors.New("auth: unsupported key type")
	}
	if err := cert.CheckSignature(alg, msg, sig); err != nil {
		return fmt.Errorf("auth: verify signature: %w", err)
	}
	return nil
}
