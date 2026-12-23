// Command cms-server is the main server: the web pages, the API, the block feed
// to the Auditor server, and the commands that prepare its database.
//
//	cms-server bootstrap -db <superuser database URL>
//	cms-server migrate -db <database URL>
//	cms-server check -config <file>
//	cms-server serve -config <file>
//	cms-server dblog -config <file>
//	cms-server backup -config <file>
//	cms-server backup-open -key <private key> -in <backup> -out <dump>
//	cms-server filecopy -config <file>
//	cms-server filerestore -config <file> -sha256 <fingerprint>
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

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const usage = `usage:
  cms-server bootstrap -db <URL>    make the database accounts and rights (as the PostgreSQL superuser)
  cms-server migrate -db <URL>      make or update the tables (superuser at installation, cms_emergency later)
  cms-server check -config <file>   check everything serve checks; do not listen or write
  cms-server serve -config <file>   run the server
  cms-server dblog -config <file>   send the database's command log to the Auditor, as its own service
  cms-server backup -config <file>  make one encrypted backup of the database
  cms-server backup-open -key <file> -in <backup> -out <dump>
                                    open a backup with the private key, for pg_restore
  cms-server filecopy -config <file>
                                    copy the evidence files to the second store
  cms-server filerestore -config <file> -sha256 <fingerprint>
                                    put one missing file back from the second store`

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
	"backup": {"config"}, "backup-open": {"key", "in", "out"},
	"filecopy": {"config"}, "filerestore": {"config", "sha256"},
}

var flagHelp = map[string]string{
	"db":     "database URL; give the password in PGPASSWORD or .pgpass",
	"config": "configuration file (JSON)",
	"key":    "private key of the backups (PEM)",
	"in":     "the backup file",
	"out":    "the dump to write; it must not exist",
	"sha256": "fingerprint of the file, 64 hexadecimal characters",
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
	case "backup":
		return makeBackup(ctx, *values["config"])
	case "backup-open":
		return openBackup(*values["key"], *values["in"], *values["out"])
	case "filecopy":
		return copyFiles(ctx, *values["config"])
	case "filerestore":
		return restoreFile(ctx, *values["config"], *values["sha256"])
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

// openDatabase reads the address of a database. Its hide removes the password
// from an error of the driver before the error is shown.
func openDatabase(url string) (conn *sql.DB, hide func(error) error, err error) {
	return openDatabaseNamed(url, "")
}

// openDatabaseNamed is openDatabase on another database of the same server, when name is not empty.
func openDatabaseNamed(url, name string) (conn *sql.DB, hide func(error) error, err error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		// The driver's message can repeat the address, so it is not shown.
		return nil, nil, errors.New("the database address cannot be read")
	}
	if name != "" {
		cfg.Database = name
	}
	hide = func(err error) error {
		if err == nil || cfg.Password == "" || !strings.Contains(err.Error(), cfg.Password) {
			return err
		}
		return errors.New(strings.ReplaceAll(err.Error(), cfg.Password, "(password)"))
	}
	return stdlib.OpenDB(*cfg), hide, nil
}

// onDatabase runs one installation command on the database at url, or on the one named.
func onDatabase(url, name string, f func(*sql.DB) error) (err error) {
	conn, hide, err := openDatabaseNamed(url, name)
	if err != nil {
		return err
	}
	defer func() { err = hide(errors.Join(err, conn.Close())) }()
	return f(conn)
}
