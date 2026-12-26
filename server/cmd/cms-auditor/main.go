// Command cms-auditor runs on the separate Auditor server: it keeps its own copy
// of every block, answers each with a signed receipt (FR-AUD-01) and checks the
// main server's database against its copy (FR-AUD-02, FR-AUD-10) and watches
// that database's command log (FR-ALR-02). It keeps the main server's audit log
// (FR-LOG-01), records its clock (FR-AUD-08) and reads the evidence storage every
// night (FR-AUD-07).
//
//	cms-auditor install -db <superuser database URL>
//	cms-auditor serve -config <file>
//	cms-auditor checkpoint -config <file> [-compare] <file>
//	cms-auditor recordings -config <file> <new folder>
//	cms-auditor backup -config <file>
//	cms-auditor restore-drill -config <file> -key <private key> -in <backup> -report <file>
//	cms-auditor copy-out -config <file> <new file>
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/crlfolder"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
)

const usage = `usage:
  cms-auditor install -db <URL>    prepare the Auditor's database (as the PostgreSQL superuser)
  cms-auditor serve -config <file> receive blocks and run the checks
  cms-auditor restored -config <file>
                                   after the Auditor's database was restored from a backup: hold the whole ledger
  cms-auditor checkpoint -config <file> <new file>
                                   write the newest checkpoint, for the removable media
  cms-auditor checkpoint -config <file> -compare <file>
                                   check such a file against the records here
  cms-auditor recordings -config <file> <new folder>
                                   write the access gateway's recordings into a new folder, for sudoreplay
  cms-auditor backup -config <file>
                                   make one encrypted backup of the Auditor's database
  cms-auditor restore-drill -config <file> -key <file> -in <backup> -report <file> [-sha256 <of the backup>]
                                   restore a backup into an empty database, check it and write the report
  cms-auditor copy-out -config <file> <new file>
                                   write the copy of the ledger, signed, for cms-server put-back on a restored
                                   main server
  cms-auditor new-key <new file>   make a new signing key, for a change of key`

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
	case "restored":
		path := flags.String("config", "", "configuration file (JSON)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return restored(context.Background(), *path)
	case "checkpoint":
		return checkpointCommand(context.Background(), flags, args[1:])
	case "recordings":
		path := flags.String("config", "", "configuration file (JSON)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return recordings(context.Background(), *path, flags.Args())
	case "backup", "restore-drill":
		return backupCommand(flags, args[1:])
	case "copy-out":
		return copyOutCommand(context.Background(), flags, args[1:])
	case "new-key":
		return newKeyCommand(context.Background(), args[1:])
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
	fmt.Println(`the Auditor's database is ready; set the passwords with psql: \password cms_auditor and \password cms_auditor_backup`)
	return nil
}

// restored places the hold of FR-AUD-13 on the whole ledger. It is run by the operator, after a restore of the
// Auditor's database and before serve is started again.
func restored(ctx context.Context, path string) (err error) {
	if path == "" {
		return errors.New("restored: -config is required")
	}
	c, err := readConfig(path)
	if err != nil {
		return err
	}
	conn, err := sql.Open("pgx", c.Database)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	// Placing a hold signs nothing and checks no signature: no key and no roots are needed.
	if err := auditor.New(conn, nil, time.Now, nil).Restored(ctx); err != nil {
		return err
	}
	fmt.Println("the whole ledger is on hold until the Auditor and the Lab Manager release it")
	return nil
}

type config struct {
	Listen string `json:"listen"`
	// The address for the officers' signing programs (F6.15), on a port of its own. Empty: reports cannot be
	// collected, and the log warns of it.
	OfficersListen string `json:"officers_listen"`
	// The address for the access gateway's recordings, on a port of its own, and the SHA-256 of the gateway's
	// certificate (FR-GW-01). Both or neither.
	GatewayListen      string `json:"gateway_listen"`
	GatewayFingerprint string `json:"gateway_fingerprint"`
	// The address for the database's command log, on a port of its own, and the SHA-256 of the certificate of
	// cms-dblog. Both or neither. Without them the log is taken from nobody.
	DBLogListen      string `json:"dblog_listen"`
	DBLogFingerprint string `json:"dblog_fingerprint"`
	Database         string `json:"database"`    // signs in as cms_auditor
	SigningKey       string `json:"signing_key"` // PKCS#8 PEM, ECDSA P-256
	// The key before signing_key, while it is needed (ADR-049): for a planned change its private key, after a loss
	// or theft its public key (PEM). At most one of the two.
	OldSigningKey   string `json:"old_signing_key"`
	OldPublicKey    string `json:"old_public_key"`
	TLSCert         string `json:"tls_cert"`         // PEM
	TLSKey          string `json:"tls_key"`          // PEM
	MainFingerprint string `json:"main_fingerprint"` // SHA-256 of the main server's certificate (DER), hex
	Roots           string `json:"roots"`            // PEM, the root certificates of officers' DSCs
	MainDatabase    string `json:"main_database"`    // URL of the main database, as cms_auditor_ro
	CRLDir          string `json:"crl_dir"`          // folder of revocation lists, DER, *.crl
	// What the live alert expects (SDS §6): this server's address as the main server sees it, and
	// each Super Admin's database account with the address of its computer.
	AuditorAddress string            `json:"auditor_address"`
	Admins         map[string]string `json:"admins"`
	// The folder of the evidence files, mounted read-only, for the nightly check (FR-AUD-07).
	Storage string `json:"storage"`
	// The folder of the second write-once store, mounted read-only (NFR-AVL-02). Empty: no copy is watched, and
	// the log warns of it.
	SecondStorage string `json:"second_storage"`
	// The Auditor's own pages (FR-AUD-09): all four or none.
	ScreensListen string `json:"screens_listen"` // address of the pages, not that of the main server's link
	ScreensOrigin string `json:"screens_origin"` // their address as a browser writes it
	TOTPKey       string `json:"totp_key"`       // 32 bytes, seals the authenticator secrets
	Web           string `json:"web"`            // folder of the built pages
}

func readConfig(path string) (config, error) {
	var c config
	if err := settings.Read(path, &c); err != nil {
		return c, err
	}
	if c.Listen == "" || c.Database == "" || c.SigningKey == "" || c.TLSCert == "" || c.TLSKey == "" || c.Roots == "" || c.MainDatabase == "" || c.CRLDir == "" || c.Storage == "" {
		return c, fmt.Errorf("configuration %s: listen, database, signing_key, tls_cert, tls_key, main_fingerprint, roots, main_database, crl_dir and storage are all required", path)
	}
	if c.SecondStorage == c.Storage {
		return c, fmt.Errorf("configuration %s: second_storage must be another folder than storage", path)
	}
	if err := checkOfficersListen(c.OfficersListen, c.Listen, c.ScreensListen); err != nil {
		return c, fmt.Errorf("configuration %s: %w", path, err)
	}
	if err := checkGateway(c); err != nil {
		return c, fmt.Errorf("configuration %s: %w", path, err)
	}
	if err := checkDBLog(c); err != nil {
		return c, fmt.Errorf("configuration %s: %w", path, err)
	}
	// The checks read the main server over the network: its certificate is verified (SDS §12). The URL holds
	// a password, so it is never repeated in a message.
	if u, err := url.Parse(c.MainDatabase); err != nil || u.Query().Get("sslmode") != "verify-full" {
		return c, fmt.Errorf("configuration %s: main_database must be a postgres:// URL with sslmode=verify-full", path)
	}
	// Without these the command log would not be watched, so a missing entry is refused.
	if _, err := netip.ParseAddr(c.AuditorAddress); err != nil {
		return c, fmt.Errorf("configuration %s: auditor_address must be the IP address of this server, as the main server sees it", path)
	}
	if c.Admins == nil {
		return c, fmt.Errorf("configuration %s: admins is required: each Super Admin's database account and the address of its computer", path)
	}
	for account, address := range c.Admins {
		if _, err := netip.ParseAddr(address); err != nil || !strings.HasPrefix(account, "cms_admin_") {
			return c, fmt.Errorf("configuration %s: admins: %q must be an account cms_admin_<name> with one IP address", path, account)
		}
	}
	return c, checkScreens(path, c)
}

// checkScreens checks the four settings of the pages, when any of them is there.
func checkScreens(path string, c config) error {
	entries := []struct{ name, value string }{
		{"screens_listen", c.ScreensListen}, {"screens_origin", c.ScreensOrigin}, {"totp_key", c.TOTPKey}, {"web", c.Web},
	}
	set := 0
	for _, e := range entries {
		if e.value != "" {
			set++
		}
	}
	if set == 0 {
		return nil
	}
	for _, e := range entries {
		if e.value == "" {
			return fmt.Errorf("configuration %s: the entry %q is missing: the four settings of the pages go together", path, e.name)
		}
	}
	if c.ScreensListen == c.Listen {
		return fmt.Errorf("configuration %s: screens_listen must be another address than listen", path)
	}
	if err := settings.CheckOrigin(c.ScreensOrigin); err != nil {
		return fmt.Errorf("configuration %s: screens_origin %w", path, err)
	}
	if fi, err := os.Stat(c.Web); err != nil || !fi.IsDir() {
		return fmt.Errorf("configuration %s: web: %s must be an existing folder", path, c.Web)
	}
	keys := []settings.Entry{}
	if c.OldSigningKey != "" {
		keys = append(keys, settings.Entry{Name: "old_signing_key", Path: c.OldSigningKey})
	}
	return settings.NotServed(c.Web, append(keys, []settings.Entry{
		{Name: "signing_key", Path: c.SigningKey}, {Name: "tls_key", Path: c.TLSKey}, {Name: "totp_key", Path: c.TOTPKey},
		{Name: "storage", Path: c.Storage}, {Name: "the configuration file", Path: path},
	}...))
}

// pages is the server of the Auditor's own pages: nil when they are not set up. It asks no client certificate.
func pages(c config, aud *auditor.Auditor, cert tls.Certificate) (*http.Server, func() error, error) {
	if c.ScreensListen == "" {
		return nil, nil, nil
	}
	key, err := secrets.ReadKeyFile(c.TOTPKey)
	if err != nil {
		return nil, nil, fmt.Errorf("configuration: totp_key: %w", err)
	}
	web, err := os.OpenRoot(c.Web)
	if err != nil {
		return nil, nil, fmt.Errorf("configuration: web: %w", err)
	}
	handler, err := aud.Screens(auditor.ScreensConfig{Secrets: auth.Secrets{Key: key}, Origin: c.ScreensOrigin, Web: web})
	if err != nil {
		return nil, nil, errors.Join(err, web.Close())
	}
	// HTTP/1.1 only, so that the limits below hold for every connection.
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	return &http.Server{
		Addr:              c.ScreensListen,
		Handler:           handler,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}},
		Protocols:         &protocols,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}, web.Close, nil
}

