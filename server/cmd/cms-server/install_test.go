package main_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// emptyDatabase is a database as installation guide §5.3 leaves it.
func emptyDatabase(t *testing.T) (string, *sql.DB) {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := "cms_test_" + hex.EncodeToString(b)
	adm, err := sql.Open("pgx", dbtest.AdminURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { adm.Close() })
	if _, err := adm.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := adm.Exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Errorf("drop %s: %v", name, err)
		}
	})
	u := dbtest.WithDatabase(t, dbtest.AdminURL(t), name)
	conn, err := sql.Open("pgx", u)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return u, conn
}

// rights lists every right of the system's accounts in this database.
func rights(t *testing.T, conn *sql.DB) string {
	t.Helper()
	rows, err := conn.Query(`
		SELECT 'role ' || rolname || concat_ws(',', '', rolcanlogin, rolsuper, rolcreaterole, rolcreatedb, rolreplication, rolbypassrls)
		  FROM pg_roles WHERE rolname IN ('cms_owner','cms_app','cms_auditor_ro','cms_backup','cms_emergency')
		UNION ALL SELECT 'member ' || m.rolname || ' of ' || r.rolname || concat_ws(',', '', a.inherit_option, a.set_option, a.admin_option)
		  FROM pg_auth_members a JOIN pg_roles r ON r.oid = a.roleid JOIN pg_roles m ON m.oid = a.member
		  WHERE m.rolname IN ('cms_owner','cms_app','cms_auditor_ro','cms_backup','cms_emergency')
		UNION ALL SELECT 'database ' || COALESCE(datacl::text, 'default') || ' ' || pg_get_userbyid(datdba)
		  FROM pg_database WHERE datname = current_database()
		UNION ALL SELECT 'schema ' || COALESCE(nspacl::text, 'default') FROM pg_namespace WHERE nspname = 'public'
		UNION ALL SELECT 'table ' || relname || ' ' || pg_get_userbyid(relowner) || ' ' || COALESCE(relacl::text, 'default')
		  FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind IN ('r', 'S')
		UNION ALL SELECT 'trigger ' || tgname || ' ' || tgenabled::text FROM pg_trigger WHERE NOT tgisinternal
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		all = append(all, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(all, "\n")
}

func ok(t *testing.T, args ...string) {
	t.Helper()
	if code, out := run(t, args...); code != 0 {
		t.Fatalf("cms-server %s: exit code %d:\n%s", args[0], code, out)
	}
}

// Installation guide §6.1: bootstrap and migrations are two commands run as the
// superuser; SDS §2.7: a later upgrade is run as the emergency account.
func TestInstall_CommandsInOrderAndNeverWeakenRights_FR_LED_03(t *testing.T) {
	s := newFiles(t)
	u, super := emptyDatabase(t)
	s.dbURL, s.super = u, super
	s.config["database"] = appURL(t, u, "cms_app")
	dbtest.LockServer(t) // accounts belong to the whole test server

	// Out of order, or as an account that may not: refused, nothing made.
	refused(t, s, "migrate", []string{"-db", u}, "migrat")
	if n := s.count(t, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`); n != 0 {
		t.Fatalf("%d tables made before bootstrap", n)
	}

	ok(t, "bootstrap", "-db", u)
	ok(t, "bootstrap", "-db", u) // safe to run again
	if n := s.count(t, `SELECT count(*) FROM pg_roles WHERE rolname = 'cms_owner' AND NOT rolcanlogin`); n != 1 {
		t.Fatal("cms_owner is missing or can sign in")
	}
	refused(t, s, "bootstrap", []string{"-db", appURL(t, u, "cms_app")}, "bootstrap")
	refused(t, s, "migrate", []string{"-db", appURL(t, u, "cms_app")}, "migrat")
	if n := s.count(t, `SELECT count(*) FROM schema_migrations`); n != 0 {
		t.Fatalf("cms_app applied %d migrations", n)
	}

	// The previous release, then the upgrade by the emergency account.
	if err := db.Migrate(context.Background(), super, allButLast(t)); err != nil {
		t.Fatal(err)
	}
	ok(t, "migrate", "-db", appURL(t, u, "cms_emergency"))
	ok(t, "migrate", "-db", u) // nothing left to do
	names, err := fs.Glob(db.Migrations, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if n := s.count(t, `SELECT count(*) FROM schema_migrations`); n != len(names) {
		t.Fatalf("%d migrations recorded, want %d", n, len(names))
	}

	want := rights(t, super)
	ok(t, "bootstrap", "-db", u)
	ok(t, "migrate", "-db", u)
	ok(t, "check", "-config", s.write(t))
	s.app = dbtest.As(t, u, "cms_app")
	s.appendBlock(t)
	p := s.start(t)
	p.signal(t)
	p.wantStopped(t, 20*time.Second)
	if got := rights(t, super); got != want {
		t.Fatalf("the rights changed:\n--- before\n%s\n--- after\n%s", want, got)
	}
	for _, q := range []string{`UPDATE ledger_blocks SET n = n`, `DELETE FROM ledger_blocks`, `DELETE FROM receipts`} {
		if _, err := s.app.Exec(q); err == nil {
			t.Fatalf("cms_app may run %q", q)
		}
	}
}
