package db_test

// FR-ADM-01 at the database: the Super Admin's database account (SDS §2.7: a member of pg_monitor and nothing
// else) has no right on any table, column, sequence, function or schema of the system, and no way to become an
// account that has one. TestAdminAccounts_* in addonly_test.go try it by connecting; here every object is asked.

import (
	"context"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestSuperAdminAccount_HasNoRightOnAnyObjectOfTheSystem_FR_ADM_01(t *testing.T) {
	_, super := dbtest.New(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	dbtest.LockServer(t)
	// The account of the other test, made as the installation guide says.
	if _, err := super.Exec(`DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_admin_test') THEN
			CREATE ROLE cms_admin_test LOGIN IN ROLE pg_monitor;
		END IF;
	END $$`); err != nil {
		t.Fatal(err)
	}
	for what, query := range map[string]string{
		"a table": `SELECT c.oid::regclass::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relkind IN ('r', 'v', 'm', 'p', 'f')
			AND has_table_privilege('cms_admin_test', c.oid, 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')`,
		"a column": `SELECT c.oid::regclass::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relkind IN ('r', 'v', 'm', 'p', 'f')
			AND has_any_column_privilege('cms_admin_test', c.oid, 'SELECT,INSERT,UPDATE,REFERENCES')`,
		"a sequence": `SELECT c.oid::regclass::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND CASE WHEN c.relkind = 'S' THEN has_sequence_privilege('cms_admin_test', c.oid, 'USAGE,SELECT,UPDATE') ELSE false END`,
		"a function": `SELECT p.oid::regprocedure::text FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace
			AND has_function_privilege('cms_admin_test', p.oid, 'EXECUTE') AND has_schema_privilege('cms_admin_test', 'public', 'USAGE')`,
		"a schema": `SELECT nspname::text FROM pg_namespace WHERE nspname = 'public'
			AND has_schema_privilege('cms_admin_test', oid, 'USAGE,CREATE')`,
		"the database": `SELECT current_database()::text WHERE has_database_privilege('cms_admin_test', current_database(), 'CONNECT,CREATE,TEMPORARY')`,
		"a system account": `SELECT rolname::text FROM pg_roles WHERE rolname IN ('cms_owner', 'cms_app', 'cms_auditor_ro', 'cms_backup', 'cms_emergency')
			AND pg_has_role('cms_admin_test', oid, 'MEMBER')`,
		"a role that reads or writes every table": `SELECT rolname::text FROM pg_roles WHERE rolname IN ('pg_read_all_data', 'pg_write_all_data')
			AND pg_has_role('cms_admin_test', oid, 'MEMBER')`,
	} {
		rows, err := super.Query(query)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			t.Errorf("the Super Admin's account has a right on %s: %s", what, name)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
}
