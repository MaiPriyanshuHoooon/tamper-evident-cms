package main

// The servers of the demo: two PostgreSQL clusters, a certificate authority and keys made now, the main server
// with its log sender, and the Auditor server, all set up with the programs' own commands as an installation is.

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
)

// certified is how long the certificates and the list of the demo are good.
const certified = 30 * 24 * time.Hour

// postgresBin is the folder of the programs of PostgreSQL 16.
func postgresBin() (string, error) {
	candidates := []string{os.Getenv("PG_BIN"), "/usr/lib/postgresql/16/bin", "/usr/pgsql-16/bin",
		"/opt/homebrew/opt/postgresql@16/bin", "/usr/local/opt/postgresql@16/bin",
		"/Applications/Postgres.app/Contents/Versions/16/bin"}
	if p, err := exec.LookPath("initdb"); err == nil {
		candidates = append(candidates, filepath.Dir(p))
	}
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		out, err := exec.Command(filepath.Join(dir, "postgres"), "--version").Output()
		if err == nil && strings.Contains(string(out), "(PostgreSQL) 16") {
			return dir, nil
		}
	}
	return "", errors.New("PostgreSQL 16 is not found: install it, or set PG_BIN to the folder that holds initdb")
}

// running is the processes and folders of one demo.
type running struct {
	dir, pgBin string
	owner      *syscall.Credential // the account of PostgreSQL when the demo is run as root, else nil
	lock       *os.File
	failed     context.CancelCauseFunc // a program of the demo ended by itself
	stops      []func() error          // run last first
	// For the acceptance run only; the demo sets neither. statements are run in the main database before its
	// command log is on, as at an installation, and admins is that entry of the Auditor's configuration.
	statements []string
	admins     map[string]string
}

func (r *running) path(parts ...string) string {
	return filepath.Join(append([]string{r.dir}, parts...)...)
}

func (r *running) stop() (err error) {
	for i := len(r.stops) - 1; i >= 0; i-- {
		err = errors.Join(err, r.stops[i]())
	}
	r.stops = nil
	return err
}

// keep starts a program that runs as long as the demo. The returned function ends it.
func (r *running) keep(cmd *exec.Cmd, end os.Signal) (func() error, error) {
	name := filepath.Base(cmd.Path)
	cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = os.Stderr, os.Stderr, []*os.File{r.lock}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	asked := make(chan struct{})
	ended := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		select {
		case <-asked:
		default:
			r.failed(fmt.Errorf("%s ended by itself: %v", name, err))
		}
		ended <- err
	}()
	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		stopped = true
		close(asked)
		if err := cmd.Process.Signal(end); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		select {
		case <-ended:
			return nil
		case <-time.After(15 * time.Second):
			return errors.Join(fmt.Errorf("%s did not stop", name), cmd.Process.Kill())
		}
	}
	r.stops = append(r.stops, stop)
	return stop, nil
}

// asOwner runs a program of PostgreSQL under the account that owns its files.
func (r *running) asOwner(cmd *exec.Cmd) *exec.Cmd {
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "LC_ALL=C") // PostgreSQL on macOS does not start without a locale
	if r.owner != nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: r.owner}
	}
	return cmd
}

// give hands a file or folder to the account of PostgreSQL.
func (r *running) give(path string) error {
	if r.owner == nil {
		return nil
	}
	return os.Chown(path, int(r.owner.Uid), int(r.owner.Gid))
}

func listening(ctx context.Context, address string) error {
	for {
		c, err := net.DialTimeout("tcp", address, time.Second)
		if err == nil {
			return c.Close()
		}
		if err := pause(ctx, 100*time.Millisecond); err != nil {
			return fmt.Errorf("nothing listens on %s: %w", address, err)
		}
	}
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-time.After(d):
		return nil
	}
}

// ---- PostgreSQL

// cluster is one PostgreSQL of the demo, in a folder of its own, signing in by password only.
type cluster struct {
	r             *running
	folder, super string // super is the password of the superuser
	port          int
	stop          func() error
}

