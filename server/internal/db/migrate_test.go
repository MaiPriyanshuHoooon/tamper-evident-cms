package db_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func twoMigrations() fstest.MapFS {
	return fstest.MapFS{
		"0002_add_row.sql": {Data: []byte("INSERT INTO t1 (v) VALUES ('second');")},
		"0001_create.sql":  {Data: []byte("CREATE TABLE t1 (v text);")},
		"README.md":        {Data: []byte("not a migration")},
	}
}

func count(t *testing.T, conn *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(q).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func TestMigrate_AppliesInOrderAndRecordsHash(t *testing.T) {
	_, conn := dbtest.New(t)
	if err := db.Migrate(context.Background(), conn, twoMigrations()); err != nil {
		t.Fatal(err)
	}
	if got := count(t, conn, "SELECT count(*) FROM t1"); got != 1 {
		t.Fatalf("rows in t1 = %d, want 1 (0001 must run before 0002)", got)
	}
	var version, alg, hash string
	err := conn.QueryRow("SELECT version, alg, sha256 FROM schema_migrations WHERE version = '0001_create'").Scan(&version, &alg, &hash)
	if err != nil {
		t.Fatal(err)
	}
	// printf 'CREATE TABLE t1 (v text);' | sha256sum
	const want = "0221d405359e1f400ed93cd08251b3255e24085dab4296b3d80e7335e34fd642"
	if alg != "SHA-256" || hash != want {
		t.Fatalf("recorded alg=%q hash=%q, want SHA-256 %s", alg, hash, want)
	}
	if got := count(t, conn, "SELECT count(*) FROM schema_migrations"); got != 2 {
		t.Fatalf("schema_migrations rows = %d, want 2", got)
	}
}

func TestMigrate_SecondRunAppliesNothing(t *testing.T) {
	_, conn := dbtest.New(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := db.Migrate(ctx, conn, twoMigrations()); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if got := count(t, conn, "SELECT count(*) FROM t1"); got != 1 {
		t.Fatalf("rows in t1 = %d, want 1: a migration ran twice", got)
	}
}

func TestMigrate_RefusesChangedMigration(t *testing.T) {
	_, conn := dbtest.New(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, conn, twoMigrations()); err != nil {
		t.Fatal(err)
	}
	changed := twoMigrations()
	changed["0001_create.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE t1 (v text, w text);")}
	err := db.Migrate(ctx, conn, changed)
	if err == nil || !strings.Contains(err.Error(), "0001_create") {
		t.Fatalf("Migrate with a changed applied migration: err = %v, want an error naming 0001_create", err)
	}
}

func TestMigrate_RefusesMissingAppliedMigration(t *testing.T) {
	_, conn := dbtest.New(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, conn, twoMigrations()); err != nil {
		t.Fatal(err)
	}
	fewer := twoMigrations()
	delete(fewer, "0002_add_row.sql")
	if err := db.Migrate(ctx, conn, fewer); err == nil {
		t.Fatal("Migrate without an already applied migration: want an error")
	}
}

func TestMigrate_FailedMigrationLeavesNoTrace(t *testing.T) {
	_, conn := dbtest.New(t)
	bad := fstest.MapFS{
		"0001_create.sql": {Data: []byte("CREATE TABLE t1 (v text);")},
		"0002_bad.sql":    {Data: []byte("CREATE TABLE t2 (v text); INSERT INTO no_such_table VALUES (1);")},
	}
	if err := db.Migrate(context.Background(), conn, bad); err == nil {
		t.Fatal("Migrate with a failing migration: want an error")
	}
	if got := count(t, conn, "SELECT count(*) FROM schema_migrations WHERE version = '0002_bad'"); got != 0 {
		t.Fatal("failed migration was recorded as applied")
	}
	if got := count(t, conn, "SELECT count(*) FROM pg_tables WHERE tablename = 't2'"); got != 0 {
		t.Fatal("failed migration left table t2 behind: it must run in one transaction")
	}
	if got := count(t, conn, "SELECT count(*) FROM schema_migrations WHERE version = '0001_create'"); got != 1 {
		t.Fatal("the good migration before the failing one was not kept")
	}
}

func TestMigrate_RefusesBadFileName(t *testing.T) {
	_, conn := dbtest.New(t)
	for _, name := range []string{"1_short.sql", "0001.sql", "0001_Upper.sql", "abcd_x.sql"} {
		fsys := fstest.MapFS{name: {Data: []byte("SELECT 1;")}}
		if err := db.Migrate(context.Background(), conn, fsys); err == nil {
			t.Errorf("Migrate accepted file name %q; want NNNN_lower_case.sql only", name)
		}
	}
}

func TestMigrate_RealMigrationsApplyToCleanDatabase(t *testing.T) {
	_, conn := dbtest.New(t)
	if err := db.Migrate(context.Background(), conn, db.Migrations); err != nil {
		t.Fatalf("apply the real migrations: %v", err)
	}
}

// The session Migrate used acts as cms_owner; it must never go back to the pool.
func TestMigrate_LeavesNoSessionActingAsOwner(t *testing.T) {
	_, conn := dbtest.New(t)
	conn.SetMaxOpenConns(1)
	if err := db.Migrate(context.Background(), conn, db.Migrations); err != nil {
		t.Fatal(err)
	}
	var user string
	if err := conn.QueryRow("SELECT current_user").Scan(&user); err != nil {
		t.Fatal(err)
	}
	if user == "cms_owner" {
		t.Fatal("a pooled session still acts as cms_owner after Migrate")
	}
}

// Bootstrap's server-wide lock must not stay held by a pooled session.
func TestBootstrap_ReleasesItsLock(t *testing.T) {
	_, conn := dbtest.New(t)
	dbtest.LockServer(t) // accounts belong to the whole test server
	conn.SetMaxOpenConns(1)
	if err := db.Bootstrap(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	var held int
	if err := conn.QueryRow("SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database())").Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Fatalf("%d advisory locks still held after Bootstrap", held)
	}
}

func TestMigrate_RefusesRepeatedNumber(t *testing.T) {
	_, conn := dbtest.New(t)
	fsys := fstest.MapFS{
		"0001_a.sql": {Data: []byte("SELECT 1;")},
		"0001_b.sql": {Data: []byte("SELECT 2;")},
	}
	if err := db.Migrate(context.Background(), conn, fsys); err == nil {
		t.Fatal("Migrate accepted two migrations numbered 0001; the order would depend on their names")
	}
}

// In production the emergency account runs migrations (SDS §2.7).
func TestMigrate_AsEmergencyAccount(t *testing.T) {
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), dbtest.As(t, u, "cms_emergency"), db.Migrations); err != nil {
		t.Fatalf("migrate as cms_emergency: %v", err)
	}
	var owner string
	if err := super.QueryRow(`SELECT tableowner FROM pg_tables WHERE tablename = 'ledger_blocks'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != "cms_owner" {
		t.Fatalf("ledger_blocks owned by %q, want cms_owner", owner)
	}
}

func TestMigrate_TwoRunnersAtOnce(t *testing.T) {
	u, super := dbtest.New(t)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- db.Migrate(context.Background(), dbtest.As(t, u, "cms_emergency"), twoMigrations()) }()
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Errorf("runner %d: %v", i+1, err)
		}
	}
	if got := count(t, super, "SELECT count(*) FROM t1"); got != 1 {
		t.Fatalf("rows in t1 = %d, want 1: a migration ran twice", got)
	}
}
