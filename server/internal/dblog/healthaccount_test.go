package dblog_test

// The Super Admin's database account: health figures only (FR-ADM-03, SDS §2.7). The tests run on a cluster of
// their own (cluster_test.go), because they make accounts and run the installation commands.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	cms-server bootstrap -db <superuser URL of the system's database>
//	    As before, and also: makes the role cms_health (NOLOGIN, no memberships) and, in the database "postgres"
//	    of the same server, the function public.cms_health() that only cms_health may run. It takes pg_monitor
//	    away from every cms_admin_ account made by an earlier installation. Safe to run again.
//	A Super Admin's account:  CREATE ROLE cms_admin_<name> LOGIN; GRANT cms_health TO cms_admin_<name>
//	    It connects to "postgres", never to the system's database.
//	SELECT name, value FROM public.cms_health()
//	    value is a bigint. Exactly these names:
//	        database_bytes     size of the system's database
//	        connections        client sessions on the server
//	        connections_limit  max_connections
//	        uptime_seconds     since PostgreSQL started
//
// Why not pg_monitor, as SDS §2.7 says today: it includes pg_read_all_stats, with which the account reads the
// statements that every other session is running, and pg_read_all_settings and the lists of server files.
// FR-ADM-03 allows health figures only.

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// server builds cms-server, the program that installs and backs up.
func server(t *testing.T) (run func(args ...string) (int, string)) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "cms-server")
	if out, err := exec.Command("go", "build", "-o", bin, "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/cmd/cms-server").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return func(args ...string) (int, string) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
		if err == nil {
			return 0, string(out)
		}
		return 1, string(out)
	}
}

