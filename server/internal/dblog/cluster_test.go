package dblog_test

// A throwaway PostgreSQL that writes a real command log, set up as in section 5.2
// of the installation guide. The shared test server is never touched. It needs
// the binaries that tools/test-db.sh uses (PG_BIN, or PostgreSQL 16).
//
// Addresses, on one machine: the Unix socket is Server 1 itself ("[local]" in
// the log); TCP from 127.0.0.1 stands for the Auditor server and for the Super
// Admin's computer.

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type cluster struct {
	dir, data, logs string
	port            int
	running         bool
}

func pgBin(t testing.TB) string {
	t.Helper()
	if b := os.Getenv("PG_BIN"); b != "" {
		return b
	}
	if _, err := os.Stat("/usr/lib/postgresql/16/bin/initdb"); err == nil {
		return "/usr/lib/postgresql/16/bin"
	}
	p, err := exec.LookPath("initdb")
	if err != nil {
		t.Fatal("no PostgreSQL binaries: set PG_BIN (these tests start their own server)")
	}
	return filepath.Dir(p)
}

// asPG runs a PostgreSQL program, as the account postgres when the test is root.
func asPG(t testing.TB, name string, args ...string) error {
	t.Helper()
	cmd := exec.Command(filepath.Join(pgBin(t), name), args...)
	if os.Getuid() == 0 {
		cmd = exec.Command("runuser", append([]string{"-u", "postgres", "--", cmd.Path}, args...)...)
	}
	cmd.Dir = "/"
	cmd.Env = append(os.Environ(), "LC_ALL=C") // PostgreSQL on macOS does not start without a locale
	// No output pipe: the server started by pg_ctl would hold it open.
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, args, err)
	}
	return nil
}

func (c *cluster) start(t testing.TB, logging string) {
	t.Helper()
	opts := fmt.Sprintf("-c listen_addresses=127.0.0.1 -c port=%d -c unix_socket_directories=%s"+
		" -c unix_socket_permissions=0700 -c fsync=off%s", c.port, c.dir, logging)
	if err := asPG(t, "pg_ctl", "-D", c.data, "-l", filepath.Join(c.dir, "server.out"), "-w", "-o", opts, "start"); err != nil {
		out, _ := os.ReadFile(filepath.Join(c.dir, "server.out"))
		t.Fatalf("%v\n%s", err, out)
	}
	c.running = true
}

// stop writes out every log line: the log is complete afterwards.
func (c *cluster) stop(t testing.TB) {
	t.Helper()
	if !c.running {
		return
	}
	if err := asPG(t, "pg_ctl", "-D", c.data, "-m", "fast", "-w", "stop"); err != nil {
		t.Fatal(err)
	}
	c.running = false
}

// newCluster prepares the accounts and tables with the log off, then starts
// again with the log on, so that the log holds only what the test does.
func newCluster(t *testing.T) *cluster {
	t.Helper()
	dir, err := os.MkdirTemp("", "cmslog") // short: a socket path has a limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	c := &cluster{dir: dir, data: filepath.Join(dir, "data")}
	c.logs = filepath.Join(c.data, "log")
	if os.Getuid() == 0 {
		if err := exec.Command("chown", "postgres", dir).Run(); err != nil {
			t.Fatal(err)
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c.port = l.Addr().(*net.TCPAddr).Port
	l.Close()
	if err := asPG(t, "initdb", "-D", c.data, "-U", "postgres", "--auth=trust", "-E", "UTF8", "--locale=C"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.stop(t) })
	c.start(t, "")

	ctx := context.Background()
	c.run(t, c.socket("postgres", "postgres"), `CREATE DATABASE cms`)
	admin := c.open(t, c.socket("postgres", "cms"))
	if err := db.Bootstrap(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, admin, db.Migrations); err != nil {
		t.Fatal(err)
	}
	c.run(t, c.socket("postgres", "cms"),
		`CREATE ROLE cms_admin_asha LOGIN`, `GRANT pg_monitor TO cms_admin_asha`,
		`CREATE ROLE cms_admin_ravi LOGIN`, `CREATE ROLE mallory LOGIN`,
		`CREATE TABLE once_only (v text PRIMARY KEY)`, `GRANT SELECT, INSERT ON once_only TO cms_app`)
	admin.Close()
	c.stop(t)
	if err := os.RemoveAll(c.logs); err != nil {
		t.Fatal(err)
	}
	c.start(t, " -c logging_collector=on -c log_destination=csvlog -c log_connections=on"+
		" -c log_disconnections=on -c log_statement=all -c log_file_mode=0600"+
		" -c log_parameter_max_length=0 -c log_rotation_age=0 -c log_rotation_size=0")
	return c
}

// socket is a sign-in from Server 1 itself.
func (c *cluster) socket(user, database string) string {
	return fmt.Sprintf("postgres://%s@/%s?host=%s&port=%d&sslmode=disable", user, database, url.QueryEscape(c.dir), c.port)
}

// tcp is a sign-in from another machine (the Auditor server, the Super Admin's computer).
func (c *cluster) tcp(user, database string) string {
	return fmt.Sprintf("postgres://%s@127.0.0.1:%d/%s?sslmode=disable", user, c.port, database)
}

// byHand makes a connection send plain statements, as psql does.
func byHand(u string) string { return u + "&default_query_exec_mode=simple_protocol" }

// program names the program of a connection.
func program(u, name string) string { return u + "&application_name=" + url.QueryEscape(name) }

func (c *cluster) open(t testing.TB, u string) *sql.DB {
	t.Helper()
	conn, err := sql.Open("pgx", u)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// session runs the statements in one database session and returns their errors.
func (c *cluster) session(t testing.TB, u string, statements ...string) []error {
	t.Helper()
	conn := c.open(t, u)
	defer conn.Close()
	one, err := conn.Conn(context.Background())
	if err != nil {
		t.Fatalf("sign in %s: %v", u, err)
	}
	defer one.Close()
	errs := make([]error, len(statements))
	for i, s := range statements {
		_, errs[i] = one.ExecContext(context.Background(), s)
	}
	return errs
}

// run is session for statements that must succeed.
func (c *cluster) run(t testing.TB, u string, statements ...string) {
	t.Helper()
	for i, err := range c.session(t, u, statements...) {
		if err != nil {
			t.Fatalf("%s: %v", statements[i], err)
		}
	}
}

// refused is session for statements that PostgreSQL must refuse.
func (c *cluster) refused(t testing.TB, u string, statements ...string) {
	t.Helper()
	for i, err := range c.session(t, u, statements...) {
		if err == nil {
			t.Fatalf("%s succeeded, want refused", statements[i])
		}
	}
}

// logText is every csvlog file, oldest first.
func (c *cluster) logText(t testing.TB) string {
	t.Helper()
	names, err := fs.Glob(os.DirFS(c.logs), "*.csv")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	var all strings.Builder
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(c.logs, n))
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

var marks int

// flushed waits until everything done so far is in the log of a running server:
// a last command is run and looked for (the server writes its log on its own).
func (c *cluster) flushed(t testing.TB) {
	t.Helper()
	marks++
	mark := "flush-mark-" + strconv.Itoa(marks) + "-" + strconv.Itoa(c.port)
	c.run(t, c.socket("cms_app", "cms"), "SELECT '"+mark+"'")
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(c.logs); err == nil && strings.Contains(c.logText(t), mark) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the server did not write its log")
		}
	}
}
