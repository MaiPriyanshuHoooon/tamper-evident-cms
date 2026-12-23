package auditor

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed migrations/*.sql
var embedded embed.FS

// Migrations are the changes to the Auditor's own database. They are applied
// with db.Migrate, after Bootstrap.
var Migrations fs.FS = func() fs.FS {
	s, err := fs.Sub(embedded, "migrations")
	if err != nil {
		panic(err) // the folder is embedded at build time; failure is a build fault
	}
	return s
}()

// Bootstrap prepares the Auditor's database. The person installing the Auditor
// server runs it, signed in as the PostgreSQL superuser. It is safe to run again.
//
// It makes cms_owner (nobody signs in as it; it owns the tables), cms_auditor,
// the service account, and cms_auditor_backup, which only reads and makes the
// backup (FR-ADM-05); its rights on the tables come from the migrations. It sets
// no password: that is done with psql's \password.
// No account of the main server may connect to this database (NFR-SEC-02).
func Bootstrap(ctx context.Context, conn *sql.DB) error {
	var name string
	var isMain bool
	err := conn.QueryRowContext(ctx, `SELECT current_database(), to_regclass('public.ledger_blocks') IS NOT NULL`).Scan(&name, &isMain)
	if err != nil {
		return fmt.Errorf("auditor bootstrap: %w", err)
	}
	// The steps below would shut the main server's accounts out of its own database.
	if isMain {
		return errors.New("auditor bootstrap: this is the main server's database; the Auditor needs its own")
	}
	db := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	steps := []string{
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_owner') THEN
				CREATE ROLE cms_owner NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_auditor') THEN
				CREATE ROLE cms_auditor LOGIN;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cms_auditor_backup') THEN
				CREATE ROLE cms_auditor_backup LOGIN;
			END IF;
		END $$`,
		`ALTER ROLE cms_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_auditor NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`ALTER ROLE cms_auditor_backup NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`,
		`REVOKE ALL ON DATABASE ` + db + ` FROM PUBLIC`,
		`GRANT CONNECT ON DATABASE ` + db + ` TO cms_auditor, cms_auditor_backup`,
		`ALTER DATABASE ` + db + ` OWNER TO cms_owner`,
		`ALTER SCHEMA public OWNER TO cms_owner`,
		`REVOKE ALL ON SCHEMA public FROM PUBLIC`,
		`GRANT USAGE ON SCHEMA public TO cms_auditor, cms_auditor_backup`,
		// db.Migrate expects this table.
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version    text PRIMARY KEY,
			alg        text NOT NULL CHECK (alg = 'SHA-256'),
			sha256     text NOT NULL,
			applied_at timestamptz NOT NULL)`,
		`ALTER TABLE schema_migrations OWNER TO cms_owner`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE cms_owner REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC`,
	}
	for _, s := range steps {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("auditor bootstrap: %w\n%s", err, s)
		}
	}
	// A membership made by hand could give an account the owner's power to drop
	// the add-only triggers.
	for _, account := range []string{"cms_auditor", "cms_auditor_backup"} {
		var member bool
		err = conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_auth_members
			WHERE member = (SELECT oid FROM pg_roles WHERE rolname = $1))`, account).Scan(&member)
		if err != nil {
			return fmt.Errorf("auditor bootstrap: check memberships: %w", err)
		}
		if member {
			return fmt.Errorf("auditor bootstrap: %s is a member of another account: revoke it, then run again", account)
		}
	}
	return nil
}
