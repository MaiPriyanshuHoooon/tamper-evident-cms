package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// healthFunction gives the four health figures that a Super Admin may see (FR-ADM-03, SDS §2.7); %s is the name
// of the system's database as a quoted literal. It runs with the rights of its owner, the superuser, so that the
// caller needs no right that would show more. Its search_path is fixed with pg_temp last, so that no temporary
// object of the caller can stand in for anything it reads.
const healthFunction = `CREATE OR REPLACE FUNCTION public.cms_health() RETURNS TABLE (name text, value bigint)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $f$
SELECT 'database_bytes', pg_catalog.pg_database_size(d.oid) FROM pg_catalog.pg_database d WHERE d.datname = %s
UNION ALL SELECT 'connections', pg_catalog.count(*) FROM pg_catalog.pg_stat_activity a WHERE a.backend_type = 'client backend'
UNION ALL SELECT 'connections_limit', pg_catalog.current_setting('max_connections')::bigint
UNION ALL SELECT 'uptime_seconds', EXTRACT(epoch FROM pg_catalog.now() - pg_catalog.pg_postmaster_start_time())::bigint
$f$`

// BootstrapHealth is the second part of an installation, after Bootstrap. conn is signed in as the superuser on
// the database "postgres" of the same server, the only one a Super Admin's account connects to; system is the name
// of the system's database. It makes cms_health() for the role cms_health alone, and takes pg_monitor away from
// every Super Admin account: that role also shows the statements of other sessions, which can hold case data. It
// is safe to run again.
func BootstrapHealth(ctx context.Context, conn *sql.DB, system string) (err error) {
	c, err := conn.Conn(ctx)
	if err != nil {
		return fmt.Errorf("bootstrap: health figures: %w", err)
	}
	// Closing the session releases its lock; it is never pooled.
	defer func() { err = errors.Join(err, discard(c)) }()

	var here, literal string
	if err := c.QueryRowContext(ctx, `SELECT current_database(), quote_literal($1::text)`, system).Scan(&here, &literal); err != nil {
		return fmt.Errorf("bootstrap: health figures: %w", err)
	}
	if here != "postgres" || system == "postgres" {
		return errors.New(`bootstrap: the system needs its own database, not "postgres", which is where the health figures are`)
	}
	steps := []string{
		`SELECT pg_advisory_lock(hashtext('cms health'))`,
		fmt.Sprintf(healthFunction, literal),
		`REVOKE ALL ON FUNCTION public.cms_health() FROM PUBLIC`,
		`GRANT USAGE ON SCHEMA public TO cms_health`,
		`GRANT EXECUTE ON FUNCTION public.cms_health() TO cms_health`,
		`DO $$
		DECLARE m record;
		BEGIN
			FOR m IN SELECT u.rolname AS member, g.rolname AS grantor FROM pg_auth_members a
				JOIN pg_roles r ON r.oid = a.roleid JOIN pg_roles u ON u.oid = a.member JOIN pg_roles g ON g.oid = a.grantor
				WHERE r.rolname = 'pg_monitor' AND u.rolname LIKE 'cms\_admin\_%'
			LOOP
				EXECUTE format('REVOKE pg_monitor FROM %I GRANTED BY %I', m.member, m.grantor);
			END LOOP;
		END $$`,
	}
	for _, s := range steps {
		if _, err := c.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("bootstrap: health figures: %w\n%s", err, s)
		}
	}
	return nil
}
