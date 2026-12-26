package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Bootstrap prepares a new installation. It is run once, by the person installing
// the server, signed in as the PostgreSQL superuser, on the database the system
// will use (SDS §2.7). It is safe to run again.
//
// It creates the database accounts and the schema_migrations table (no passwords: they are set afterwards with
// psql's \password, so that no password appears in a command log) and hands the
// schema to cms_owner, which nobody can sign in as. On a restored database it also
// makes the table of the open sign-ins, which a backup leaves out.
func Bootstrap(ctx context.Context, conn *sql.DB) (err error) {
	c, err := conn.Conn(ctx)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	// Closing the session releases its lock; it is never pooled.
	defer func() { err = errors.Join(err, discard(c)) }()

	var name string
	if err := c.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	// Two bootstraps of the same database at once wait for each other here.
	// Advisory locks belong to one database, so bootstraps of different
	// databases on one server (only tests do that) use dbtest.LockServer.
	if _, err := c.ExecContext(ctx, `SELECT pg_advisory_lock(hashtext('cms bootstrap'))`); err != nil {
		return fmt.Errorf("bootstrap: lock: %w", err)
	}

	db := quoteIdent(name)
	steps := []string{
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_owner') THEN
				CREATE ROLE cms_owner NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_app') THEN
				CREATE ROLE cms_app LOGIN;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_auditor_ro') THEN
				CREATE ROLE cms_auditor_ro LOGIN;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_backup') THEN
				CREATE ROLE cms_backup LOGIN;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_emergency') THEN
				CREATE ROLE cms_emergency LOGIN;
			END IF;
			-- What a Super Admin's account is a member of: it may run cms_health() (BootstrapHealth).
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_health') THEN
				CREATE ROLE cms_health NOLOGIN;
			END IF;
		END $$`,
		// A role made earlier by hand could have been given LOGIN or other role
		// attributes: undo them. Memberships made by hand are refused at the end.
		`ALTER ROLE cms_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_app NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_auditor_ro NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_backup NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_emergency NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_health NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		// The emergency account may act as the owner, but only by an explicit SET ROLE.
		`GRANT cms_owner TO cms_emergency WITH INHERIT FALSE, SET TRUE`,
		`REVOKE ALL ON DATABASE ` + db + ` FROM PUBLIC`,
		`GRANT CONNECT ON DATABASE ` + db + ` TO cms_app, cms_auditor_ro, cms_backup, cms_emergency`,
		// For the expected rows of the check on opening a case (SDS §5.1): tables of one transaction only.
		`GRANT TEMPORARY ON DATABASE ` + db + ` TO cms_app`,
		`ALTER DATABASE ` + db + ` OWNER TO cms_owner`,
		`ALTER SCHEMA public OWNER TO cms_owner`,
		`REVOKE ALL ON SCHEMA public FROM PUBLIC`,
		`GRANT USAGE ON SCHEMA public TO cms_app, cms_auditor_ro, cms_backup`,
		// Made here, under the lock, so that two migration runners never race to create it.
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version    text PRIMARY KEY,
			alg        text NOT NULL CHECK (alg = 'SHA-256'),
			sha256     text NOT NULL,
			applied_at timestamptz NOT NULL)`,
		`ALTER TABLE schema_migrations OWNER TO cms_owner`,
		// A function a later migration adds is callable only where it is granted.
		`ALTER DEFAULT PRIVILEGES FOR ROLE cms_owner REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC`,
		// Advisory locks order the ledger appends: only cms_app may take them, so a
		// read-only account cannot stall the appends. Large objects are not used.
		`DO $$
		DECLARE f regprocedure;
		BEGIN
			FOR f IN SELECT p.oid::regprocedure FROM pg_proc p
				WHERE p.pronamespace = 'pg_catalog'::regnamespace
				  AND (p.proname LIKE 'pg\_advisory%' OR p.proname LIKE 'pg\_try\_advisory%'
				       OR p.proname LIKE 'lo\_%' OR p.proname IN ('loread', 'lowrite'))
			LOOP
				EXECUTE format('REVOKE EXECUTE ON FUNCTION %s FROM PUBLIC', f);
				IF f::text LIKE 'pg\_%advisory%' THEN
					EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO cms_app', f);
				END IF;
			END LOOP;
		END $$`,
		// A Super Admin's account holds few connections, so that it cannot use up those the system needs. A
		// lower limit set by hand stays.
		`DO $$
		DECLARE account text;
		BEGIN
			FOR account IN SELECT rolname FROM pg_roles
				WHERE rolname LIKE 'cms\_admin\_%' AND (rolconnlimit < 0 OR rolconnlimit > 5) LOOP
				EXECUTE format('ALTER ROLE %I CONNECTION LIMIT 5', account);
			END LOOP;
		END $$`,
	}
	for _, s := range steps {
		if _, err := c.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("bootstrap: %w\n%s", err, s)
		}
	}
	if err := makeSessions(ctx, c); err != nil {
		return err
	}
	if err := checkMemberships(ctx, c); err != nil {
		return err
	}
	return checkAdmins(ctx, c)
}

// checkMemberships refuses an installation where a system account holds a
// membership Bootstrap did not give: one made by hand earlier could carry the
// owner's power to drop the add-only triggers. The only memberships allowed are
// cms_emergency in cms_owner (SET only, no INHERIT, no ADMIN) and the Super
// Admin accounts (cms_admin_*) in cms_health, or in pg_monitor as installations
// made before cms_health had them (BootstrapHealth takes that away).
func checkMemberships(ctx context.Context, c *sql.Conn) error {
	rows, err := c.QueryContext(ctx, `SELECT m.rolname, r.rolname
		FROM pg_auth_members a JOIN pg_roles r ON r.oid = a.roleid JOIN pg_roles m ON m.oid = a.member
		WHERE (r.rolname LIKE 'cms\_%' OR m.rolname LIKE 'cms\_%')
		  AND NOT (m.rolname = 'cms_emergency' AND r.rolname = 'cms_owner'
		           AND NOT a.admin_option AND NOT a.inherit_option AND a.set_option)
		  AND NOT (m.rolname LIKE 'cms\_admin\_%' AND r.rolname IN ('cms_health', 'pg_monitor') AND NOT a.admin_option)`)
	if err != nil {
		return fmt.Errorf("bootstrap: check memberships: %w", err)
	}
	defer rows.Close()
	var bad []string
	for rows.Next() {
		var member, role string
		if err := rows.Scan(&member, &role); err != nil {
			return fmt.Errorf("bootstrap: check memberships: %w", err)
		}
		bad = append(bad, member+" in "+role)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("bootstrap: check memberships: %w", err)
	}
	if len(bad) > 0 {
		return fmt.Errorf("bootstrap: unexpected account memberships %v: revoke them, then run again", bad)
	}
	return nil
}

// checkAdmins refuses a Super Admin's account (cms_admin_*) that was given more than its memberships: a role
// attribute, a right of its own in any database, or an object of its own in this one (FR-ADM-02, FR-ADM-03).
//
// limit: ownership in another database is not looked at. A temporary table of a Super Admin's open session in
// "postgres" is an object of its own for as long as the session lasts, and PostgreSQL's shared list does not tell
// it from a lasting one.
func checkAdmins(ctx context.Context, c *sql.Conn) error {
	var bad string
	err := c.QueryRowContext(ctx, `SELECT coalesce(string_agg(r.rolname, ', ' ORDER BY r.rolname), '') FROM pg_roles r
		WHERE r.rolname LIKE 'cms\_admin\_%' AND (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication
			OR r.rolbypassrls OR EXISTS (SELECT 1 FROM pg_shdepend d WHERE d.refclassid = 'pg_authid'::regclass
				AND d.refobjid = r.oid AND (d.deptype IN ('a', 'r') OR d.deptype = 'o'
					AND d.dbid IN (0, (SELECT oid FROM pg_database WHERE datname = current_database())))))`).Scan(&bad)
	if err != nil {
		return fmt.Errorf("bootstrap: check admin accounts: %w", err)
	}
	if bad != "" {
		return fmt.Errorf("bootstrap: admin accounts with rights of their own [%s]: an account for health figures has "+
			"none; remove the role attributes and the grants, then run again", bad)
	}
	return nil
}

func quoteIdent(s string) string {
	out := `"`
	for _, r := range s {
		if r == '"' {
			out += `""`
		} else {
			out += string(r)
		}
	}
	return out + `"`
}
