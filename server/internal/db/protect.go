package db

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// MainAddOnly are the add-only tables of the main database (CLAUDE.md §6): each has, from the migration that made
// it, a trigger that refuses UPDATE and DELETE and one that refuses TRUNCATE. A new add-only table is added here.
var MainAddOnly = []string{"ledger_blocks", "receipts", "revocation_lists", "schema_migrations", "files", "case_files",
	"item_secrets", "sign_ins", "file_uploads", "receipt_alerts", "hold_lists", "erased_files", "auditor_heads"}

// AuditorAddOnly are the add-only tables of the Auditor's database.
var AuditorAddOnly = []string{"blocks", "receipts", "schema_migrations", "revocation_lists", "alerts", "checks",
	"checkpoints", "db_log", "signature_checks", "audit_log", "audit_heads", "clock_checks", "file_checks", "holds",
	"releases", "held_blocks", "incident_records", "prepared", "prepared_signatures", "gateway_parts", "file_runs",
	"unheld_receipts", "windows", "window_ends", "window_entries", "clock_records", "hold_losses", "hold_ends",
	"whole_checks", "alert_chain"}

// Gap is one thing of the add-only protection that is not there, or one thing that could undo it. Table is
// WholeDatabase for what belongs to no table.
type Gap struct{ Table, What string }

// WholeDatabase is the Table of a gap that belongs to no table.
const WholeDatabase = "database"

// refuseChange is the body of the triggers' function, as the migrations of both databases write it.
var refuseChange = regexp.MustCompile(`(?s)FUNCTION refuse_change\(\).*?AS \$\$(.*?)\$\$`).
	FindStringSubmatch(mustRead("0002_add_only_rights.sql"))[1]

// numberAudit is the body of the other function of the migrations: it numbers the audit events (FR-LOG-01).
var numberAudit = regexp.MustCompile(`(?s)FUNCTION number_audit_event\(\).*?AS \$\$(.*?)\$\$`).
	FindStringSubmatch(mustRead("0025_audit_numbers.sql"))[1]

// chainAlert is the body of the function that chains the Auditor's alerts (FR-AUD-13), as its migration 0397
// writes it. That folder belongs to the Auditor's package, which this one cannot read.
const chainAlert = `
DECLARE prev bytea;
BEGIN
    PERFORM pg_catalog.pg_advisory_xact_lock(8);
    SELECT code INTO prev FROM public.alert_chain ORDER BY no DESC LIMIT 1;
    INSERT INTO public.alert_chain (alert_no, alg, code) VALUES (NEW.alert_no, 'SHA-256',
        pg_catalog.sha256(coalesce(prev, ''::bytea) || pg_catalog.convert_to(pg_catalog.json_build_array(NEW.alert_no,
            extract(epoch FROM NEW.time), NEW.kind, NEW.detail, NEW.after_check, NEW.reason, NEW.session,
            NEW.from_line)::text, 'UTF8')));
    RETURN NULL;
END `

func mustRead(name string) string {
	b, err := embedded.ReadFile("migrations/" + name)
	if err != nil {
		panic(err) // embedded at build time
	}
	return string(b)
}

