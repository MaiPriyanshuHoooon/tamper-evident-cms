// Command cms-server is the main server: the web pages, the API, the block feed
// to the Auditor server, and the commands that prepare its database.
//
//	cms-server bootstrap -db <superuser database URL>
//	cms-server migrate -db <database URL>
//	cms-server check -config <file>
//	cms-server serve -config <file>
//	cms-server dblog -config <file>
//	cms-server gatewaylog -config <file>
//	cms-server gateway-check -open <addresses> -refused <addresses>
//	cms-server backup -config <file>
//	cms-server backup-open -key <private key> -in <backup> -out <dump>
//	cms-server restore-drill -config <file> -key <private key> -in <backup> -report <file>
//	cms-server filecopy -config <file>
//	cms-server filerestore -config <file> -sha256 <fingerprint>
//	cms-server erase -config <file>
//	cms-server put-back -config <file> -in <file>
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

const usage = `usage:
  cms-server bootstrap -db <URL>    make the database accounts and rights (as the PostgreSQL superuser)
  cms-server migrate -db <URL>      make or update the tables (superuser at installation, cms_emergency later)
  cms-server check -config <file>   check everything serve checks; do not listen or write
  cms-server serve -config <file>   run the server
  cms-server dblog -config <file>   send the database's command log to the Auditor, as its own service
  cms-server gatewaylog -config <file>
                                    on the gateway: send the session recordings to the Auditor, as its own service
  cms-server gateway-check -open <host:port,...> -refused <host:port,...>
                                    on an administrator's computer: fail when a direct way in is open
  cms-server backup -config <file>  make one encrypted backup of the database
  cms-server backup-open -key <file> -in <backup> -out <dump>
                                    open a backup with the private key, for pg_restore
  cms-server restore-drill -config <file> -key <file> -in <backup> -report <file> [-sha256 <of the backup>]
                                    restore a backup into an empty database, check it and write the report
  cms-server filecopy -config <file>
                                    copy the evidence files to the second store
  cms-server filerestore -config <file> -sha256 <fingerprint>
                                    put one missing file back from the second store
  cms-server erase -config <file>   remove the files of the cases whose erasure was ordered, from both stores
  cms-server put-back -config <file> -in <file>
                                    after a restore: add the records that the backup did not have, from the file of
                                    cms-auditor copy-out; cms-server must be stopped`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second signal ends the program at once.
	context.AfterFunc(ctx, stop)
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cms-server:", err)
		os.Exit(1)
	}
}

// flagsOf gives the flags of each command; every one of them is required.
var flagsOf = map[string][]string{
	"bootstrap": {"db"}, "migrate": {"db"},
	"check": {"config"}, "serve": {"config"}, "dblog": {"config"},
	"gatewaylog": {"config"}, "gateway-check": {"open", "refused"},
	"backup": {"config"}, "backup-open": {"key", "in", "out"}, "restore-drill": {"config", "key", "in", "report"},
	"filecopy": {"config"}, "filerestore": {"config", "sha256"}, "erase": {"config"},
	"put-back": {"config", "in"},
}

var flagHelp = map[string]string{
	"db":      "database URL; give the password in PGPASSWORD or .pgpass",
	"config":  "configuration file (JSON)",
	"open":    "addresses that must answer, host:port separated by commas",
	"refused": "addresses that must not answer, host:port separated by commas",
	"key":     "private key of the backups (PEM)",
	"in":      "the file to read: the backup, or for put-back the Auditor's copy",
	"out":     "the dump to write; it must not exist",
	"report":  "the report to write; it must not exist",
	"sha256":  "fingerprint of the file, 64 hexadecimal characters",
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || flagsOf[args[0]] == nil {
		return errors.New(usage)
	}
	command := args[0]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	values := map[string]*string{}
	for _, name := range flagsOf[command] {
		values[name] = flags.String(name, "", flagHelp[name])
	}
	// The one flag that may be left out.
	var expected string
	if command == "restore-drill" {
		flags.StringVar(&expected, "sha256", "", "SHA-256 of the backup, as the Auditor's audit log holds it")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	for _, name := range flagsOf[command] {
		if *values[name] == "" || flags.NArg() > 0 {
			return fmt.Errorf("%s: give -%s and nothing else\n%s", command, strings.Join(flagsOf[command], ", -"), usage)
		}
	}
	switch command {
	case "bootstrap":
		return bootstrap(ctx, *values["db"])
	case "migrate":
		return onDatabase(*values["db"], "", func(conn *sql.DB) error {
			if err := db.Migrate(ctx, conn, db.Migrations); err != nil {
				return fmt.Errorf("migrate (has bootstrap been run, and is this account allowed?): %w", err)
			}
			return nil
		})
	case "dblog":
		return forwardLog(ctx, *values["config"])
	case "gatewaylog":
		return forwardRecordings(ctx, *values["config"])
	case "gateway-check":
		return gatewayCheck(ctx, *values["open"], *values["refused"])
	case "backup":
		return recorded("backup", func(r *backup.Record) error { return makeBackup(ctx, *values["config"], r) })
	case "backup-open":
		return openBackup(*values["key"], *values["in"], *values["out"])
	case "restore-drill":
		return restoreDrill(ctx, *values["config"], *values["key"], *values["in"], *values["report"], expected)
	case "filecopy":
		return recorded("filecopy", func(*backup.Record) error { return copyFiles(ctx, *values["config"]) })
	case "filerestore":
		return restoreFile(ctx, *values["config"], *values["sha256"])
	case "erase":
		return eraseFiles(ctx, *values["config"])
	case "put-back":
		return putBack(ctx, *values["config"], *values["in"])
	}
	s, err := load(ctx, *values["config"])
	if err != nil {
		return err
	}
	defer s.close()
	if command == "check" {
		fmt.Println("cms-server: the configuration and the installation are in order")
		return nil
	}
	return s.serve(ctx)
}

// recorded runs a nightly job and records how it ended, for the page Backups. systemd names the folder of the
// record (StateDirectory of the unit); a run by hand has none and records nothing. A record that cannot be written
// fails the run, so that the unit says so.
func recorded(job string, run func(*backup.Record) error) error {
	var r backup.Record
	err := run(&r)
	dir := os.Getenv("STATE_DIRECTORY")
	if dir == "" {
		return err
	}
	r.Ended, r.OK = time.Now().UTC().Truncate(time.Second), err == nil
	if werr := backup.WriteRecord(dir, job, r); werr != nil {
		return errors.Join(err, fmt.Errorf("the record of the run could not be written: %w", werr))
	}
	return err
}

// bootstrap prepares the system's database, and then the health figures in the database "postgres" of the same
// server.
func bootstrap(ctx context.Context, url string) error {
	var system string
	err := onDatabase(url, "", func(conn *sql.DB) error {
		if err := db.Bootstrap(ctx, conn); err != nil {
			return err
		}
		return conn.QueryRowContext(ctx, `SELECT current_database()`).Scan(&system)
	})
	if err != nil {
		return err
	}
	return onDatabase(url, "postgres", func(conn *sql.DB) error { return db.BootstrapHealth(ctx, conn, system) })
}

// openDatabase is db.Open on the database that the address names.
func openDatabase(url string) (*sql.DB, func(error) error, error) { return db.Open(url, "") }

// onDatabase runs one installation command on the database at url, or on the one named.
func onDatabase(url, name string, f func(*sql.DB) error) (err error) {
	conn, hide, err := db.Open(url, name)
	if err != nil {
		return err
	}
	defer func() { err = hide(errors.Join(err, conn.Close())) }()
	return f(conn)
}
