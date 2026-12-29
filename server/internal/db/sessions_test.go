package db_test

// Finding M3 of the security audit of M9: a restored database has no table of open sign-ins (the backup leaves it
// out), and bootstrap makes it from the migrations of this release, not from a file that lies beside the backups.

import (
	"context"
	"database/sql"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// describe is all that the database says of the table sessions.
func describe(t *testing.T, conn *sql.DB) string {
	t.Helper()
	var out string
	err := conn.QueryRow(`SELECT concat_ws(E'\n',
		(SELECT pg_get_userbyid(relowner) || ' ' || coalesce(relacl::text, '') FROM pg_class WHERE oid = 'public.sessions'::regclass),
		(SELECT string_agg(attname || ' ' || format_type(atttypid, atttypmod) || ' ' || attnotnull, ', ' ORDER BY attnum)
			FROM pg_attribute WHERE attrelid = 'public.sessions'::regclass AND attnum > 0 AND NOT attisdropped),
		(SELECT string_agg(conname || ' ' || pg_get_constraintdef(oid), ', ' ORDER BY conname)
			FROM pg_constraint WHERE conrelid = 'public.sessions'::regclass))`).Scan(&out)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBootstrap_MakesTheTableOfOpenSignInsThatABackupLeavesOut_NFR_AVL_01(t *testing.T) {
	_, super := migrated(t)
	want := describe(t, super)
	if _, err := super.Exec(`DROP TABLE sessions`); err != nil {
		t.Fatal(err)
	}
	dbtest.LockServer(t) // accounts belong to the whole test server
	for range 2 {        // safe to run again
		if err := db.Bootstrap(context.Background(), super); err != nil {
			t.Fatal(err)
		}
		if got := describe(t, super); got != want {
			t.Fatalf("sessions:\n%s\nwant, as the migrations make it:\n%s", got, want)
		}
	}
	if err := db.Current(context.Background(), super, db.Migrations); err != nil {
		t.Error(err)
	}
}
