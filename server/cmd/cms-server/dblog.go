package main

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/dblog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

// The pause between two readings of the log.
const logPause = time.Second

// logConfig is the configuration of "cms-server dblog". It is a file of its own, because the program runs
// under its own account: it holds no database password and none of the web server's keys. Every entry is required.
type logConfig struct {
	LogDir             string `json:"log_dir"`             // PostgreSQL's log_directory
	Place              string `json:"place"`               // file that remembers the reading place
	AuditorURL         string `json:"auditor_url"`         // https://host:port
	AuditorFingerprint string `json:"auditor_fingerprint"` // SHA-256 of the Auditor's certificate (DER), hex
	TLSCert            string `json:"tls_cert"`            // PEM, the certificate the Auditor knows the main server by
	TLSKey             string `json:"tls_key"`             // PEM, readable by this program's account only
}

// forwardLog sends the database's command log to the Auditor until ctx ends (FR-ALR-02).
func forwardLog(ctx context.Context, path string) error {
	c, tlsCfg, err := readForwarding(path)
	if err != nil {
		return err
	}
	forwarder, err := dblog.New(c.LogDir, c.Place, c.AuditorURL, tlsCfg)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	slog.Info("cms-server: sending the database log", "from", c.LogDir)
	return keepSending(ctx, "the database log", forwarder.Forward)
}

// readForwarding reads the configuration of "dblog" and of "gatewaylog".
func readForwarding(path string) (logConfig, *tls.Config, error) {
	var c logConfig
	if err := settings.Read(path, &c); err != nil {
		return c, nil, err
	}
	if c.LogDir == "" || c.Place == "" || c.AuditorURL == "" || c.AuditorFingerprint == "" || c.TLSCert == "" || c.TLSKey == "" {
		return c, nil, fmt.Errorf("configuration %s: log_dir, place, auditor_url, auditor_fingerprint, tls_cert and tls_key are all required", path)
	}
	var fingerprint [32]byte
	raw, err := hex.DecodeString(c.AuditorFingerprint)
	if err != nil || len(raw) != len(fingerprint) {
		return c, nil, errors.New("configuration: auditor_fingerprint must be 64 hexadecimal characters")
	}
	copy(fingerprint[:], raw)
	if err := settings.OwnerOnly(c.TLSKey); err != nil {
		return c, nil, fmt.Errorf("configuration: tls_key: %w", err)
	}
	cert, err := tls.LoadX509KeyPair(c.TLSCert, c.TLSKey)
	if err != nil {
		return c, nil, fmt.Errorf("configuration: tls_cert and tls_key: %w", err)
	}
	return c, feed.ClientTLS(cert, fingerprint), nil
}

// keepSending sends what is new every second until ctx ends.
func keepSending(ctx context.Context, what string, forward func(context.Context) error) error {
	failing := false
	for {
		err := forward(ctx)
		if ctx.Err() != nil {
			return nil
		}
		// A change is logged, not every attempt. The Auditor alerts when nothing arrives.
		if (err != nil) != failing {
			failing = err != nil
			if failing {
				slog.Error("cms-server: "+what+" cannot be sent; it is sent later", "err", err)
			} else {
				slog.Info("cms-server: " + what + " is sent again")
			}
		}
		if !wait(ctx, logPause) {
			return nil
		}
	}
}
