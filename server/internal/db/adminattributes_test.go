package db_test

// A Super Admin's database account sees health figures and nothing else. One that was given more, by a role
// attribute or by a right of its own, makes bootstrap stop (M7 security audit, C2; FR-ADM-02, FR-ADM-03).

import (
	"context"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestBootstrap_RefusesAnAdminAccountWithExtraRights_FR_ADM_02(t *testing.T) {
	for name, extra := range map[string][]string{
		"a superuser":       {`ALTER ROLE %s SUPERUSER`},
		"may create roles":  {`ALTER ROLE %s CREATEROLE`},
		"may create":        {`ALTER ROLE %s CREATEDB`},
		"a right on a row":  {`GRANT SELECT ON schema_migrations TO %s`},
		"owns a table":      {`CREATE TABLE admin_owned (x int)`, `ALTER TABLE admin_owned OWNER TO %s`},
		"may replicate":     {`ALTER ROLE %s REPLICATION`},
		"sees past row law": {`ALTER ROLE %s BYPASSRLS`},
	} {
		t.Run(name, func(t *testing.T) {
			_, super := migrated(t)
			dbtest.LockServer(t) // no other package's bootstrap may see the account
			role := "cms_admin_extra"
			run := func(q string) {
				t.Helper()
				if _, err := super.Exec(strings.ReplaceAll(q, "%s", role)); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			run(`CREATE ROLE %s LOGIN`)
			t.Cleanup(func() {
				for _, q := range []string{`DROP OWNED BY cms_admin_extra`, `DROP ROLE cms_admin_extra`} {
					if _, err := super.Exec(q); err != nil {
						t.Errorf("clean up: %v", err)
					}
				}
			})
			if err := db.Bootstrap(context.Background(), super); err != nil {
				t.Fatalf("an account as the guide makes it: %v", err)
			}
			for _, q := range extra {
				run(q)
			}
			if err := db.Bootstrap(context.Background(), super); err == nil || !strings.Contains(err.Error(), role) {
				t.Fatalf("Bootstrap = %v, want a refusal that names %s", err, role)
			}
		})
	}
}