func (r *running) newCluster(ctx context.Context, name string, port int) (*cluster, error) {
	c := &cluster{r: r, folder: r.path(name), super: secret(), port: port}
	for _, d := range []string{c.folder, c.socket(), c.logs()} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return nil, err
		}
		if err := r.give(d); err != nil {
			return nil, err
		}
	}
	pw := filepath.Join(c.folder, "superuser-password")
	if err := os.WriteFile(pw, []byte(c.super), 0o600); err != nil {
		return nil, err
	}
	if err := r.give(pw); err != nil {
		return nil, err
	}
	init := r.asOwner(exec.CommandContext(ctx, filepath.Join(r.pgBin, "initdb"), "-D", filepath.Join(c.folder, "data"),
		"-U", "postgres", "--auth=scram-sha-256", "--pwfile="+pw, "-E", "UTF8", "--locale=C"))
	if out, err := init.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("initdb: %w\n%s", err, out)
	}
	return c, nil
}

func (c *cluster) socket() string { return filepath.Join(c.folder, "socket") }
func (c *cluster) logs() string   { return filepath.Join(c.folder, "log") }

// start runs the cluster with the settings, and waits until it answers.
func (c *cluster) start(ctx context.Context, settings ...string) error {
	args := []string{"-D", filepath.Join(c.folder, "data")}
	for _, s := range append([]string{"listen_addresses=127.0.0.1", "port=" + strconv.Itoa(c.port),
		"unix_socket_directories=" + c.socket(), "unix_socket_permissions=0700"}, settings...) {
		args = append(args, "-c", s)
	}
	// SIGINT is PostgreSQL's fast shutdown.
	stop, err := c.r.keep(c.r.asOwner(exec.Command(filepath.Join(c.r.pgBin, "postgres"), args...)), os.Interrupt)
	if err != nil {
		return err
	}
	c.stop = stop
	return c.ready(ctx)
}

// ready waits until PostgreSQL has written that it takes connections, as pg_ctl -w does. The demo asks nothing: a
// question during the start is refused and stands in the command log with an account, which the Auditor alerts.
func (c *cluster) ready(ctx context.Context) error {
	file := filepath.Join(c.folder, "data", "postmaster.pid")
	for {
		b, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if lines := strings.Split(string(b), "\n"); len(lines) > 7 && strings.TrimSpace(lines[7]) == "ready" {
			return nil
		}
		if err := pause(ctx, 200*time.Millisecond); err != nil {
			return err
		}
	}
}

// url is the address of a database for an account, over the cluster's own socket. Without a password it is for a
// program that takes it from PGPASSWORD, so that the password is not in the list of processes.
func (c *cluster) url(account, password, database string) string {
	who := url.User(account)
	if password != "" {
		who = url.UserPassword(account, password)
	}
	return (&url.URL{Scheme: "postgres", User: who, Path: "/" + database,
		RawQuery: url.Values{"host": {c.socket()}, "port": {strconv.Itoa(c.port)}}.Encode()}).String()
}

// open is a connection of the superuser.
func (c *cluster) open(database string) (*sql.DB, error) {
	return sql.Open("pgx", c.url("postgres", c.super, database))
}

