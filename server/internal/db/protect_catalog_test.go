package db_test

// Finding E2 of the security audit of the whole system: the add-only protection can be undone without touching a
// table's own triggers or rights. What else the catalog holds that the migrations did not make is reported.

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestUnprotected_NamesWhatTheMigrationsDidNotMake_FR_LED_03(t *testing.T) {
	const nothing = `CREATE FUNCTION public.nothing() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NULL; END'`
	for name, c := range map[string]struct {
		change      []string
		table, want string
	}{
		"a partitioned table in its place": {[]string{`ALTER TABLE receipt_alerts RENAME TO old_receipt_alerts`,
			`CREATE TABLE receipt_alerts (LIKE old_receipt_alerts) PARTITION BY RANGE (n)`}, "receipt_alerts", "relkind p"},
		"a child table": {[]string{`CREATE TABLE more (PRIMARY KEY (n)) INHERITS (ledger_blocks)`,
			`GRANT UPDATE, DELETE ON more TO cms_app`}, "ledger_blocks", "more inherits"},
		"a rule":                               {[]string{`CREATE RULE quiet AS ON INSERT TO files DO INSTEAD NOTHING`}, "files", "rule quiet"},
		"another trigger":                      {[]string{nothing, `CREATE TRIGGER quiet BEFORE INSERT ON sign_ins FOR EACH ROW EXECUTE FUNCTION nothing()`}, "sign_ins", "trigger quiet"},
		"row security":                         {[]string{`ALTER TABLE ledger_blocks ENABLE ROW LEVEL SECURITY`}, "ledger_blocks", "row-level security"},
		"a policy":                             {[]string{`CREATE POLICY only_old ON receipts USING (false)`}, "receipts", "policy only_old"},
		"a trigger on a working table":         {[]string{nothing, `CREATE TRIGGER quiet BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION nothing()`}, "users", "trigger quiet"},
		"the numbering of events switched off": {[]string{`ALTER TABLE audit_queue DISABLE TRIGGER audit_queue_number`}, "audit_queue", "audit_queue_number"},
		"a function that switches a trigger off and on": {[]string{`CREATE FUNCTION public.health() RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS
			$$ BEGIN ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only; END $$`}, "database", "health()"},
		"a function in another schema":   {[]string{`CREATE SCHEMA tools`, `CREATE FUNCTION tools.f() RETURNS int LANGUAGE sql AS 'SELECT 1'`}, "database", "tools.f()"},
		"a function with other language": {[]string{`CREATE OR REPLACE FUNCTION number_audit_event() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NEW; END'`}, "database", "number_audit_event()"},
		"a function with other settings": {[]string{`ALTER FUNCTION refuse_change() SET session_replication_role = 'replica'`}, "database", "refuse_change()"},
		"a function of another owner":    {[]string{`ALTER FUNCTION refuse_change() OWNER TO cms_app`}, "database", "refuse_change()"},
		"a function run as its owner":    {[]string{`ALTER FUNCTION refuse_change() SECURITY DEFINER`}, "database", "refuse_change()"},
		"an event trigger": {[]string{`CREATE FUNCTION public.at_end() RETURNS event_trigger LANGUAGE plpgsql AS 'BEGIN END'`,
			`CREATE EVENT TRIGGER watcher ON ddl_command_end EXECUTE FUNCTION at_end()`}, "database", "event trigger watcher"},
		"a view":               {[]string{`CREATE VIEW public.shown AS SELECT * FROM ledger_blocks`}, "shown", "relkind v"},
		"a default that calls": {[]string{`ALTER TABLE users ALTER COLUMN name SET DEFAULT current_setting('application_name')`}, "users", "default"},
		"an operator":          {[]string{`CREATE OPERATOR public.=== (LEFTARG = int, RIGHTARG = int, FUNCTION = int4eq)`}, "database", "operator"},
		"a cast":               {[]string{`CREATE CAST (bigint AS boolean) WITH INOUT AS IMPLICIT`}, "database", "cast"},
		"a function beside those of the search": {[]string{`CREATE FUNCTION trgm.f() RETURNS int LANGUAGE sql AS 'SELECT 1'`,
			`ALTER EXTENSION pg_trgm ADD FUNCTION trgm.f()`}, "database", "trgm.f()"},
		"an operator beside those of the search": {[]string{`CREATE OPERATOR trgm.=== (LEFTARG = int, RIGHTARG = int, FUNCTION = int4eq)`}, "database", "operator"},
		"the library of the search in public":    {[]string{`DROP EXTENSION pg_trgm CASCADE`, `CREATE EXTENSION pg_trgm SCHEMA public`}, "database", "extension pg_trgm"},
		"an extension":                           {[]string{`CREATE EXTENSION pgcrypto`}, "database", "extension pgcrypto"},
		"a search path":                          {[]string{`DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET search_path = other, public', current_database()); END $$`}, "database", "search_path"},
		"a schema of an account":                 {[]string{`CREATE SCHEMA cms_app`}, "database", "schema cms_app"},
	} {
		t.Run(name, func(t *testing.T) {
			_, super := migrated(t)
			for _, q := range c.change {
				if _, err := super.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			for _, rights := range []bool{true, false} {
				if !rights && name == "a function of another owner" {
					continue // a restore drill restores without owners
				}
				gaps := unprotected(t, super, db.MainAddOnly, rights)
				if !slices.ContainsFunc(gaps, func(g db.Gap) bool { return g.Table == c.table && strings.Contains(g.What, c.want) }) {
					t.Errorf("rights %v: not reported: %+v", rights, gaps)
				}
			}
		})
	}
}

// The account the Auditor reads with, and the application's, can read what the check needs.
func TestUnprotected_TheReadAccountsSeeTheSame_FR_AUD_02(t *testing.T) {
	url, super := migrated(t)
	if _, err := super.Exec(`CREATE RULE quiet AS ON INSERT TO files DO INSTEAD NOTHING`); err != nil {
		t.Fatal(err)
	}
	want := unprotected(t, super, db.MainAddOnly, true)
	for _, account := range []string{"cms_auditor_ro", "cms_app"} {
		if got := unprotected(t, dbtest.As(t, url, account), db.MainAddOnly, true); len(got) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", account, got, want)
		}
	}
	if err := db.CheckProtected(context.Background(), super, db.MainAddOnly, true); err == nil ||
		!strings.Contains(err.Error(), "table files: ") {
		t.Errorf("CheckProtected = %v", err)
	}
}
