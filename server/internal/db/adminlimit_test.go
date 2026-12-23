package db_test

// A Super Admin's database account holds few connections, so that it cannot use up those the system needs
// (M7 security audit, A2).

import (
	"context"
	"strconv"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestBootstrap_LimitsTheConnectionsOfAdminAccounts_FR_ADM_03(t *testing.T) {
	_, conn := dbtest.New(t)
	dbtest.LockServer(t)
	const name = "cms_admin_limit_test"
	if _, err := conn.Exec(`CREATE ROLE ` + name + ` LOGIN`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(`DROP ROLE ` + name); err != nil {
			t.Error(err)
		}
	})
	limit := func() (n int) {
		if err := conn.QueryRow(`SELECT rolconnlimit FROM pg_roles WHERE rolname = $1`, name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, c := range []struct{ set, want int }{{-1, 5}, {50, 5}, {2, 2}} {
		if _, err := conn.Exec(`ALTER ROLE ` + name + ` CONNECTION LIMIT ` + strconv.Itoa(c.set)); err != nil {
			t.Fatal(err)
		}
		if err := db.Bootstrap(context.Background(), conn); err != nil {
			t.Fatal(err)
		}
		if got := limit(); got != c.want {
			t.Errorf("limit %d before: %d after, want %d", c.set, got, c.want)
		}
	}
}
