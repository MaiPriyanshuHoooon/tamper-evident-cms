// Command cms-auditor runs on the separate Auditor server: it keeps its own copy
// of every block, answers each with a signed receipt (FR-AUD-01) and checks the
// main server's database against its copy (FR-AUD-02, FR-AUD-10) and watches
// that database's command log (FR-ALR-02). It keeps the main server's audit log
// (FR-LOG-01), records its clock (FR-AUD-08) and reads the evidence storage every
// night (FR-AUD-07).
//
//	cms-auditor install -db <superuser database URL>
//	cms-auditor serve -config <file>
//	cms-auditor backup -config <file>
//	cms-auditor restore-drill -config <file> -key <private key> -in <backup> -report <file>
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
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
)

const usage = `usage:
  cms-auditor install -db <URL>    prepare the Auditor's database (as the PostgreSQL superuser)
  cms-auditor serve -config <file> receive blocks and run the checks
  cms-auditor restored -config <file>
                                   after the Auditor's database was restored from a backup: hold the whole ledger
  cms-auditor backup -config <file>
                                   make one encrypted backup of the Auditor's database
  cms-auditor restore-drill -config <file> -key <file> -in <backup> -report <file>
                                   restore a backup into an empty database, check it and write the report`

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
	case "backup", "restore-drill":
		return backupCommand(flags, args[1:])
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
	OfficersListen  string `json:"officers_listen"`
	Database        string `json:"database"`         // signs in as cms_auditor
	SigningKey      string `json:"signing_key"`      // PKCS#8 PEM, ECDSA P-256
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
	if err := checkOfficersListen(c.OfficersListen, c.Listen); err != nil {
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
	return c, nil
}

// newAuditor is the Auditor with what the configuration tells it to watch.
func newAuditor(c config, conn *sql.DB, key *auditor.Key, roots *x509.CertPool) *auditor.Auditor {
	aud := auditor.New(conn, key, time.Now, roots)
	aud.LogRules = auditor.LogRules{AuditorAddress: c.AuditorAddress, Admins: c.Admins}
	aud.FilesDir = c.Storage
	aud.SecondDir = c.SecondStorage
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
	if err := lists.Check(time.Now()); err != nil {
		return fmt.Errorf("configuration: crl_dir: %w", err)
	}
	conn, err := sql.Open("pgx", c.Database)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer conn.Close()
	if err := conn.PingContext(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	// Not reached for here: the Auditor starts and receives while the main server is down (FR-AUD-09).
	mainDB, err := sql.Open("pgx", c.MainDatabase)
	if err != nil {
		return errors.New("configuration: main_database is not a usable database URL")
	}
	defer mainDB.Close()
	aud := newAuditor(c, conn, key, roots)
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
	failed := make(chan error, 2)
	officers, err := serveOfficers(c.OfficersListen, aud, cert, failed)
	if err != nil {
		return err
	}
	if officers != nil {
		defer officers.Close()
	}
	log.Printf("cms-auditor: listening on %s", c.Listen)
	go func() { failed <- server.ListenAndServeTLS("", "") }()
	defer server.Close()
	return <-failed
}
