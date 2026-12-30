package db_test

// Finding M2 of the security audit of M9: the add-only triggers and the rights can be looked at, and what is not
// as the migrations left it is named with its table.

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func unprotected(t *testing.T, conn *sql.DB, tables []string, rights bool) []db.Gap {
	t.Helper()
	gaps, err := db.Unprotected(context.Background(), conn, tables, rights)
	if err != nil {
		t.Fatal(err)
	}
	return gaps
}

// withTrigger are the tables of the database that have a trigger that refuses a change.
func withTrigger(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	rows, err := conn.Query(`SELECT DISTINCT c.relname::text FROM pg_trigger g JOIN pg_class c ON c.oid = g.tgrelid
		JOIN pg_proc f ON f.oid = g.tgfoid WHERE f.proname = 'refuse_change'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// auditorDatabase has the Auditor's accounts and tables, as its installation makes them. It holds the lock of the
// server until the test ends, so another database is made before it or in a test of its own.
func auditorDatabase(t *testing.T) *sql.DB {
	t.Helper()
	_, own := dbtest.New(t)
	ctx := context.Background()
	if _, err := own.Exec(`DROP TABLE schema_migrations`); err != nil {
		t.Fatal(err)
	}
	dbtest.LockServer(t)
	if err := auditor.Bootstrap(ctx, own); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, own, auditor.Migrations); err != nil {
		t.Fatal(err)
	}
	return own
}

func TestUnprotected_TheListsAreTheTablesOfTheMigrations_FR_LED_03(t *testing.T) {
	_, main := migrated(t)
	own := auditorDatabase(t)
	for name, v := range map[string]struct {
		conn   *sql.DB
		tables []string
	}{"main": {main, db.MainAddOnly}, "auditor": {own, db.AuditorAddOnly}} {
		if want, got := withTrigger(t, v.conn), slices.Sorted(slices.Values(v.tables)); !slices.Equal(want, got) {
			t.Errorf("%s: the list is %v, the database has triggers on %v", name, got, want)
		}
		if gaps := unprotected(t, v.conn, v.tables, true); len(gaps) != 0 {
			t.Errorf("%s: a new installation reports %+v", name, gaps)
		}
	}
}

func TestUnprotected_NamesTheTableAndWhatIsNotThere_FR_LED_03(t *testing.T) {
	for name, c := range map[string]struct {
		change []string
		table  string
		want   string
		rights bool // found only where the rights are looked at
	}{
		"a trigger switched off":      {[]string{`ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only`}, "ledger_blocks", "UPDATE or DELETE", false},
		"a trigger only for replicas": {[]string{`ALTER TABLE files ENABLE REPLICA TRIGGER files_add_only`}, "files", "UPDATE or DELETE", false},
		"a trigger removed":           {[]string{`DROP TRIGGER receipts_no_truncate ON receipts`}, "receipts", "TRUNCATE", false},
		"a trigger with a condition": {[]string{`DROP TRIGGER sign_ins_add_only ON sign_ins`,
			`CREATE TRIGGER sign_ins_add_only BEFORE UPDATE OR DELETE ON sign_ins FOR EACH ROW WHEN (false) EXECUTE FUNCTION refuse_change()`},
			"sign_ins", "UPDATE or DELETE", false},
		"a function that refuses nothing": {[]string{`CREATE OR REPLACE FUNCTION refuse_change() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NEW; END'`},
			"hold_lists", "UPDATE or DELETE", false},
		"a right to change":          {[]string{`GRANT UPDATE, DELETE ON ledger_blocks TO cms_app`}, "ledger_blocks", "cms_app", true},
		"a right on one column":      {[]string{`GRANT UPDATE (sig) ON receipts TO cms_backup`}, "receipts", "cms_backup", true},
		"a right of everyone":        {[]string{`GRANT TRUNCATE ON files TO PUBLIC`}, "files", "TRUNCATE", true},
		"a right to add a trigger":   {[]string{`GRANT TRIGGER ON case_files TO cms_auditor_ro`}, "case_files", "TRIGGER", true},
		"an application's own table": {[]string{`ALTER TABLE erased_files OWNER TO cms_app`}, "erased_files", "cms_app", true},
	} {
		t.Run(name, func(t *testing.T) {
			_, super := migrated(t)
			for _, q := range c.change {
				if _, err := super.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			found := func(rights bool) bool {
				return slices.ContainsFunc(unprotected(t, super, db.MainAddOnly, rights), func(g db.Gap) bool {
					return g.Table == c.table && strings.Contains(g.What, c.want)
				})
			}
			if !found(true) {
				t.Errorf("not reported: %+v", unprotected(t, super, db.MainAddOnly, true))
			}
			if found(false) == c.rights {
				t.Errorf("without the rights: reported %v", !c.rights)
			}
		})
	}
}
