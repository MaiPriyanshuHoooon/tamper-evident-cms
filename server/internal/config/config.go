// Package config reads the configuration files of the server programs and the
// files they name. cms-server and cms-auditor use the same rules.
package config

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// maxSize bounds a configuration or certificate file.
const maxSize = 1 << 20

// OwnerOnly refuses a file holding a secret that the group or others may use,
// and a link.
func OwnerOnly(path string) error { return regular(path, 0o077, "use") }

// ownerWrites refuses a file that says whom to trust when others may change it,
// and a link.
func ownerWrites(path string) error { return regular(path, 0o022, "change") }

func regular(path string, forbidden os.FileMode, verb string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&forbidden != 0 {
		return fmt.Errorf("%s must be a regular file (not a link) that only its owner can %s", path, verb)
	}
	return nil
}

// ReadFile returns the content of a small file.
func ReadFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err == nil && len(b) > maxSize {
		err = fmt.Errorf("%s is too large", path)
	}
	return b, err
}

// Read reads a configuration file into the struct into: one JSON object of known
// entries, in a file that only its owner can use. No error quotes a value,
// because the file holds the database password.
func Read(path string, into any) error {
	if err := OwnerOnly(path); err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	raw, err := ReadFile(path)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		var wrongType *json.UnmarshalTypeError
		switch {
		case errors.As(err, &wrongType):
			return fmt.Errorf("configuration %s: the entry %q has the wrong type", path, wrongType.Field)
		case strings.HasPrefix(err.Error(), "json: unknown field "): // names the entry only
			return fmt.Errorf("configuration %s: %w", path, err)
		}
		return fmt.Errorf("configuration %s: not valid JSON", path)
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("configuration %s: there is text after the JSON object", path)
	}
	return nil
}

// PEM returns the blocks of a PEM file, all of one kind. Unlike pem.Decode it
// refuses any other text in the file.
func PEM(path, kind string) ([][]byte, error) {
	if err := ownerWrites(path); err != nil {
		return nil, err
	}
	rest, err := ReadFile(path)
	if err != nil {
		return nil, err
	}
	var all [][]byte
	for rest = bytes.TrimSpace(rest); len(rest) > 0; rest = bytes.TrimSpace(rest) {
		block, after := pem.Decode(rest)
		if !bytes.HasPrefix(rest, []byte("-----BEGIN ")) || block == nil || block.Type != kind {
			return nil, fmt.Errorf("%s must hold nothing but PEM blocks of the type %s", path, kind)
		}
		all, rest = append(all, block.Bytes), after
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("%s holds no %s in PEM form", path, kind)
	}
	return all, nil
}

// ReadRoots reads the root certificates that officers' DSCs must lead to.
// Whoever can change this file can make any signature pass, so only its owner may.
func ReadRoots(path string) (*x509.CertPool, error) {
	blocks, err := PEM(path, "CERTIFICATE")
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	for _, der := range blocks {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		pool.AddCert(cert)
	}
	return pool, nil
}