// exec runs statements as the superuser.
func (c *cluster) exec(ctx context.Context, database string, statements ...string) (err error) {
	conn, err := c.open(database)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	for _, s := range statements {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// command runs one of the system's own installation commands as the superuser.
func (c *cluster) command(ctx context.Context, program string, args ...string) error {
	cmd := exec.CommandContext(ctx, c.r.path("bin", program), args...)
	cmd.Env = append(os.Environ(), "PGPASSWORD="+c.super)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w\n%s", program, args[0], err, out)
	}
	return nil
}

// ---- secrets and certificates, all made now

func secret() string {
	b := make([]byte, 16)
	rand.Read(b) // never returns an error
	return hex.EncodeToString(b)
}

func newKey() (*ecdsa.PrivateKey, error) { return ecdsa.GenerateKey(elliptic.P256(), rand.Reader) }

type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// certify makes a certificate for the key of pub; without an issuer it is the authority's own.
func certify(tpl *x509.Certificate, issuer *authority, pub crypto.PublicKey, key *ecdsa.PrivateKey) (*x509.Certificate, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return nil, err
	}
	tpl.SerialNumber, tpl.NotBefore, tpl.NotAfter = serial, time.Now().Add(-time.Hour), time.Now().Add(certified)
	parent := tpl
	if issuer != nil {
		parent, key = issuer.cert, issuer.key
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, parent, pub, key)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

func newAuthority(name string) (authority, error) {
	key, err := newKey()
	if err != nil {
		return authority{}, err
	}
	cert, err := certify(&x509.Certificate{Subject: pkix.Name{CommonName: name}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}, nil, key.Public(), key)
	return authority{cert, key}, err
}

// write puts a new file that only its user can use.
func (r *running) write(name string, data []byte) (string, error) {
	p := r.path(name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	return p, os.WriteFile(p, data, 0o600)
}

func pemBlock(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

// server writes the TLS certificate and key of one server for 127.0.0.1 and returns their files and the
// fingerprint that the other side knows it by.
func (r *running) server(ca authority, name string) (crt, key, fingerprint string, err error) {
	k, err := newKey()
	if err != nil {
		return "", "", "", err
	}
	cert, err := certify(&x509.Certificate{Subject: pkix.Name{CommonName: "DEMO " + name},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}, &ca, k.Public(), nil)
	if err != nil {
		return "", "", "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return "", "", "", err
	}
	if crt, err = r.write("certs/"+name+".crt", pemBlock("CERTIFICATE", cert.Raw)); err != nil {
		return "", "", "", err
	}
	key, err = r.write("certs/"+name+".key", pemBlock("PRIVATE KEY", der))
	sum := sha256.Sum256(cert.Raw)
	return crt, key, hex.EncodeToString(sum[:]), err
}

// installation is the demo as set up: what the made-up officers and the signing program need.
type installation struct {
	ca, dscRoot authority
	caFile      string
	officers    []*officer
	auditorKey  *ecdsa.PublicKey
	auditorPin  [32]byte // the fingerprint of the Auditor's certificate
	main        *cluster
	auditorDB   *cluster
	stopAuditor func() error // the acceptance run switches the Auditor server off and on
}

// install starts the two PostgreSQL clusters and both servers.
func (r *running) install(ctx context.Context, web, webAuditor string) (in *installation, err error) {
	in = &installation{}
	if in.ca, err = newAuthority("DEMO certificate authority, not for real use"); err != nil {
		return nil, err
	}
	if in.dscRoot, err = newAuthority("DEMO DSC root, not a real certificate authority"); err != nil {
		return nil, err
	}
	if in.caFile, err = r.write("certs/demo-ca.crt", pemBlock("CERTIFICATE", in.ca.cert.Raw)); err != nil {
		return nil, err
	}
	if in.officers, err = newOfficers(in.dscRoot); err != nil {
		return nil, err
	}
	roots, err := r.write("certs/dsc-root.pem", pemBlock("CERTIFICATE", in.dscRoot.cert.Raw))
	if err != nil {
		return nil, err
	}
	crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1),
		ThisUpdate: time.Now().Add(-time.Minute), NextUpdate: time.Now().Add(certified)}, in.dscRoot.cert, in.dscRoot.key)
	if err != nil {
		return nil, err
	}
	list, err := r.write("crl/dsc.crl", crl)
	if err != nil {
		return nil, err
	}
	mainCrt, mainKey, mainPin, err := r.server(in.ca, "main-server")
	if err != nil {
		return nil, err
	}
	// The command log is sent with a certificate of its own, not with the web server's.
	logCrt, logKey, logPin, err := r.server(in.ca, "command-log")
	if err != nil {
		return nil, err
	}
	auditorCrt, auditorKey, auditorPin, err := r.server(in.ca, "auditor-server")
	if err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(auditorPin)
	if err != nil {
		return nil, err
	}
	in.auditorPin = [32]byte(raw)

	// The main database. Its accounts and tables are made before its command log is switched on, as at an
	// installation, so that the Auditor does not judge the set-up.
	if in.main, err = r.newCluster(ctx, "main-database", mainDBPort); err != nil {
		return nil, err
	}
	dbCrt, dbKey, _, err := r.server(in.ca, "main-database-server")
	if err != nil {
		return nil, err
	}
	// PostgreSQL reads them under its own account.
	for _, f := range []*string{&dbCrt, &dbKey} {
		data, err := os.ReadFile(*f)
		if err != nil {
			return nil, err
		}
		*f = filepath.Join(in.main.folder, filepath.Base(*f))
		if err := os.WriteFile(*f, data, 0o600); err != nil {
			return nil, err
		}
		if err := r.give(*f); err != nil {
			return nil, err
		}
	}
	tlsOn := []string{"ssl=on", "ssl_cert_file=" + dbCrt, "ssl_key_file=" + dbKey}
	if err := in.main.start(ctx); err != nil {
		return nil, err
	}
	appPassword, readPassword := secret(), secret()
	if err := in.main.exec(ctx, "postgres", `CREATE DATABASE cms`); err != nil {
		return nil, err
	}
	if err := in.main.command(ctx, "cms-server", "bootstrap", "-db", in.main.url("postgres", "", "cms")); err != nil {
		return nil, err
	}
	if err := in.main.command(ctx, "cms-server", "migrate", "-db", in.main.url("postgres", "", "cms")); err != nil {
		return nil, err
	}
	if err := in.main.exec(ctx, "cms", "ALTER ROLE cms_app PASSWORD '"+appPassword+"'",
		"ALTER ROLE cms_auditor_ro PASSWORD '"+readPassword+"'"); err != nil {
		return nil, err
	}
	if err := in.main.exec(ctx, "cms", r.statements...); err != nil {
		return nil, err
	}
	if err := in.main.stop(); err != nil {
		return nil, err
	}
	// The settings of the command log are those of the installation guide, section 5.2.
	if err := in.main.start(ctx, append(tlsOn, "logging_collector=on", "log_destination=csvlog", "log_connections=on",
		"log_disconnections=on", "log_statement=all", "log_directory="+in.main.logs(),
		"log_filename=postgresql-%Y-%m-%d_%H%M%S.log", "log_truncate_on_rotation=off", "log_file_mode=0640",
		"log_parameter_max_length=0", "log_timezone=UTC", "lc_messages=C")...); err != nil {
		return nil, err
	}

	if in.auditorDB, err = r.newCluster(ctx, "auditor-database", auditorDBPort); err != nil {
		return nil, err
	}
	if err := in.auditorDB.start(ctx); err != nil {
		return nil, err
	}
	auditorPassword := secret()
	if err := in.auditorDB.exec(ctx, "postgres", `CREATE DATABASE cms_auditor`); err != nil {
		return nil, err
	}
	if err := in.auditorDB.command(ctx, "cms-auditor", "install", "-db", in.auditorDB.url("postgres", "", "cms_auditor")); err != nil {
		return nil, err
	}
	if err := in.auditorDB.exec(ctx, "cms_auditor", "ALTER ROLE cms_auditor PASSWORD '"+auditorPassword+"'"); err != nil {
		return nil, err
	}

	signing, err := newKey()
	if err != nil {
		return nil, err
	}
	in.auditorKey = &signing.PublicKey
	der, err := x509.MarshalPKCS8PrivateKey(signing)
	if err != nil {
		return nil, err
	}
	signingFile, err := r.write("auditor/signing.key", pemBlock("PRIVATE KEY", der))
	if err != nil {
		return nil, err
	}
	if der, err = x509.MarshalPKIXPublicKey(&signing.PublicKey); err != nil {
		return nil, err
	}
	signingPub, err := r.write("server/auditor-signing.pub", pemBlock("PUBLIC KEY", der))
	if err != nil {
		return nil, err
	}
	if r.admins == nil {
		r.admins = map[string]string{}
	}
	keys := map[string]string{}
	for _, name := range []string{"server/totp.key", "server/lock.key", "auditor/totp.key"} {
		key := make([]byte, 32)
		rand.Read(key) // never returns an error
		if keys[name], err = r.write(name, key); err != nil {
			return nil, err
		}
	}
	// The evidence folder, which the Auditor reads every night, and the folder where large files wait: without
	// upload_folder the server takes that of an installation.
	storage, pages, auditorPages := r.path("evidence"), r.path("server", "web"), r.path("auditor", "web")
	uploads := r.path("server", "uploads")
	for _, d := range []string{storage, uploads, r.path("dblog")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	if err := demoPages(web, pages); err != nil {
		return nil, err
	}
	if err := demoFiles(in.dscRoot, pages); err != nil {
		return nil, err
	}
	if err := demoPages(webAuditor, auditorPages); err != nil {
		return nil, err
	}

	auditorConfig, err := r.config("auditor/cms-auditor.json", map[string]any{
		"listen": linkAddr, "officers_listen": officersAddr,
		"database":    "postgres://cms_auditor:" + auditorPassword + "@127.0.0.1:" + strconv.Itoa(auditorDBPort) + "/cms_auditor",
		"signing_key": signingFile, "tls_cert": auditorCrt, "tls_key": auditorKey, "main_fingerprint": mainPin, "roots": roots,
		"main_database": "postgres://cms_auditor_ro:" + readPassword + "@127.0.0.1:" + strconv.Itoa(mainDBPort) +
			"/cms?sslmode=verify-full&sslrootcert=" + url.QueryEscape(in.caFile),
		"crl_dir": filepath.Dir(list), "auditor_address": "127.0.0.1", "admins": r.admins, "storage": storage,
		"screens_listen": auditorAddr, "screens_origin": "https://" + auditorAddr, "totp_key": keys["auditor/totp.key"],
		"web": auditorPages, "dblog_listen": logAddr, "dblog_fingerprint": logPin,
	})
	if err != nil {
		return nil, err
	}
	serverConfig, err := r.config("server/cms-server.json", map[string]any{
		"listen": mainAddr, "origin": "https://" + mainAddr, "database": in.main.url("cms_app", appPassword, "cms"),
		"tls_cert": mainCrt, "tls_key": mainKey, "root_certs": roots, "crl_dir": filepath.Dir(list),
		"totp_key": keys["server/totp.key"], "lock_key": keys["server/lock.key"], "storage": storage, "web": pages,
		"upload_folder": uploads, "auditor_url": "https://" + linkAddr, "auditor_fingerprint": auditorPin, "auditor_key": signingPub,
	})
	if err != nil {
		return nil, err
	}
	logConfig, err := r.config("dblog/dblog.json", map[string]any{
		"log_dir": in.main.logs(), "place": r.path("dblog", "place"), "auditor_url": "https://" + logAddr,
		"auditor_fingerprint": auditorPin, "tls_cert": logCrt, "tls_key": logKey,
	})
	if err != nil {
		return nil, err
	}
	for _, p := range []struct {
		program, command, config string
		addresses                []string
	}{
		{"cms-auditor", "serve", auditorConfig, []string{linkAddr, logAddr, auditorAddr, officersAddr}},
		{"cms-server", "serve", serverConfig, []string{mainAddr}},
		{"cms-server", "dblog", logConfig, nil},
	} {
		stop, err := r.keep(exec.Command(r.path("bin", p.program), p.command, "-config", p.config), syscall.SIGTERM)
		if err != nil {
			return nil, err
		}
		if p.program == "cms-auditor" {
			in.stopAuditor = stop
		}
		for _, address := range p.addresses {
			if err := listening(ctx, address); err != nil {
				return nil, err
			}
		}
	}
	return in, nil
}

func (r *running) config(name string, entries map[string]any) (string, error) {
	b, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return "", err
	}
	return r.write(name, b)
}

