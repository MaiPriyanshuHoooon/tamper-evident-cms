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
// It creates the database accounts (no passwords: they are set afterwards with
// psql's \password, so that no password appears in a command log) and hands the
// schema to cms_owner, which nobody can sign in as.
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
	// Accounts belong to the whole PostgreSQL server; this lock keeps two
	// bootstraps at once (parallel test packages) from creating the same one.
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
		END $$`,
		// A role made earlier by hand could have been given LOGIN or other powers: undo them.
		`ALTER ROLE cms_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_app NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_auditor_ro NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_backup NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_emergency NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		// The emergency account may act as the owner, but only by an explicit SET ROLE.
		`GRANT cms_owner TO cms_emergency WITH INHERIT FALSE, SET TRUE`,
		`REVOKE ALL ON DATABASE ` + db + ` FROM PUBLIC`,
		`GRANT CONNECT ON DATABASE ` + db + ` TO cms_app, cms_auditor_ro, cms_backup, cms_emergency`,
		`ALTER DATABASE ` + db + ` OWNER TO cms_owner`,
		`ALTER SCHEMA public OWNER TO cms_owner`,
		`REVOKE ALL ON SCHEMA public FROM PUBLIC`,
		`GRANT USAGE ON SCHEMA public TO cms_app, cms_auditor_ro, cms_backup`,
	}
	for _, s := range steps {
		if _, err := c.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("bootstrap: %w\n%s", err, s)
		}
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