func column(t *testing.T, conn *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := conn.Query(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s sql.NullString
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s.String)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSuperAdminAccount_SeesHealthFiguresOnly_FR_ADM_03(t *testing.T) {
	c := newCluster(t)
	run := server(t)
	super := c.open(t, c.socket("postgres", "cms"))
	bootstrap := func() {
		t.Helper()
		if code, out := run("bootstrap", "-db", c.socket("postgres", "cms")); code != 0 {
			t.Fatalf("bootstrap: %s", out)
		}
	}
	bootstrap()
	// cms_admin_asha was made by the helper as the guide said until now: in pg_monitor. cms_admin_meera is made
	// as it is made from this release on.
	c.run(t, c.socket("postgres", "cms"), `CREATE ROLE cms_admin_meera LOGIN`)
	for _, err := range c.session(t, c.socket("postgres", "cms"), `GRANT cms_health TO cms_admin_meera`) {
		if err != nil {
			t.Errorf("grant the health role: %v", err)
		}
	}
	admin := c.open(t, c.tcp("cms_admin_meera", "postgres"))
	admins := []string{"cms_admin_meera", "cms_admin_asha"}

	figures := func(t *testing.T, conn interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	}) map[string]int64 {
		t.Helper()
		rows, err := conn.QueryContext(context.Background(), `SELECT name, value FROM public.cms_health()`)
		if err != nil {
			t.Fatalf("health figures: %v", err)
		}
		defer rows.Close()
		got := map[string]int64{}
		for rows.Next() {
			var name string
			var value int64
			if err := rows.Scan(&name, &value); err != nil {
				t.Fatal(err)
			}
			got[name] = value
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return got
	}
	truth := func(t *testing.T, query string) int64 {
		t.Helper()
		n, err := strconv.ParseInt(column(t, super, query)[0], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	checkFigures := func(t *testing.T, got map[string]int64) {
		t.Helper()
		var names []string
		for n := range got {
			names = append(names, n)
		}
		slices.Sort(names)
		if want := []string{"connections", "connections_limit", "database_bytes", "uptime_seconds"}; !slices.Equal(names, want) {
			t.Fatalf("figures %v, want %v and nothing else", names, want)
		}
		if size := truth(t, `SELECT pg_database_size('cms')`); got["database_bytes"] < size*9/10 || got["database_bytes"] > size*11/10 {
			t.Errorf("database_bytes = %d, the database has %d", got["database_bytes"], size)
		}
		if limit := truth(t, `SELECT current_setting('max_connections')`); got["connections_limit"] != limit {
			t.Errorf("connections_limit = %d, want %d", got["connections_limit"], limit)
		}
		if got["connections"] < 2 || got["connections"] > 50 {
			t.Errorf("connections = %d", got["connections"])
		}
		up := truth(t, `SELECT extract(epoch FROM now() - pg_postmaster_start_time())::bigint`)
		if d := got["uptime_seconds"] - up; d < -5 || d > 5 {
			t.Errorf("uptime_seconds = %d, the server is up %d", got["uptime_seconds"], up)
		}
	}

	// The superuser signs in first, so that two sessions are open when the figures are read.
	if err := super.Ping(); err != nil {
		t.Fatal(err)
	}
	t.Run("the figures are there and true", func(t *testing.T) { checkFigures(t, figures(t, admin)) })

	t.Run("an object of its own cannot stand in for a figure", func(t *testing.T) {
		conn, err := admin.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		// The function runs with its owner's rights: nothing of the caller's session may be read by it.
		for _, q := range []string{
			`CREATE TEMP VIEW pg_database AS SELECT 0::oid AS oid, 'cms'::name AS datname`,
			`CREATE TEMP VIEW pg_stat_activity AS SELECT 'client backend'::text AS backend_type FROM generate_series(1, 999)`,
			`CREATE TEMP VIEW pg_stat_database AS SELECT 'cms'::name AS datname, 999 AS numbackends`,
			`CREATE TEMP VIEW pg_settings AS SELECT 'max_connections'::text AS name, '999999'::text AS setting`,
		} {
			if _, err := conn.ExecContext(context.Background(), q); err != nil {
				t.Fatal(err)
			}
		}
		checkFigures(t, figures(t, conn))
	})

	t.Run("only that role runs the function", func(t *testing.T) {
		if n := column(t, c.open(t, c.socket("postgres", "postgres")), `SELECT count(*) FROM pg_proc WHERE proname = 'cms_health'`); n[0] != "1" {
			t.Fatalf("%s functions cms_health in the database postgres, want 1", n[0])
		}
		for _, who := range []string{"cms_app", "cms_backup", "cms_auditor_ro", "mallory"} {
			c.refused(t, c.socket(who, "postgres"), `SELECT * FROM public.cms_health()`)
		}
		if got := column(t, super, `SELECT rolcanlogin::text || rolsuper::text || rolinherit::text FROM pg_roles WHERE rolname = 'cms_health'`); len(got) != 1 || !strings.HasPrefix(got[0], "falsefalse") {
			t.Errorf("cms_health: %v, want a role nobody signs in as", got)
		}
		if got := column(t, super, `SELECT r.rolname FROM pg_auth_members a JOIN pg_roles r ON r.oid = a.roleid
			JOIN pg_roles m ON m.oid = a.member WHERE m.rolname = 'cms_health'`); len(got) != 0 {
			t.Errorf("cms_health holds %v", got)
		}
	})

	t.Run("no statement of another session", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		// What the server does, and what a person does by hand with a value written into the statement.
		busy := c.open(t, c.socket("cms_app", "cms"))
		go func() {
			defer close(done)
			_, _ = busy.ExecContext(ctx, `SELECT pg_sleep(60), 'Accused-Ravi-Kumar'`)
		}()
		defer func() { cancel(); <-done }()
		for deadline := time.Now().Add(20 * time.Second); column(t, super, `SELECT count(*) FROM pg_stat_activity
			WHERE usename = 'cms_app' AND query LIKE '%Accused-Ravi-Kumar%'`)[0] == "0"; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the statement does not run")
			}
		}
		for _, who := range admins {
			conn := c.open(t, c.tcp(who, "postgres"))
			for _, q := range []string{
				`SELECT query FROM pg_stat_activity`,
				`SELECT query FROM pg_stat_get_activity(NULL)`,
				`SELECT pg_stat_get_backend_activity(s) FROM pg_stat_get_backend_idset() s`,
			} {
				for _, text := range column(t, conn, q) {
					if strings.Contains(text, "Accused-Ravi-Kumar") {
						t.Errorf("%s reads another session's statement with %s", who, q)
					}
				}
			}
		}
	})

	t.Run("nothing else", func(t *testing.T) {
		for _, who := range admins {
			// Not the system's database: no table, view, function, statistic or large object of it.
			if err := c.open(t, c.tcp(who, "cms")).Ping(); err == nil {
				t.Errorf("%s connects to the system's database", who)
			}
			for _, role := range []string{"pg_monitor", "pg_read_all_stats", "pg_read_all_settings", "pg_stat_scan_tables",
				"pg_read_all_data", "pg_write_all_data", "pg_read_server_files", "pg_write_server_files",
				"pg_execute_server_program", "pg_signal_backend", "pg_checkpoint",
				"cms_owner", "cms_app", "cms_backup", "cms_auditor_ro", "cms_emergency"} {
				if got := column(t, super, `SELECT pg_has_role($1, $2::name, 'MEMBER')::text`, who, role); got[0] != "false" {
					t.Errorf("%s is a member of %s", who, role)
				}
			}
			u := c.tcp(who, "postgres")
			for _, q := range []string{
				`COPY (SELECT 1) TO PROGRAM 'cat'`,
				`COPY (SELECT 1) TO '/tmp/cms-admin-copy'`,
				`CREATE TEMP TABLE t (v text); COPY t FROM '/etc/passwd'`,
				`SELECT pg_read_file('postgresql.conf')`,
				`SELECT pg_read_binary_file('global/pg_control')`,
				`SELECT pg_ls_dir('.')`,
				`SELECT * FROM pg_ls_logdir()`, // the log holds every statement
				`SELECT * FROM pg_ls_waldir()`,
				`SELECT * FROM pg_ls_tmpdir()`,
				`SELECT pg_current_logfile()`,
				`SELECT rolpassword FROM pg_authid`,
				`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = 'cms_app'`,
				`CREATE EXTENSION dblink`,
				`SET ROLE cms_backup`,
			} {
				conn := c.open(t, byHand(u))
				if q == `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = 'cms_app'` {
					busy := c.open(t, c.socket("cms_app", "cms"))
					if err := busy.Ping(); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := conn.Exec(q); err == nil {
					t.Errorf("%s: %s was allowed", who, q)
				}
			}
		}
	})

	t.Run("it cannot make a backup", func(t *testing.T) {
		d := t.TempDir()
		key, pub, out := filepath.Join(d, "k"), filepath.Join(d, "k.pub"), t.TempDir()
		for _, args := range [][]string{{"genpkey", "-algorithm", "X25519", "-out", key}, {"pkey", "-in", key, "-pubout", "-out", pub}} {
			if b, err := exec.Command("openssl", args...).CombinedOutput(); err != nil {
				t.Fatalf("openssl: %v %s", err, b)
			}
		}
		for _, database := range []string{"cms", "postgres"} {
			config := filepath.Join(d, database+".json")
			body := `{"database":"` + c.tcp("cms_admin_meera", database) + `","public_key":"` + pub + `","dir":"` + out + `"}`
			if err := os.WriteFile(config, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			code, msg := run("backup", "-config", config)
			if code == 0 || strings.Contains(msg, "usage:") {
				t.Errorf("backup as the Super Admin's account on %s: want a refusal:\n%s", database, msg)
			}
			if es, err := os.ReadDir(out); err != nil || len(es) != 0 {
				t.Errorf("files %v %v", es, err)
			}
		}
	})

	t.Run("bootstrap again keeps the accounts", func(t *testing.T) {
		bootstrap()
		checkFigures(t, figures(t, admin))
	})
}
