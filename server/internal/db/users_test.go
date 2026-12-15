package db_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

var roleStrings = []string{"io", "lab_manager", "team_lead", "analyst", "auditor", "super_admin"}

// usersDB returns a migrated database, the app connection, and one ledger block (n = 1).
func usersDB(t *testing.T) (*sql.DB, *sql.DB) {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	code := strings.Repeat("a", 64)
	if _, err := app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	return super, app
}

// insertUser inserts one user; each argument can be varied by a test.
func insertUser(app *sql.DB, id string, role any, certLen int, alg string, lastBlock int64) error {
	_, err := app.Exec(`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
		VALUES ($1, 'Test Officer', $2, decode(repeat('ab', $3::int), 'hex'), $4, true, $5)`, id, role, certLen, alg, lastBlock)
	return err
}

func refusedWith(t *testing.T, err error, code, what string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if err == nil {
		t.Errorf("%s: accepted, want refusal", what)
	} else if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Errorf("%s: refused for the wrong reason: %v (want SQLSTATE %s)", what, err, code)
	}
}

func TestUsers_ColumnsExactly_FR_AUTH_02(t *testing.T) {
	super, _ := usersDB(t)
	rows, err := super.Query(`SELECT column_name, data_type, is_nullable, column_default IS NULL
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'users' ORDER BY ordinal_position`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := [][2]string{
		{"user_id", "text"}, {"name", "text"}, {"role", "text"}, {"cert_sha256", "bytea"},
		{"cert_alg", "text"}, {"active", "boolean"}, {"last_block", "bigint"},
	}
	i := 0
	for rows.Next() {
		var name, typ, nullable string
		var noDefault bool
		if err := rows.Scan(&name, &typ, &nullable, &noDefault); err != nil {
			t.Fatal(err)
		}
		if i >= len(want) {
			t.Errorf("unexpected extra column %s", name)
			i++
			continue
		}
		if name != want[i][0] || typ != want[i][1] {
			t.Errorf("column %d = %s %s, want %s %s", i+1, name, typ, want[i][0], want[i][1])
		}
		if nullable != "NO" {
			t.Errorf("column %s is nullable; every column is NOT NULL", name)
		}
		if !noDefault {
			t.Errorf("column %s has a default; working-copy tables hold nothing that is not in a block (SDS §2.1)", name)
		}
		i++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if i != len(want) {
		t.Errorf("users has %d columns, want %d", i, len(want))
	}
}

func TestUsers_EachRoleAccepted_FR_AUTH_02(t *testing.T) {
	_, app := usersDB(t)
	for i, r := range roleStrings {
		if err := insertUser(app, "u-"+r, r, 32, "SHA-256", 1); err != nil {
			t.Errorf("role %q (user %d): %v", r, i, err)
		}
	}
}

func TestUsers_RoleOutsideSixRefused_FR_AUTH_02(t *testing.T) {
	_, app := usersDB(t)
	for _, r := range []string{"admin", "IO", "", " io", "root"} {
		refusedWith(t, insertUser(app, "u-bad", r, 32, "SHA-256", 1), "23514", "role "+r)
	}
	refusedWith(t, insertUser(app, "u-null", nil, 32, "SHA-256", 1), "23502", "NULL role")
}

func TestUsers_OneUserOneRole_FR_AUTH_02(t *testing.T) {
	_, app := usersDB(t)
	if err := insertUser(app, "u-1", "io", 32, "SHA-256", 1); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, insertUser(app, "u-1", "analyst", 32, "SHA-256", 1), "23505", "second row for the same user_id")
}

func TestUsers_CertificateHashChecked_FR_AUTH_02(t *testing.T) {
	_, app := usersDB(t)
	for _, n := range []int{0, 31, 33} {
		refusedWith(t, insertUser(app, "u-len", "io", n, "SHA-256", 1), "23514", "cert_sha256 length")
	}
	for _, a := range []string{"SHA-1", "sha-256", "MD5", ""} {
		refusedWith(t, insertUser(app, "u-alg", "io", 32, a, 1), "23514", "cert_alg "+a)
	}
}

func TestUsers_LastBlockMustExist_FR_AUTH_02(t *testing.T) {
	_, app := usersDB(t)
	refusedWith(t, insertUser(app, "u-nb", "io", 32, "SHA-256", 99), "23503", "last_block with no such block")
	if err := insertUser(app, "u-ok", "io", 32, "SHA-256", 1); err != nil {
		t.Errorf("last_block referring to an existing block: %v", err)
	}
}

func TestUsers_Rights_FR_AUTH_02(t *testing.T) {
	super, _ := usersDB(t)
	rights := map[string]string{"cms_app": "INSERT,SELECT,UPDATE", "cms_auditor_ro": "SELECT", "cms_backup": "SELECT"}
	for who, want := range rights {
		var got string
		err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants WHERE table_name = 'users' AND grantee = $1`, who).Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on users: rights %q, want %q", who, got, want)
		}
	}
	var public int
	if err := super.QueryRow(`SELECT count(*) FROM information_schema.role_table_grants WHERE table_name = 'users' AND grantee = 'PUBLIC'`).Scan(&public); err != nil {
		t.Fatal(err)
	}
	if public != 0 {
		t.Errorf("PUBLIC holds %d rights on users, want none", public)
	}
}
