package dblog_test

// What is expected and what is alerted (SDS §6), on a real PostgreSQL log.

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

// The running server, the backup job and the Auditor's own reading raise nothing.
func TestLiveAlert_NormalRunningIsQuiet_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := newSite(t, c.logs)

	app := c.open(t, c.socket("cms_app", "cms"))
	ctx := context.Background()
	if err := app.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err := app.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`SELECT pg_advisory_xact_lock(1)`,
		`SELECT count(*) FROM ledger_blocks`,
		`INSERT INTO once_only VALUES ('a')`,
		`SET LOCAL statement_timeout = '30s'`,
		// Words that look like commands, inside a value or a comment.
		`SELECT 'DROP TABLE cases; SET ROLE cms_owner; COPY users TO stdout' /* TRUNCATE ledger_blocks */`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// An ordinary error of the running server is not an alert.
	if _, err := app.ExecContext(ctx, `INSERT INTO once_only VALUES ($1)`, "a"); err == nil {
		t.Fatal("the second insert succeeded")
	}
	app.Close()

	ro := c.open(t, c.tcp("cms_auditor_ro", "cms"))
	rtx, err := ro.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`SELECT count(*) FROM public.ledger_blocks`, `SELECT count(*) FROM public.cases`} {
		if _, err := rtx.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := rtx.Commit(); err != nil {
		t.Fatal(err)
	}
	ro.Close()

	// What pg_dump does under the backup account.
	c.run(t, byHand(program(c.socket("cms_backup", "cms"), "pg_dump")),
		`BEGIN`, `SET statement_timeout = 0`, `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY`,
		`LOCK TABLE public.cases IN ACCESS SHARE MODE`, `COPY public.cases TO stdout`, `COMMIT`)

	c.stop(t) // the server's own start and stop lines have no account
	s.forward()
	s.quiet()
	if n := s.notices(); len(n) != 0 {
		t.Errorf("notices = %+v, want none", n)
	}
	// Quiet because the lines were judged, not because none arrived.
	var accounts int
	if err := s.admin.QueryRow(`SELECT count(DISTINCT account) FROM db_log
		WHERE account IN ('cms_app', 'cms_auditor_ro', 'cms_backup')`).Scan(&accounts); err != nil || accounts != 3 {
		t.Fatalf("db_log holds lines of %d service accounts (%v), want 3", accounts, err)
	}
}

// Each sign-in or command that is not a service account's raises one alert.
func TestLiveAlert_NotAServiceAccount_FR_ALR_02(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		account, address, command string
		do                        func(t *testing.T, c *cluster)
	}{
		"a manual UPDATE as postgres": {"postgres", "[local]", "UPDATE cases SET offence", func(t *testing.T, c *cluster) {
			c.run(t, byHand(c.socket("postgres", "cms")), `UPDATE cases SET offence = 'x' WHERE case_ref = '1/2026'`)
		}},
		// docs/08-reviews/M0-foundation.md finding 1.
		"signing in as cms_emergency": {"cms_emergency", "[local]", "", func(t *testing.T, c *cluster) {
			c.session(t, c.socket("cms_emergency", "cms"))
		}},
		"an account nobody knows": {"mallory", "[local]", "SELECT", func(t *testing.T, c *cluster) {
			c.run(t, c.socket("mallory", "postgres"), `SELECT 1`)
		}},
		"a refused sign-in": {"ghost", "127.0.0.1", "", func(t *testing.T, c *cluster) {
			if err := c.open(t, c.tcp("ghost", "cms")).Ping(); err == nil {
				t.Fatal("an unknown account signed in")
			}
		}},
		"a role name made to look like a service account": {"cms_app ", "[local]", "SELECT", func(t *testing.T, c *cluster) {
			c.stop(t)
			c.start(t, "")
			c.run(t, c.socket("postgres", "postgres"), `CREATE ROLE "cms_app " LOGIN`)
			c.stop(t)
			c.start(t, " -c logging_collector=on -c log_destination=csvlog -c log_connections=on -c log_statement=all")
			c.run(t, c.socket("cms_app%20", "postgres"), `SELECT 1`)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCluster(t)
			s := newSite(t, c.logs)
			tc.do(t, c)
			c.stop(t)
			s.forward()
			got := s.oneAlert(tc.account, tc.address)
			if !strings.Contains(commands(got.Lines), tc.command) {
				t.Errorf("commands = %q, want %q", commands(got.Lines), tc.command)
			}
			if d := got.Time.Sub(s.clk.Now()).Abs(); d.Seconds() > 1 {
				t.Errorf("alert time = %s, want the Auditor's clock %s", got.Time, s.clk.Now())
			}
		})
	}
}

// The emergency account acting as owner: one alert for the session, with what it did.
func TestLiveAlert_OneAlertForOneSession_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := newSite(t, c.logs)
	conn := c.open(t, byHand(c.socket("cms_emergency", "cms")))
	one, err := conn.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	do := func(q string) {
		t.Helper()
		if _, err := one.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	do(`SET ROLE cms_owner`)
	do(`ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only`)
	c.flushed(t)
	s.forward()
	first := s.oneAlert("cms_emergency", "[local]")

	// Later lines of the same session, after restarts of both sides.
	do(`UPDATE ledger_blocks SET n = n`)
	do(`ALTER TABLE ledger_blocks ENABLE TRIGGER ledger_blocks_add_only`)
	one.Close()
	conn.Close()
	c.stop(t)
	s.restartAuditor()
	s.forward()
	a := s.oneAlert("cms_emergency", "[local]")
	if a.No != first.No {
		t.Errorf("alert number %d, want the first alert %d", a.No, first.No)
	}
	for _, want := range []string{"SET ROLE cms_owner", "DISABLE TRIGGER", "UPDATE ledger_blocks", "ENABLE TRIGGER"} {
		if !strings.Contains(commands(a.Lines), want) {
			t.Errorf("the alert does not hold %q: %q", want, commands(a.Lines))
		}
	}
}

