package main

// The settings file that the IT staff prepares once, and what is refused in it.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	configName = "station.json"
	keyName    = "auditor-signing.pub"
	certName   = "ca.crt"
)

type config struct {
	Origin             string `json:"origin"`
	Driver             string `json:"driver"`
	Auditor            string `json:"auditor,omitempty"`
	AuditorFingerprint string `json:"auditor_fingerprint,omitempty"`
	AuditorKey         string `json:"auditor_key,omitempty"`
	CACert             string `json:"ca_cert"`
	AuditorOrigin      string `json:"auditor_origin,omitempty"` // only on the Auditor's computer

	key, cert []byte // the two files, as checked
	ca        *x509.Certificate
}

// origins are the addresses whose pages may call the signing program.
func (c config) origins() []string {
	if c.AuditorOrigin == "" {
		return []string{c.Origin}
	}
	return []string{c.Origin, c.AuditorOrigin}
}

// isAddress is the rule of the signing program for an address (server/internal/signer, isOrigin), which this program
// cannot import: that package needs the token library and so a C compiler.
func isAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && !strings.HasSuffix(u.Host, ":443") &&
		s == "https://"+u.Host && s == strings.ToLower(s)
}

// onePEM reads a file that holds one PEM block of the given kind and nothing else, so that a private key never gets
// into a folder that every account can read.
func onePEM(path, kind string) ([]byte, *pem.Block, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != kind || len(bytes.TrimSpace(rest)) != 0 || bytes.Contains(data, []byte("PRIVATE KEY")) {
		return nil, nil, fmt.Errorf("%s must hold one %s and nothing else", path, strings.ToLower(kind))
	}
	return pem.EncodeToMemory(block), block, nil
}

// readConfig reads and checks the settings. A file named in them is found beside the settings file.
func readConfig(path string) (c config, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	beside := func(name string) string {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(filepath.Dir(path), name)
	}
	if !isAddress(c.Origin) || c.AuditorOrigin != "" && !isAddress(c.AuditorOrigin) {
		return c, errors.New("origin and auditor_origin must look like https://cms.lab.example, with no path, in lower case")
	}
	if info, err := os.Stat(c.Driver); err != nil || info.IsDir() || !filepath.IsAbs(c.Driver) {
		return c, fmt.Errorf("driver: %q is not the full path of the token's driver on this computer. Install the token maker's driver first", c.Driver)
	}
	if c.CACert == "" {
		return c, errors.New("ca_cert: name the certificate file of the laboratory's servers")
	}
	cert, block, err := onePEM(beside(c.CACert), "CERTIFICATE")
	if err != nil {
		return c, fmt.Errorf("ca_cert: %w", err)
	}
	if c.ca, err = x509.ParseCertificate(block.Bytes); err != nil || !c.ca.IsCA {
		return c, errors.New("ca_cert: this is not the certificate of a certificate authority")
	}
	c.cert = cert
	if c.Auditor == "" && c.AuditorFingerprint == "" && c.AuditorKey == "" {
		return c, nil
	}
	if !isAddress(c.Auditor) || c.AuditorKey == "" {
		return c, errors.New("auditor, auditor_fingerprint and auditor_key go together: give all three or none")
	}
	if raw, err := hex.DecodeString(strings.ReplaceAll(c.AuditorFingerprint, ":", "")); err != nil || len(raw) != 32 {
		return c, errors.New("auditor_fingerprint must be 64 hex characters")
	}
	key, block, err := onePEM(beside(c.AuditorKey), "PUBLIC KEY")
	if err != nil {
		return c, fmt.Errorf("auditor_key: %w", err)
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if _, ok := parsed.(*ecdsa.PublicKey); err != nil || !ok {
		return c, errors.New("auditor_key is not the Auditor's ECDSA key")
	}
	c.key = key
	return c, nil
}
