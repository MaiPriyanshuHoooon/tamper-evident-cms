package db_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// The add-only tables of the main database (SDS §2.2): the master copy.
var addOnly = []string{"ledger_blocks", "receipts", "revocation_lists", "schema_migrations"}

// migrated returns a database with every real migration applied and one row in
// each add-only table, plus its URL.
func migrated(t *testing.T) (string, *sql.DB) {
	t.Helper()
	u, conn := dbtest.New(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, conn, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	code := strings.Repeat("a", 64)
	for _, q := range []string{
		`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`,
		`INSERT INTO receipts (n, alg, code, received_at, sig) VALUES (1, 'SHA-256', decode('` + code + `', 'hex'), '2026-12-15T00:00:00Z', '\x00')`,
		`INSERT INTO revocation_lists (sha256, alg, issuer, issued_on, body) VALUES (decode('` + code + `', 'hex'), 'SHA-256', 'CA', '2026-12-15T00:00:00Z', '\x00')`,
	} {
		if _, err := app.Exec(q); err != nil {
			t.Fatalf("cms_app insert: %v\n%s", err, q)
		}
	}
	return u, conn
}

func changes(table string) []string {
	table = "public." + table // named in full, so an account without the schema is refused, not lost
	qs := []string{
		"UPDATE " + table + " SET alg = 'SHA-256'",
		"DELETE FROM " + table,
		"TRUNCATE " + table + " CASCADE",
	}
	if table != "public.ledger_blocks" { // receipts refers to ledger_blocks, so it can only be truncated with CASCADE
		qs = append(qs, "TRUNCATE "+table)
	}
	return qs
}

// refused tries every change on every add-only table as one account and expects
// each to be refused for lack of rights (SQLSTATE 42501). For an account that
// holds the table's rights (owner, superuser), the refusal must come from that
// table's own add-only trigger, not from a foreign key or another table.
func refused(t *testing.T, who string, conn *sql.DB, setRole string, byTrigger bool, super *sql.DB) {
	t.Helper()
	ctx := context.Background()
	before := rowCounts(t, super)
	for _, table := range addOnly {
		for _, q := range changes(table) {
			c, err := conn.Conn(ctx)
			if err != nil {
				t.Fatalf("%s: connect: %v", who, err)
			}
			if setRole != "" {
				if _, err := c.ExecContext(ctx, "SET ROLE "+setRole); err != nil {
					t.Fatalf("%s: SET ROLE %s: %v", who, setRole, err)
				}
			}
			_, err = c.ExecContext(ctx, q)
			c.Raw(func(any) error { return driver.ErrBadConn }) // never reuse a session that changed role
			c.Close()
			var pgErr *pgconn.PgError
			switch {
			case err == nil:
				t.Errorf("%s: %q succeeded; add-only tables must refuse it (FR-LED-03)", who, q)
			case !errors.As(err, &pgErr) || pgErr.Code != "42501":
				t.Errorf("%s: %q refused for the wrong reason: %v (want SQLSTATE 42501)", who, q, err)
			case byTrigger && !strings.Contains(pgErr.Message, "table "+table+" is add-only"):
				t.Errorf("%s: %q not refused by %s's own trigger: %v", who, q, table, err)
			}
		}
	}
	if after := rowCounts(t, super); !maps.Equal(before, after) {
		t.Errorf("%s: row counts changed from %v to %v", who, before, after)
	}
}

func rowCounts(t *testing.T, super *sql.DB) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for _, table := range addOnly {
		var n int
		if err := super.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n == 0 {
			t.Fatalf("%s is empty: the test needs a row to try to change", table)
		}
		counts[table] = n
	}
	return counts
}

