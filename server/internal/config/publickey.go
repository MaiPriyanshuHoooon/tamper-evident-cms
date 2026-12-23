package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"errors"
)

// ReadPublicKey reads the Auditor's public signing key: one PEM block, ECDSA P-256.
func ReadPublicKey(path string) (*ecdsa.PublicKey, error) {
	blocks, err := PEM(path, "PUBLIC KEY")
	if err != nil {
		return nil, err
	}
	if len(blocks) != 1 {
		return nil, errors.New("must hold one public key")
	}
	parsed, err := x509.ParsePKIXPublicKey(blocks[0])
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("the Auditor's key must be ECDSA P-256")
	}
	return key, nil
}
