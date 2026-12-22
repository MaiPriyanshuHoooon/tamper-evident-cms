package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/crlfolder"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

// config is the configuration file. Every entry is required.
type config struct {
	Listen             string `json:"listen"`              // host:port
	Origin             string `json:"origin"`              // address of the pages: https://host[:port]
	Database           string `json:"database"`            // signs in as cms_app
	TLSCert            string `json:"tls_cert"`            // PEM; for the pages and for the feed
	TLSKey             string `json:"tls_key"`             // PEM
	RootCerts          string `json:"root_certs"`          // PEM, the roots of officers' DSCs
	CRLDir             string `json:"crl_dir"`             // folder of revocation lists, DER, *.crl
	TOTPKey            string `json:"totp_key"`            // 32 bytes
	LockKey            string `json:"lock_key"`            // 32 bytes
	Storage            string `json:"storage"`             // folder of the evidence files
	Web                string `json:"web"`                 // folder of the built web pages
	AuditorURL         string `json:"auditor_url"`         // https://host:port
	AuditorFingerprint string `json:"auditor_fingerprint"` // SHA-256 of the Auditor's certificate (DER), hex
	AuditorKey         string `json:"auditor_key"`         // PEM, the Auditor's public signing key
}

// server is a checked installation, ready to serve.
type server struct {
	config
	cert        tls.Certificate
	roots       *x509.CertPool
	totpKey     [32]byte
	lockKey     secrets.Key
	auditorKey  *ecdsa.PublicKey
	fingerprint [32]byte
	web         *os.Root
	db          *sql.DB
	lists       *crlfolder.Folder
}

func (s *server) close() {
	if err := errors.Join(s.web.Close(), s.db.Close()); err != nil {
		slog.Warn("cms-server: close", "err", err)
	}
}

// load reads the configuration and checks everything that serve needs. It
// writes nothing and listens nowhere.
func load(ctx context.Context, path string) (_ *server, err error) {
	s := &server{}
	c := &s.config
	if err := settings.Read(path, c); err != nil {
		return nil, err
	}
	for _, e := range []struct{ name, value string }{
		{"listen", c.Listen}, {"origin", c.Origin}, {"database", c.Database},
		{"tls_cert", c.TLSCert}, {"tls_key", c.TLSKey}, {"root_certs", c.RootCerts},
		{"crl_dir", c.CRLDir}, {"totp_key", c.TOTPKey}, {"lock_key", c.LockKey},
		{"storage", c.Storage}, {"web", c.Web}, {"auditor_url", c.AuditorURL},
		{"auditor_fingerprint", c.AuditorFingerprint}, {"auditor_key", c.AuditorKey},
	} {
		if e.value == "" {
			return nil, fmt.Errorf("configuration: the entry %q is missing or empty", e.name)
		}
	}
	// wrong names the entry that a check refused.
	wrong := func(name string, err error) error { return fmt.Errorf("configuration: %s: %w", name, err) }

	if err := checkListen(c.Listen); err != nil {
		return nil, wrong("listen", err)
	}
	if err := checkOrigin(c.Origin); err != nil {
		return nil, wrong("origin", err)
	}
	certPEM, err := settings.ReadFile(c.TLSCert)
	if err == nil {
		_, err = settings.PEM(c.TLSCert, "CERTIFICATE")
	}
	if err != nil {
		return nil, wrong("tls_cert", err)
	}
	if err := settings.OwnerOnly(c.TLSKey); err != nil {
		return nil, wrong("tls_key", err)
	}
	keyPEM, err := settings.ReadFile(c.TLSKey)
	if err != nil {
		return nil, wrong("tls_key", err)
	}
	if s.cert, err = tls.X509KeyPair(certPEM, keyPEM); err != nil {
		return nil, wrong("tls_cert and tls_key", err)
	}
	if s.roots, err = settings.ReadRoots(c.RootCerts); err != nil {
		return nil, wrong("root_certs", err)
	}
	if s.totpKey, err = secrets.ReadKeyFile(c.TOTPKey); err != nil {
		return nil, wrong("totp_key", err)
	}
	lockKey, err := secrets.ReadKeyFile(c.LockKey)
	if err != nil {
		return nil, wrong("lock_key", err)
	}
	if s.totpKey == lockKey {
		return nil, errors.New("configuration: totp_key and lock_key hold the same key; each needs its own")
	}
	if s.lockKey, err = secrets.LoadKey(c.LockKey); err != nil {
		return nil, wrong("lock_key", err)
	}
	if err := checkFolders(path, c); err != nil {
		return nil, err
	}

	u, err := url.Parse(c.AuditorURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, wrong("auditor_url", errors.New("must be https://host:port"))
	}
	raw, err := hex.DecodeString(c.AuditorFingerprint)
	if err != nil || len(raw) != len(s.fingerprint) {
		return nil, wrong("auditor_fingerprint", errors.New("must be 64 hexadecimal characters"))
	}
	copy(s.fingerprint[:], raw)
	if s.auditorKey, err = readPublicKey(c.AuditorKey); err != nil {
		return nil, wrong("auditor_key", err)
	}
	s.lists = &crlfolder.Folder{Dir: c.CRLDir, Program: "cms-server"}
	if err := s.lists.Check(time.Now()); err != nil {
		return nil, wrong("crl_dir", err)
	}

	if s.web, err = os.OpenRoot(c.Web); err != nil {
		return nil, wrong("web", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.web.Close())
		}
	}()
	if fi, err := s.web.Stat("index.html"); err != nil || !fi.Mode().IsRegular() {
		return nil, wrong("web", errors.New("the folder has no index.html: give the folder of the built web pages"))
	}

	var hide func(error) error
	if s.db, hide, err = openDatabase(c.Database); err != nil {
		return nil, wrong("database", err)
	}
	if err := checkDatabase(ctx, s.db); err != nil {
		return nil, errors.Join(hide(err), s.db.Close())
	}
	return s, nil
}