// serve runs the demo until it is told to stop.
func serve(ctx context.Context, dir, web, webAuditor string) (err error) {
	ctx, failed := context.WithCancelCause(ctx)
	defer failed(nil)
	// Descriptor 3 is the lock that start holds; every program of the demo gets it too.
	r := &running{dir: dir, lock: os.NewFile(3, lockName), failed: failed}
	if _, err := r.lock.Stat(); err != nil {
		return fmt.Errorf("serve is started by \"demo start\" only: %w", err)
	}
	if err := notAnInstallation("/"); err != nil {
		return err
	}
	if r.pgBin, err = postgresBin(); err != nil {
		return err
	}
	if os.Getuid() == 0 { // PostgreSQL does not run as root
		u, err := user.Lookup("postgres")
		if err != nil {
			return fmt.Errorf("run as root, the demo needs the account postgres; better, run it as an ordinary user: %w", err)
		}
		uid, err := strconv.ParseUint(u.Uid, 10, 32)
		if err != nil {
			return err
		}
		gid, err := strconv.ParseUint(u.Gid, 10, 32)
		if err != nil {
			return err
		}
		r.owner = &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
	}
	defer func() {
		if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
			err = errors.Join(err, cause)
		}
		err = errors.Join(err, r.stop())
	}()

	in, err := r.install(ctx, web, webAuditor)
	if err != nil {
		return err
	}
	slog.Info("demo: the servers run; making the officers and the cases")
	cases, err := in.seed(ctx)
	if err != nil {
		return fmt.Errorf("make the officers and the cases: %w", err)
	}
	if err := in.signingProgram(ctx, r, failed); err != nil {
		return err
	}
	out := info{Main: "https://" + mainAddr, Auditor: "https://" + auditorAddr, Desk: "http://" + deskAddr,
		Signer: "http://" + signerAddr, CA: in.caFile, Cases: cases}
	for _, o := range in.officers {
		out.Officers = append(out.Officers, o.info())
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	// Written whole and then renamed: start reads it as soon as it is there.
	part, err := r.write(infoName+".part", b)
	if err != nil {
		return err
	}
	if err := os.Rename(part, r.path(infoName)); err != nil {
		return err
	}
	slog.Info("demo: ready")
	<-ctx.Done()
	return nil
}
