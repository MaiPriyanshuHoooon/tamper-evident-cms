// Command cms-server is the main server: the web pages, the API, the block feed
// to the Auditor server, and the commands that prepare its database.
//
//	cms-server bootstrap -db <superuser database URL>
//	cms-server migrate -db <database URL>
//	cms-server check -config <file>
//	cms-server serve -config <file>
//	cms-server dblog -config <file>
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
  cms-server dblog -config <file>   send the database's command log to the Auditor, as its own service`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second signal ends the program at once.
	context.AfterFunc(ctx, stop)
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cms-server:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	command := args[0]
	name, what := "db", "database URL; give the password in PGPASSWORD or .pgpass"
	switch command {
	case "bootstrap", "migrate":
	case "check", "serve", "dblog":
		name, what = "config", "configuration file (JSON)"
	default:
		return errors.New(usage)
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	value := flags.String(name, "", what)
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *value == "" || flags.NArg() > 0 {
		return fmt.Errorf("%s: give -%s and nothing else\n%s", command, name, usage)
	}
	switch command {
	case "bootstrap":
		return onDatabase(*value, func(conn *sql.DB) error { return db.Bootstrap(ctx, conn) })
	case "migrate":
		return onDatabase(*value, func(conn *sql.DB) error {
			if err := db.Migrate(ctx, conn, db.Migrations); err != nil {
				return fmt.Errorf("migrate (has bootstrap been run, and is this account allowed?): %w", err)
			}
			return nil
		})
	}
	if command == "dblog" {
		return forwardLog(ctx, *value)
	}
	s, err := load(ctx, *value)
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

// openDatabase reads the address of a database. Its hide removes the password
// from an error of the driver before the error is shown.
func openDatabase(url string) (conn *sql.DB, hide func(error) error, err error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		// The driver's message can repeat the address, so it is not shown.
		return nil, nil, errors.New("the database address cannot be read")
	}
	hide = func(err error) error {
		if err == nil || cfg.Password == "" || !strings.Contains(err.Error(), cfg.Password) {
			return err
		}
		return errors.New(strings.ReplaceAll(err.Error(), cfg.Password, "(password)"))
	}
	return stdlib.OpenDB(*cfg), hide, nil
}

// onDatabase runs one installation command on the database at url.
func onDatabase(url string, f func(*sql.DB) error) (err error) {
	conn, hide, err := openDatabase(url)
	if err != nil {
		return err
	}
	defer func() { err = hide(errors.Join(err, conn.Close())) }()
	return f(conn)
}