// The most connections this server holds open: to its own database, and to the main one as cms_auditor_ro. Each
// PostgreSQL takes 100 as installed, and other accounts need room too (installation guide).
//
// limit: a comparison or a full check reads outside the transaction that holds its lock, so it needs a second
// or third connection. Few run at a time, far fewer than auditorConns. Upgrade path: read in that transaction.
const (
	auditorConns = 40
	mainConns    = 10
)

// openPool is sql.Open with a limit of open connections. Further work waits for a free one.
func openPool(url string, most int) (*sql.DB, error) {
	conn, err := sql.Open("pgx", url)
	if err == nil {
		conn.SetMaxOpenConns(most)
	}
	return conn, err
}

// newAuditor is the Auditor with what the configuration tells it to watch.
func newAuditor(c config, conn *sql.DB, key *auditor.Key, roots *x509.CertPool) *auditor.Auditor {
	aud := auditor.New(conn, key, time.Now, roots)
	aud.LogRules = auditor.LogRules{AuditorAddress: c.AuditorAddress, Admins: c.Admins}
	aud.FilesDir = c.Storage
	aud.SecondDir = c.SecondStorage
	aud.ExpectGateway = c.GatewayListen != ""
	aud.LogHasItsOwnAddress = true // the main server's certificate posts no line
	return aud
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
	if err := settings.OwnerOnly(c.TLSKey); err != nil {
		return fmt.Errorf("TLS key: %w", err)
	}
	cert, err := tls.LoadX509KeyPair(c.TLSCert, c.TLSKey)
	if err != nil {
		return fmt.Errorf("TLS certificate: %w", err)
	}
	roots, err := settings.ReadRoots(c.Roots)
	if err != nil {
		return fmt.Errorf("root certificates: %w", err)
	}
	lists := &crlfolder.Folder{Dir: c.CRLDir, Program: "cms-auditor"}
	if lists.Roots, err = settings.RootCertificates(c.Roots); err != nil {
		return fmt.Errorf("root certificates: %w", err)
	}
	if err := lists.Check(time.Now()); err != nil {
		return fmt.Errorf("configuration: crl_dir: %w", err)
	}
	conn, err := openPool(c.Database, auditorConns)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer conn.Close()
	if err := conn.PingContext(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	if err := db.CheckProtected(ctx, conn, db.AuditorAddOnly, true); err != nil {
		return fmt.Errorf("the Auditor does not start: %w", err)
	}
	// Not reached for here: the Auditor starts and receives while the main server is down (FR-AUD-09).
	mainDB, err := openPool(c.MainDatabase, mainConns)
	if err != nil {
		return errors.New("configuration: main_database is not a usable database URL")
	}
	defer mainDB.Close()
	aud := newAuditor(c, conn, key, roots)
	if err := oldKeys(c, aud); err != nil {
		return err
	}
	if err := aud.CheckKeys(ctx); err != nil {
		return err
	}
	if c.SecondStorage == "" {
		log.Print("cms-auditor: warning: second_storage is not set: nothing watches the nightly copy of the evidence files")
	}
	store := &auth.RevocationLists{DB: conn}
	lists.Load(ctx, store, time.Now()) // before the first block can arrive
	watchCtx, stop := context.WithCancel(ctx)
	kept := make(chan struct{})
	go func() {
		defer close(kept)
		lists.Keep(watchCtx, store)
	}()
	screens, closeWeb, err := pages(c, aud, cert)
	if err != nil {
		stop()
		<-kept
		return err
	}
	ticker := time.NewTicker(time.Second)
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		aud.Watch(watchCtx, mainDB, ticker.C)
	}()
	defer func() {
		stop()
		ticker.Stop()
		<-watched
		<-kept
	}()
	server := &http.Server{
		Addr:              c.Listen,
		Handler:           aud.Handler(),
		TLSConfig:         auditor.ServerTLS(cert, fingerprint),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	// Every address is taken before the link is served: a server that starts has its pages.
	link, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return fmt.Errorf("configuration: listen: %w", err)
	}
	served := make(chan error, 5)
	officers, err := serveOfficers(c.OfficersListen, aud, cert, served)
	if err != nil {
		return errors.Join(err, link.Close())
	}
	if officers != nil {
		defer officers.Close()
	}
	commandLog, err := serveDBLog(c, aud, cert, served)
	if err != nil {
		return errors.Join(err, link.Close())
	}
	if commandLog != nil {
		defer commandLog.Close()
	}
	gateway, err := serveGateway(c, aud, cert, served)
	if err != nil {
		return errors.Join(err, link.Close())
	}
	if gateway != nil {
		defer gateway.Close()
	}
	if screens != nil {
		defer func() {
			if err := closeWeb(); err != nil {
				log.Printf("cms-auditor: close the folder of the pages: %v", err)
			}
		}()
		listener, err := net.Listen("tcp", c.ScreensListen)
		if err != nil {
			return errors.Join(fmt.Errorf("configuration: screens_listen: %w", err), link.Close())
		}
		go func() { served <- screens.ServeTLS(listener, "", "") }()
		defer screens.Close()
		log.Printf("cms-auditor: the Auditor's pages are on %s, %s", c.ScreensListen, c.ScreensOrigin)
	}
	go func() { served <- server.ServeTLS(link, "", "") }()
	defer server.Close()
	log.Printf("cms-auditor: listening on %s", c.Listen)
	return <-served
}
