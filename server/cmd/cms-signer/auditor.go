package main

// The setting for the Auditor server, which reports are checked with (step 10, FR-AUD-12). All four flags or none.

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

type auditorFlags struct {
	url, fingerprint, key, folder string
}

func (f *auditorFlags) register(flags *flag.FlagSet) {
	flags.StringVar(&f.url, "auditor", "", "the Auditor server's address for signing programs, for example https://auditor.lab.example:8446")
	flags.StringVar(&f.fingerprint, "auditor-fingerprint", "", "SHA-256 of that server's TLS certificate, 64 hex characters")
	flags.StringVar(&f.key, "auditor-key", "", "file with the Auditor's public signing key (PEM)")
	flags.StringVar(&f.folder, "reports", "", "full path of the folder that checked reports are saved in")
}

// link is the setting, or nil when none of the four is given.
func (f auditorFlags) link() (*signer.AuditorLink, error) {
	if f == (auditorFlags{}) {
		return nil, nil
	}
	if f.url == "" || f.fingerprint == "" || f.key == "" || f.folder == "" {
		return nil, errors.New("-auditor, -auditor-fingerprint, -auditor-key and -reports go together: give all four or none")
	}
	// The fingerprint may be written with colons, as openssl shows it.
	raw, err := hex.DecodeString(strings.ReplaceAll(f.fingerprint, ":", ""))
	if err != nil || len(raw) != sha256.Size {
		return nil, errors.New("-auditor-fingerprint must be 64 hex characters")
	}
	data, err := os.ReadFile(f.key)
	if err != nil {
		return nil, fmt.Errorf("-auditor-key: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errors.New("-auditor-key must be a PEM file with a public key")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("-auditor-key: %w", err)
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("-auditor-key is not the Auditor's ECDSA key")
	}
	return &signer.AuditorLink{URL: f.url, Fingerprint: [sha256.Size]byte(raw), Key: key, Folder: f.folder}, nil
}