// A service account is expected only from its own place (SDS §6), and only for
// what its program does. Each case is one session and must give one alert.
func TestLiveAlert_ServiceAccountOutOfPlace_FR_ALR_02(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		account, address string
		do               func(t *testing.T, c *cluster)
	}{
		"cms_app from another machine": {"cms_app", "127.0.0.1", func(t *testing.T, c *cluster) {
			c.run(t, c.tcp("cms_app", "cms"), `SELECT 1`)
		}},
		"cms_backup from another machine": {"cms_backup", "127.0.0.1", func(t *testing.T, c *cluster) {
			c.run(t, c.tcp("cms_backup", "cms"), `SELECT 1`)
		}},
		"cms_auditor_ro on Server 1": {"cms_auditor_ro", "[local]", func(t *testing.T, c *cluster) {
			c.run(t, c.socket("cms_auditor_ro", "cms"), `SELECT 1`)
		}},
		// The next ones go beyond SDS §6: see "to confirm" in the report.
		"a read by hand with psql as cms_app": {"cms_app", "[local]", func(t *testing.T, c *cluster) {
			c.run(t, byHand(program(c.socket("cms_app", "cms"), "psql")), `SELECT * FROM ledger_blocks`)
		}},
		"psql as cms_auditor_ro": {"cms_auditor_ro", "127.0.0.1", func(t *testing.T, c *cluster) {
			c.run(t, byHand(program(c.tcp("cms_auditor_ro", "cms"), "psql")), `SELECT * FROM ledger_blocks`)
		}},
		"DDL as cms_app": {"cms_app", "[local]", func(t *testing.T, c *cluster) {
			c.refused(t, c.socket("cms_app", "cms"), `ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only`)
		}},
		"DDL behind a comment": {"cms_app", "[local]", func(t *testing.T, c *cluster) {
			c.session(t, byHand(c.socket("cms_app", "cms")), "-- ping\n /* a */ CREATE TEMP TABLE x (v int)")
		}},
		"SET ROLE as cms_app": {"cms_app", "[local]", func(t *testing.T, c *cluster) {
			c.refused(t, c.socket("cms_app", "cms"), `SET ROLE cms_owner`)
		}},
		"COPY as cms_app": {"cms_app", "[local]", func(t *testing.T, c *cluster) {
			c.run(t, byHand(c.socket("cms_app", "cms")), `COPY public.users TO stdout`)
		}},
		"COPY as cms_auditor_ro": {"cms_auditor_ro", "127.0.0.1", func(t *testing.T, c *cluster) {
			c.run(t, byHand(c.tcp("cms_auditor_ro", "cms")), `COPY public.users TO stdout`)
		}},
		"a command refused for lack of right": {"cms_app", "[local]", func(t *testing.T, c *cluster) {
			c.refused(t, c.socket("cms_app", "cms"), `DELETE FROM ledger_blocks`)
		}},
		"a write by the read-only account": {"cms_auditor_ro", "127.0.0.1", func(t *testing.T, c *cluster) {
			c.refused(t, c.tcp("cms_auditor_ro", "cms"), `UPDATE cases SET offence = 'x'`)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCluster(t)
			s := newSite(t, c.logs)
			tc.do(t, c)
			c.stop(t)
			s.forward()
			s.oneAlert(tc.account, tc.address)
		})
	}
}

// FR-ALR-02: a Super Admin's sign-in and health queries are notices; anything
// refused, from elsewhere, or from an account not named at installation alerts.
func TestLiveAlert_SuperAdmin_FR_ALR_02(t *testing.T) {
	t.Parallel()
	t.Run("sign-in and health query", func(t *testing.T) {
		t.Parallel()
		c := newCluster(t)
		s := newSite(t, c.logs)
		c.run(t, c.tcp("cms_admin_asha", "postgres"), `SELECT datname, pg_database_size(datname) FROM pg_stat_database WHERE datname = 'cms'`)
		c.stop(t)
		s.forward()
		s.quiet()
		n := s.notices()
		if len(n) == 0 || n[0].Account != "cms_admin_asha" || !strings.Contains(commands(n), "pg_stat_database") {
			t.Fatalf("notices = %+v, want the sign-in and the query of cms_admin_asha", n)
		}
	})
	for name, tc := range map[string]struct {
		account string
		do      func(t *testing.T, c *cluster)
	}{
		"a refused command": {"cms_admin_asha", func(t *testing.T, c *cluster) {
			c.refused(t, c.tcp("cms_admin_asha", "postgres"), `SELECT rolpassword FROM pg_authid`)
		}},
		"from another place": {"cms_admin_asha", func(t *testing.T, c *cluster) {
			c.run(t, c.socket("cms_admin_asha", "postgres"), `SELECT 1`)
		}},
		"an account not named at installation": {"cms_admin_ravi", func(t *testing.T, c *cluster) {
			c.run(t, c.tcp("cms_admin_ravi", "postgres"), `SELECT 1`)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCluster(t)
			s := newSite(t, c.logs)
			tc.do(t, c)
			c.stop(t)
			s.forward()
			got := s.commandAlerts()
			if len(got) != 1 || len(got[0].Lines) == 0 || got[0].Lines[0].Account != tc.account {
				t.Fatalf("command alerts = %+v, want one for %s", got, tc.account)
			}
		})
	}
}
