// Command cms-auditor runs on the separate Auditor server: it keeps its own copy
// of every block and answers each with a signed receipt (FR-AUD-01).
//
//	cms-auditor install -db <superuser database URL>
//	cms-auditor serve -config <file>
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
)

const usage = `usage:
  cms-auditor install -db <URL>    prepare the Auditor's database (as the PostgreSQL superuser)
  cms-auditor serve -config <file> receive blocks`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cms-auditor:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	switch args[0] {
	case "install":
		url := flags.String("db", "", "superuser URL of the Auditor's database; give the password in PGPASSWORD or .pgpass")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return install(context.Background(), *url)
	case "serve":
		path := flags.String("config", "", "configuration file (JSON)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return serve(context.Background(), *path)
	}
	return errors.New(usage)
}

func install(ctx context.Context, url string) (err error) {
	if url == "" {
		return errors.New("install: -db is required")
	}
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("install: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := auditor.Bootstrap(ctx, conn); err != nil {
		return err
	}
	if err := db.Migrate(ctx, conn, auditor.Migrations); err != nil {
		return err
	}
	fmt.Println(`the Auditor's database is ready; set the service account's password with psql: \password cms_auditor`)
	return nil
}

type config struct {
	Listen          string `json:"listen"`
	Database        string `json:"database"`         // signs in as cms_auditor
	SigningKey      string `json:"signing_key"`      // PKCS#8 PEM, ECDSA P-256
	TLSCert         string `json:"tls_cert"`         // PEM
	TLSKey          string `json:"tls_key"`          // PEM
	MainFingerprint string `json:"main_fingerprint"` // SHA-256 of the main server's certificate (DER), hex
	Roots           string `json:"roots"`            // PEM, the root certificates of officers' DSCs
}

// ownerOnly refuses a file holding a secret that the group or others may use.
func ownerOnly(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s must be a regular file that only its owner can use (mode 0600)", path)
	}
	return nil
}

// readRoots reads the root certificates the Auditor trusts. Whoever can change
// this file can make the Auditor accept any signature, so only its owner may.
func readRoots(path string) (*x509.CertPool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("%s must be a regular file that only its owner can change", path)
	}
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("%s holds no certificate in PEM form", path)
	}
	return pool, nil
}

func readConfig(path string) (config, error) {
	var c config
	if err := ownerOnly(path); err != nil {
		return c, fmt.Errorf("configuration: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return c, fmt.Errorf("configuration: %w", err)
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("configuration %s: %w", path, err)
	}
	if c.Listen == "" || c.Database == "" || c.SigningKey == "" || c.TLSCert == "" || c.TLSKey == "" || c.Roots == "" {
		return c, fmt.Errorf("configuration %s: listen, database, signing_key, tls_cert, tls_key, main_fingerprint and roots are all required", path)
	}
	return c, nil
}

func serve(ctx context.Context, path string) error {
	if path == "" {
		return errors.New("serve: -config is required")
	}
	c, err := readConfig(path)
	if err != nil {
		return err
	}
	var fingerprint [32]byte
	raw, err := hex.DecodeString(c.MainFingerprint)
	if err != nil || len(raw) != len(fingerprint) {
		return errors.New("configuration: main_fingerprint must be 64 hex characters")
	}
	copy(fingerprint[:], raw)
	key, err := auditor.LoadKey(c.SigningKey)
	if err != nil {
		return err
	}
	if err := ownerOnly(c.TLSKey); err != nil {
		return fmt.Errorf("TLS key: %w", err)
	}
	cert, err := tls.LoadX509KeyPair(c.TLSCert, c.TLSKey)
	if err != nil {
		return fmt.Errorf("TLS certificate: %w", err)
	}
	roots, err := readRoots(c.Roots)
	if err != nil {
		return fmt.Errorf("root certificates: %w", err)
	}
	conn, err := sql.Open("pgx", c.Database)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer conn.Close()
	if err := conn.PingContext(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	server := &http.Server{
		Addr:              c.Listen,
		Handler:           auditor.New(conn, key, time.Now, roots).Handler(),
		TLSConfig:         auditor.ServerTLS(cert, fingerprint),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("cms-auditor: listening on %s", c.Listen)
	return server.ListenAndServeTLS("", "")
}
