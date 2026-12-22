package auditor

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// Key is the Auditor's signing key. It exists only on the Auditor server
// (SDS §12). Only this package can sign with it.
type Key struct{ private *ecdsa.PrivateKey }

// LoadKey reads an ECDSA P-256 private key (PKCS#8 PEM). It refuses a symbolic
// link and a file that the group or others may use.
func LoadKey(path string) (*Key, error) {
	// O_NOFOLLOW refuses a link; the checks are made on the file that was opened.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("auditor: key file: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("auditor: key file: %w", err)
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("auditor: key file must be a regular file that only its owner can use (mode 0600)")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("auditor: key file: %w", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("auditor: key file is not a PKCS#8 PEM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("auditor: key file: %w", err)
	}
	k, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || k.Curve != elliptic.P256() {
		return nil, errors.New("auditor: the signing key must be ECDSA P-256")
	}
	return &Key{private: k}, nil
}

// Public returns the public half, which is installed wherever receipts are checked.
func (k *Key) Public() *ecdsa.PublicKey {
	public := k.private.PublicKey
	return &public
}

func (k *Key) sign(message []byte) ([]byte, error) {
	sum := sha256.Sum256(message)
	return ecdsa.SignASN1(rand.Reader, k.private, sum[:])
}