// adminAccount makes a stand-in for a Super Admin's database account: a plain
// login role in pg_monitor. Its real creation comes with user administration (M7).
func adminAccount(t *testing.T, super *sql.DB) string {
	t.Helper()
	const name = "cms_admin_test"
	if _, err := super.Exec(`DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_admin_test') THEN
			CREATE ROLE cms_admin_test LOGIN IN ROLE pg_monitor;
		END IF; END $$`); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestAddOnly_ChangesRefusedForEveryAccount_FR_LED_03(t *testing.T) {
	u, super := migrated(t)

	// A Super Admin's database account: health figures only (SDS §2.7). No right
	// may reach it through PUBLIC.
	admin := adminAccount(t, super)

	// It may not even connect to the system's database: health figures are read
	// from the server-wide views through the "postgres" database.
	if err := dbtest.As(t, u, admin).Ping(); err == nil {
		t.Error("cms_admin_test connected to the system's database; admin accounts get no right on it (FR-ADM-03)")
	}
	for _, who := range []string{"cms_app", "cms_auditor_ro", "cms_backup", "cms_emergency"} {
		refused(t, who, dbtest.As(t, u, who), "", false, super)
	}
	// The emergency account may act as the owner; the trigger still refuses.
	refused(t, "cms_emergency as cms_owner", dbtest.As(t, u, "cms_emergency"), "cms_owner", true, super)
	// Even the database superuser (which no one may sign in as, SDS §2.7) is refused by the trigger.
	refused(t, "superuser", super, "", true, super)
}

func TestAddOnly_AppMayReadAndInsertOnly_FR_LED_03(t *testing.T) {
	u, super := migrated(t)
	rights := map[string]string{"cms_app": "INSERT,SELECT", "cms_auditor_ro": "SELECT", "cms_backup": "SELECT"}
	for _, table := range addOnly {
		for who, want := range rights {
			if table == "schema_migrations" && who == "cms_app" {
				want = "SELECT"
			}
			var got string
			err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
				FROM information_schema.role_table_grants WHERE table_name = $1 AND grantee = $2`, table, who).Scan(&got)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("%s on %s: rights %q, want %q", who, table, got, want)
			}
		}
		var public int
		if err := super.QueryRow(`SELECT count(*) FROM information_schema.role_table_grants WHERE table_name = $1 AND grantee = 'PUBLIC'`, table).Scan(&public); err != nil {
			t.Fatal(err)
		}
		if public != 0 {
			t.Errorf("%s: PUBLIC holds %d rights, want none", table, public)
		}
	}
	// The Super Admin's account cannot even read the ledger.
	var n int
	if err := dbtest.As(t, u, adminAccount(t, super)).QueryRow("SELECT count(*) FROM ledger_blocks").Scan(&n); err == nil {
		t.Error("cms_admin_test could read ledger_blocks; admin accounts get no case or ledger rights (FR-ADM-03)")
	}
}

func TestOwner_NobodySignsInAsTableOwner_FR_LED_03(t *testing.T) {
	u, super := migrated(t)

	for _, table := range append(addOnly, "pg_namespace:public") {
		var owner string
		var err error
		if table == "pg_namespace:public" {
			err = super.QueryRow(`SELECT nspowner::regrole::text FROM pg_namespace WHERE nspname = 'public'`).Scan(&owner)
		} else {
			err = super.QueryRow(`SELECT tableowner FROM pg_tables WHERE schemaname = 'public' AND tablename = $1`, table).Scan(&owner)
		}
		if err != nil {
			t.Fatal(err)
		}
		if owner != "cms_owner" {
			t.Errorf("%s is owned by %q, want cms_owner", table, owner)
		}
	}

	var canLogin bool
	if err := super.QueryRow(`SELECT rolcanlogin FROM pg_roles WHERE rolname = 'cms_owner'`).Scan(&canLogin); err != nil {
		t.Fatal(err)
	}
	if canLogin {
		t.Error("cms_owner can log in; it must be NOLOGIN")
	}
	owner := dbtest.As(t, u, "cms_owner")
	if err := owner.Ping(); err == nil {
		t.Error("signed in as cms_owner; no one may sign in as the table owner")
	}

	// Only the emergency account may act as the owner, and only by an explicit SET ROLE.
	rows, err := super.Query(`SELECT m.rolname, a.inherit_option
		FROM pg_auth_members a JOIN pg_roles r ON r.oid = a.roleid JOIN pg_roles m ON m.oid = a.member
		WHERE r.rolname = 'cms_owner'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var members []string
	for rows.Next() {
		var name string
		var inherit bool
		if err := rows.Scan(&name, &inherit); err != nil {
			t.Fatal(err)
		}
		if inherit {
			t.Errorf("%s inherits cms_owner's rights; it must SET ROLE explicitly", name)
		}
		members = append(members, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 || members[0] != "cms_emergency" {
		t.Errorf("members of cms_owner = %v, want only cms_emergency", members)
	}

	// The app is not the owner and cannot change the tables' structure.
	app := dbtest.As(t, u, "cms_app")
	for _, q := range []string{
		"ALTER TABLE ledger_blocks DISABLE TRIGGER USER",
		"DROP TABLE ledger_blocks CASCADE",
		"CREATE TABLE sneaky (x int)",
	} {
		if _, err := app.Exec(q); err == nil {
			t.Errorf("cms_app ran %q; it must not change the schema", q)
		}
	}
}

// SDS §2.7: advisory-lock functions belong to cms_app alone; large objects to no one.
func TestBootstrap_LockAndLargeObjectFunctionsNotPublic(t *testing.T) {
	u, _ := migrated(t)
	if _, err := dbtest.As(t, u, "cms_app").Exec("SELECT pg_try_advisory_xact_lock(1)"); err != nil {
		t.Errorf("cms_app cannot take an advisory lock: %v", err)
	}
	// Only "try" and transaction-scoped forms, so a wrongly granted lock can never block the test.
	ro := dbtest.As(t, u, "cms_auditor_ro")
	for _, q := range []string{"SELECT pg_try_advisory_xact_lock(2)", "SELECT pg_try_advisory_lock_shared(3)", "SELECT lo_create(0)"} {
		if _, err := ro.Exec(q); err == nil {
			t.Errorf("cms_auditor_ro ran %q; it must be refused", q)
		}
	}
}

// A function added by a later migration must not be callable by everyone.
func TestMigrate_NewFunctionsNotPublic(t *testing.T) {
	u, super := migrated(t)
	c, err := super.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, q := range []string{"SET ROLE cms_owner", "CREATE FUNCTION later_fn() RETURNS int LANGUAGE sql AS 'SELECT 1'", "RESET ROLE"} {
		if _, err := c.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := dbtest.As(t, u, "cms_app").Exec("SELECT public.later_fn()"); err == nil {
		t.Error("cms_app could call a new function by default; EXECUTE must be granted explicitly")
	}
}

// An account made a member of cms_owner by hand before installation would keep
// the owner's power to drop the triggers: Bootstrap must refuse to go on.
func TestBootstrap_RefusesUnexpectedOwnerMembers(t *testing.T) {
	_, super := dbtest.New(t)
	dbtest.LockServer(t) // the stray membership must not be seen by another package's bootstrap
	if _, err := super.Exec("GRANT cms_owner TO cms_backup"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := super.Exec("REVOKE cms_owner FROM cms_backup"); err != nil {
			t.Errorf("clean up: %v", err)
		}
	})
	if err := db.Bootstrap(context.Background(), super); err == nil {
		t.Fatal("Bootstrap accepted cms_backup as a member of cms_owner")
	}
}
