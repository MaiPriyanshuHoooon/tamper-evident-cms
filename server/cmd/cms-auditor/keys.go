package main

// The change of this server's signing key (F6.21, ADR-049): the command that makes the new one, and the two
// entries of the configuration for the one before.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// oldKeys gives aud the key before the newest, as the configuration names it.
func oldKeys(c config, aud *auditor.Auditor) (err error) {
	if c.OldSigningKey != "" && c.OldPublicKey != "" {
		return errors.New("configuration: give old_signing_key (a planned change) or old_public_key (after a loss or theft), not both")
	}
	if c.OldSigningKey != "" {
		if aud.OldKey, err = auditor.LoadKey(c.OldSigningKey); err != nil {
			return fmt.Errorf("configuration: old_signing_key: %w", err)
		}
	}
	if c.OldPublicKey != "" {
		if aud.OldPublic, err = settings.ReadPublicKey(c.OldPublicKey); err != nil {
			return fmt.Errorf("configuration: old_public_key: %w", err)
		}
	}
	return nil
}

// newKey writes a new ECDSA P-256 private key into a new file that only its owner can read, and the public half
// beside it, and returns the public key. It never writes over a file. The key counts only after it is named in
// signing_key and the change is signed by an Auditor and the Lab Manager.
func newKey(file string) (public *ecdsa.PublicKey, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	shown, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	if err := writeNew(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})); err != nil {
		return nil, fmt.Errorf("new-key: %w", err)
	}
	if err := writeNew(file+".pub", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: shown})); err != nil {
		return nil, errors.Join(fmt.Errorf("new-key: %w", err), os.Remove(file))
	}
	return &key.PublicKey, nil
}

func newKeyCommand(_ context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	public, err := newKey(args[0])
	if err != nil {
		return err
	}
	fmt.Printf("the new key is written to %s, its public half to %s.pub\nfingerprint: %s\n", args[0], args[0],
		ledger.Fingerprint(public))
	return nil
}
