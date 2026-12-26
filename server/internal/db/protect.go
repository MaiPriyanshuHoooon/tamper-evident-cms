package db

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// MainAddOnly are the add-only tables of the main database (CLAUDE.md §6): each has, from the migration that made
// it, a trigger that refuses UPDATE and DELETE and one that refuses TRUNCATE. A new add-only table is added here.
var MainAddOnly = []string{"ledger_blocks", "receipts", "revocation_lists", "schema_migrations", "files", "case_files",
	"item_secrets", "sign_ins", "file_uploads", "receipt_alerts", "hold_lists", "erased_files"}

// AuditorAddOnly are the add-only tables of the Auditor's database.
var AuditorAddOnly = []string{"blocks", "receipts", "schema_migrations", "revocation_lists", "alerts", "checks",
	"checkpoints", "db_log", "signature_checks", "audit_log", "audit_heads", "clock_checks", "file_checks", "holds",
	"releases", "held_blocks", "incident_records", "prepared", "prepared_signatures", "gateway_parts", "file_runs",
	"unheld_receipts", "windows", "window_ends", "window_entries", "clock_records", "hold_losses", "hold_ends",
	"whole_checks"}

// Gap is one thing of the add-only protection that is not there.
type Gap struct{ Table, What string }

// refuseChange is the body of the triggers' function, as the migrations of both databases write it.
var refuseChange = regexp.MustCompile(`(?s)FUNCTION refuse_change\(\).*?AS \$\$(.*?)\$\$`).
	FindStringSubmatch(mustRead("0002_add_only_rights.sql"))[1]

func mustRead(name string) string {
	b, err := embedded.ReadFile("migrations/" + name)
	if err != nil {
		panic(err) // embedded at build time
	}
	return string(b)
}

// Unprotected reads the catalog and returns what of the add-only protection of the tables of schema public is not
// there; nothing when all is. Any account may read what it needs.
//
// With rights it also looks at who may change the tables: they belong to cms_owner, nobody else is given UPDATE,
// DELETE, TRUNCATE or TRIGGER on one, and no account of the programs holds one in another way (a role attribute
// or a membership). A database restored without owners and rights (the restore drill) is looked at without.
//
// limit: what a PostgreSQL superuser sets for the sessions (session_replication_role) is not looked at. A Super
// Admin's account that is made a superuser is found by bootstrap, not here.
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
	rows, err := q.QueryContext(ctx, query+` ORDER BY 1, 2`, tables, refuseChange)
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
	}
	return fmt.Errorf("the add-only protection is not as the migrations made it: %s", strings.Join(said, "; "))
}