// notFromTheMigrations finds, in the whole database, what the migrations did not make and what could undo the
// protection without touching the triggers or rights of an add-only table. The rule is simple: only what a
// migration or Bootstrap makes may be there. $1 are the add-only tables, $2, $3 and $5 the bodies of the three
// functions, $4 whether owners are looked at. A new function or trigger of a migration is added here.
//
// limit: what a PostgreSQL superuser changes is not all seen: session_replication_role set on the server, a
// function replaced in pg_catalog, the internal triggers of a reference switched off. Nor are an index, a
// constraint, a column or its type changed by the owner, a domain, a publication, or a right to INSERT or SELECT;
// the comparison of rows and the command log are the controls. A change undone before the next look is not seen.
const notFromTheMigrations = `
	WITH rel AS (
		SELECT c.oid, c.relkind, c.relname::text AS name, n.nspname, c.relrowsecurity, c.relforcerowsecurity,
			CASE n.nspname WHEN 'public' THEN c.relname::text ELSE n.nspname || '.' || c.relname END AS label
		FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast') AND n.nspname !~ '^pg_(toast_)?temp_')
	SELECT label, 'it is not an ordinary table (relkind ' || relkind::text || ')' FROM rel
		WHERE relkind IN ('p', 'v', 'm', 'f') OR nspname = 'public' AND name = ANY($1::text[]) AND relkind <> 'r'
	UNION ALL SELECT p.label, 'the table ' || c.relname || ' inherits from it' FROM pg_catalog.pg_inherits i
		JOIN rel p ON p.oid = i.inhparent JOIN pg_catalog.pg_class c ON c.oid = i.inhrelid WHERE p.relkind IN ('r', 'p', 'f')
	UNION ALL SELECT r.label, 'it has the rule ' || w.rulename FROM pg_catalog.pg_rewrite w JOIN rel r ON r.oid = w.ev_class
		WHERE w.rulename <> '_RETURN'
	-- The sign-ins of the Auditor's pages are hidden from its backup account by row security (0060).
	UNION ALL SELECT label, 'row-level security is on' FROM rel WHERE relforcerowsecurity
		OR relrowsecurity AND NOT (nspname = 'public' AND name = 'page_sessions')
	UNION ALL SELECT r.label, 'it has the policy ' || p.polname FROM pg_catalog.pg_policy p JOIN rel r ON r.oid = p.polrelid
		WHERE NOT (r.label = 'page_sessions' AND p.polname = 'page_sessions_of_the_server')
	UNION ALL SELECT r.label, 'the trigger ' || g.tgname || ' is not one of this release'
		FROM pg_catalog.pg_trigger g JOIN rel r ON r.oid = g.tgrelid
		JOIN pg_catalog.pg_proc f ON f.oid = g.tgfoid JOIN pg_catalog.pg_namespace fn ON fn.oid = f.pronamespace
		WHERE NOT g.tgisinternal AND NOT (r.nspname = 'public' AND fn.nspname = 'public' AND (
			r.name = ANY($1::text[]) AND f.proname = 'refuse_change'
				AND (g.tgname = r.name || '_add_only' AND g.tgtype = 27 OR g.tgname = r.name || '_no_truncate' AND g.tgtype = 34)
			OR r.name = 'audit_queue' AND g.tgname = 'audit_queue_number' AND f.proname = 'number_audit_event' AND g.tgtype = 7
			OR r.name = 'alerts' AND g.tgname = 'alerts_chain' AND f.proname = 'chain_alert' AND g.tgtype = 5))
	UNION ALL SELECT r.label, 'no working trigger alerts_chain chains the alerts' FROM rel r
		WHERE r.label = 'alerts' AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_trigger g WHERE g.tgrelid = r.oid
			AND g.tgname = 'alerts_chain' AND g.tgenabled IN ('O', 'A') AND g.tgqual IS NULL
			AND pg_catalog.cardinality(g.tgattr::int2[]) = 0)
	UNION ALL SELECT r.label, 'no working trigger audit_queue_number numbers the events' FROM rel r
		WHERE r.label = 'audit_queue' AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_trigger g WHERE g.tgrelid = r.oid
			AND g.tgname = 'audit_queue_number' AND g.tgenabled IN ('O', 'A') AND g.tgqual IS NULL
			AND pg_catalog.cardinality(g.tgattr::int2[]) = 0)
	-- A default is evaluated as the account that writes: those of the migrations are constants.
	UNION ALL SELECT r.label, 'the column ' || a.attname || ' has a default that this release did not make'
		FROM pg_catalog.pg_attrdef d JOIN rel r ON r.oid = d.adrelid
		JOIN pg_catalog.pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum
		WHERE pg_catalog.pg_get_expr(d.adbin, d.adrelid) !~ '^(true|false|''[^'']*''::text)$'
	-- The functions are exactly those of the migrations. A function that runs as its owner is looked for in
	-- every schema. pg_trgm, for the search, is let in only in the schema trgm, which is in no search path, and
	-- only as PostgreSQL's own compiled file.
	UNION ALL SELECT 'database', 'the function ' || p.oid::pg_catalog.regprocedure::text || ' is not as this release made it'
		FROM pg_catalog.pg_proc p JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
		JOIN pg_catalog.pg_language l ON l.oid = p.prolang
		WHERE n.nspname !~ '^pg_(toast_)?temp_' AND (n.nspname NOT IN ('pg_catalog', 'information_schema') OR p.prosecdef)
			AND NOT (n.nspname = 'public' AND p.pronargs = 0 AND p.prorettype = 'pg_catalog.trigger'::pg_catalog.regtype
				AND l.lanname = 'plpgsql' AND (NOT $4::boolean OR pg_catalog.pg_get_userbyid(p.proowner) = 'cms_owner')
				AND (p.proname = 'refuse_change' AND p.prosrc = $2 AND NOT p.prosecdef AND p.proconfig IS NULL
					OR p.proname = 'number_audit_event' AND p.prosrc = $3 AND p.prosecdef
						AND p.proconfig = ARRAY['search_path=pg_catalog, pg_temp']
					OR p.proname = 'chain_alert' AND p.prosrc = $5 AND NOT p.prosecdef AND p.proconfig IS NULL))
			AND NOT (n.nspname = 'trgm' AND l.lanname = 'c' AND p.probin = '$libdir/pg_trgm' AND NOT p.prosecdef
				AND p.proconfig IS NULL)
	UNION ALL SELECT 'database', 'there is the event trigger ' || evtname FROM pg_catalog.pg_event_trigger
	UNION ALL SELECT 'database', 'there is the extension ' || extname FROM pg_catalog.pg_extension
		WHERE extname <> 'plpgsql' AND NOT (extname = 'pg_trgm' AND extnamespace = pg_catalog.to_regnamespace('trgm')
			AND pg_catalog.to_regclass('public.cases') IS NOT NULL)
	UNION ALL SELECT 'database', 'there is the operator ' || o.oprname FROM pg_catalog.pg_operator o
		JOIN pg_catalog.pg_namespace n ON n.oid = o.oprnamespace WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
			AND NOT (n.nspname = 'trgm' AND EXISTS (SELECT 1 FROM pg_catalog.pg_proc p WHERE p.oid = o.oprcode
				AND p.probin = '$libdir/pg_trgm'))
	-- Objects made after the installation of the database server have numbers from 16384.
	UNION ALL SELECT 'database', 'there is a cast from ' || pg_catalog.format_type(castsource, NULL) ||
		' to ' || pg_catalog.format_type(casttarget, NULL) FROM pg_catalog.pg_cast WHERE oid >= 16384
	-- A setting of the database or of an account can lead the programs to other tables or switch triggers off.
	UNION ALL SELECT 'database', 'a setting of the database or of an account sets ' || pg_catalog.split_part(c, '=', 1)
		FROM pg_catalog.pg_db_role_setting s CROSS JOIN pg_catalog.unnest(s.setconfig) AS c
		WHERE s.setdatabase IN (0, (SELECT oid FROM pg_catalog.pg_database WHERE datname = pg_catalog.current_database()))
			AND pg_catalog.split_part(c, '=', 1) IN ('search_path', 'role', 'session_replication_role')
	-- "$user" is first in the search path: a schema named after an account hides the tables of public.
	UNION ALL SELECT 'database', 'there is the schema ' || nspname FROM pg_catalog.pg_namespace
		WHERE nspname LIKE 'cms\_%'`