// checkDatabase refuses a database that cms-server must not work on.
func checkDatabase(ctx context.Context, conn *sql.DB) error {
	ping, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var user string
	if err := conn.QueryRowContext(ping, `SELECT current_user`).Scan(&user); err != nil {
		return fmt.Errorf("configuration: database: %w", err)
	}
	// Any other account could hold rights that undo the add-only protection.
	if user != "cms_app" {
		return fmt.Errorf("configuration: database: cms-server signs in as cms_app, not as %s", user)
	}
	if err := db.Current(ctx, conn, db.Migrations); err != nil {
		return fmt.Errorf("the database does not match this release (see cms-server migrate): %w", err)
	}
	if err := ledger.CheckStored(ctx, conn); err != nil {
		return fmt.Errorf("the ledger check failed, the server does not start: %w", err)
	}
	return nil
}

func checkListen(address string) error {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return errors.New("must be host:port")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errors.New("the port must be a number from 1 to 65535")
	}
	return nil
}

// checkOrigin wants the address in the very form a browser sends it in Origin,
// because the two are compared as text.
func checkOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || origin != "https://"+u.Host ||
		origin != strings.ToLower(origin) || u.Port() == "443" {
		return errors.New("must be https://host or https://host:port, in small letters, with no path and without :443")
	}
	return nil
}

// checkFolders checks the storage folder, and that nothing secret lies in the
// folder that is served to browsers.
func checkFolders(configPath string, c *config) error {
	web, err := resolve(c.Web)
	if err != nil {
		return fmt.Errorf("configuration: web: %w", err)
	}
	if fi, err := os.Stat(c.Storage); err != nil || !fi.IsDir() {
		return fmt.Errorf("configuration: storage: %s must be an existing folder", c.Storage)
	}
	for _, e := range []struct{ name, path string }{
		{"storage", c.Storage}, {"tls_key", c.TLSKey}, {"totp_key", c.TOTPKey},
		{"lock_key", c.LockKey}, {"the configuration file", configPath},
	} {
		p, err := resolve(e.path)
		if err != nil {
			return fmt.Errorf("configuration: %s: %w", e.name, err)
		}
		if rel, err := filepath.Rel(web, p); err == nil && filepath.IsLocal(rel) {
			return fmt.Errorf("configuration: %s: %s is inside the web folder, which every browser can read", e.name, e.path)
		}
	}
	return nil
}

// resolve is the absolute path with every link followed.
func resolve(path string) (string, error) {
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(p)
}

func readPublicKey(path string) (*ecdsa.PublicKey, error) {
	blocks, err := settings.PEM(path, "PUBLIC KEY")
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