// Unprotected reads the catalog and returns what of the add-only protection of the tables of schema public is not
// there, and what else in the database the migrations did not make and could undo it (notFromTheMigrations);
// nothing when all is well. Any account may read what it needs.
//
// With rights it also looks at who may change the tables: they belong to cms_owner, nobody else is given UPDATE,
// DELETE, TRUNCATE or TRIGGER on one, and no account of the programs holds one in another way (a role attribute
// or a membership). A database restored without owners and rights (the restore drill) is looked at without.
//
// limit: a Super Admin's account that is made a superuser is found by bootstrap, not here.
func Unprotected(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, tables []string, rights bool) ([]Gap, error) {
	// A trigger counts when it is enabled outside a replica, has no condition and no column list, and calls the
	// function as written. Bits of tgtype: 1 row, 2 before, 8 delete, 16 update, 32 truncate.
	query := `WITH t AS (
		SELECT name, pg_catalog.to_regclass('public.' || name) AS oid FROM pg_catalog.unnest($1::text[]) AS name),
	g AS (
		SELECT g.tgrelid, g.tgtype::int AS bits FROM pg_catalog.pg_trigger g
		JOIN pg_catalog.pg_proc f ON f.oid = g.tgfoid
		WHERE NOT g.tgisinternal AND g.tgenabled IN ('O', 'A') AND g.tgqual IS NULL
			AND pg_catalog.cardinality(g.tgattr::int2[]) = 0 AND f.prosrc = $2)
	SELECT name, 'there is no table' FROM t WHERE oid IS NULL
	UNION ALL SELECT name, 'no working trigger refuses UPDATE or DELETE' FROM t
		WHERE oid IS NOT NULL AND NOT EXISTS (SELECT 1 FROM g WHERE g.tgrelid = t.oid AND g.bits & 27 = 27)
	UNION ALL SELECT name, 'no working trigger refuses TRUNCATE' FROM t
		WHERE oid IS NOT NULL AND NOT EXISTS (SELECT 1 FROM g WHERE g.tgrelid = t.oid AND g.bits & 34 = 34)`
	if rights {
		query += `
	UNION ALL SELECT t.name, 'the table belongs to ' || pg_catalog.pg_get_userbyid(c.relowner) || ', not to cms_owner'
		FROM t JOIN pg_catalog.pg_class c ON c.oid = t.oid WHERE pg_catalog.pg_get_userbyid(c.relowner) <> 'cms_owner'
	UNION ALL SELECT t.name, a.privilege_type || ' is granted to ' ||
			CASE a.grantee WHEN 0 THEN 'PUBLIC' ELSE pg_catalog.pg_get_userbyid(a.grantee) END
		FROM t JOIN pg_catalog.pg_class c ON c.oid = t.oid, LATERAL pg_catalog.aclexplode(c.relacl) a
		WHERE a.grantee <> c.relowner AND a.privilege_type IN ('UPDATE', 'DELETE', 'TRUNCATE', 'TRIGGER')
	UNION ALL SELECT t.name, 'UPDATE of the column ' || col.attname || ' is granted to ' ||
			CASE a.grantee WHEN 0 THEN 'PUBLIC' ELSE pg_catalog.pg_get_userbyid(a.grantee) END
		FROM t JOIN pg_catalog.pg_attribute col ON col.attrelid = t.oid, LATERAL pg_catalog.aclexplode(col.attacl) a
		WHERE a.privilege_type = 'UPDATE'
	UNION ALL SELECT t.name, r.rolname || ' may ' || p.name || ' by a role attribute or a membership'
		FROM t JOIN pg_catalog.pg_class c ON c.oid = t.oid
		CROSS JOIN pg_catalog.pg_roles r
		CROSS JOIN pg_catalog.unnest(ARRAY['UPDATE', 'DELETE', 'TRUNCATE', 'TRIGGER']) AS p(name)
		WHERE r.rolname IN ('cms_app', 'cms_auditor_ro', 'cms_backup', 'cms_emergency', 'cms_auditor', 'cms_auditor_backup')
			AND r.oid <> c.relowner
			-- cms_emergency may act as the owner, by SET ROLE only (Bootstrap).
			AND (pg_catalog.has_table_privilege(r.oid, c.oid, p.name)
				OR r.rolname <> 'cms_emergency' AND pg_catalog.pg_has_role(r.oid, c.relowner, 'MEMBER'))`
	}
	out, err := gaps(ctx, q, query, tables, refuseChange)
	if err != nil {
		return nil, err
	}
	other, err := gaps(ctx, q, notFromTheMigrations, tables, refuseChange, numberAudit, rights, chainAlert)
	if err != nil {
		return nil, err
	}
	out = append(out, other...)
	slices.SortFunc(out, func(a, b Gap) int {
		return cmp.Or(strings.Compare(a.Table, b.Table), strings.Compare(a.What, b.What))
	})
	return out, nil
}

// gaps runs a query that gives a table and what is wrong with it.
func gaps(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]Gap, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("check the add-only protection: %w", err)
	}
	defer rows.Close()
	var out []Gap
	for rows.Next() {
		var g Gap
		if err := rows.Scan(&g.Table, &g.What); err != nil {
			return nil, fmt.Errorf("check the add-only protection: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("check the add-only protection: %w", err)
	}
	return out, nil
}

// CheckProtected is Unprotected as an error that names every table and what is wrong with it.
func CheckProtected(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, tables []string, rights bool) error {
	gaps, err := Unprotected(ctx, q, tables, rights)
	if err != nil || len(gaps) == 0 {
		return err
	}
	said := make([]string, len(gaps))
	for i, g := range gaps {
		said[i] = "table " + g.Table + ": " + g.What
		if g.Table == WholeDatabase {
			said[i] = "the database: " + g.What
		}
	}
	return fmt.Errorf("the add-only protection is not as the migrations made it: %s", strings.Join(said, "; "))
}
