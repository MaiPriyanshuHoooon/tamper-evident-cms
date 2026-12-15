// Package dbtest gives each test its own empty PostgreSQL database.
//
// The server is named by CMS_TEST_DB_URL, an admin URL printed by
// tools/test-db.sh start (make test sets it). Without it the test fails: a
// database test that silently skips would hide a broken rule.
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
)

// AdminURL returns the test server's admin URL, or fails the test.
func AdminURL(t testing.TB) string {
	t.Helper()
	u := os.Getenv("CMS_TEST_DB_URL")
	if u == "" {
		t.Fatal("CMS_TEST_DB_URL is not set: run the tests with `make test`, or set it from `tools/test-db.sh start`")
	}
	return u
}

// New creates an empty database, prepared as at installation (db.Bootstrap),
// returns its URL and a connection to it as the admin account, and drops it
// when the test ends.
func New(t testing.TB) (string, *sql.DB) {
	t.Helper()
	admin := AdminURL(t)
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := "cms_test_" + hex.EncodeToString(b)

	adm, err := sql.Open("pgx", admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { adm.Close() })
	if _, err := adm.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := adm.Exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Errorf("drop test database %s: %v", name, err)
		}
	})

	u := WithDatabase(t, admin, name)
	conn, err := sql.Open("pgx", u)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Bootstrap(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	return u, conn
}

// WithDatabase returns raw with its database name replaced.
func WithDatabase(t testing.TB, raw, name string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// As returns a connection to the database at raw, signed in as user.
// The test server trusts local sign-ins, so no password is needed; whether the
// account may sign in at all is still PostgreSQL's decision (LOGIN / NOLOGIN).
func As(t testing.TB, raw, user string) *sql.DB {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	u.User = url.User(user)
	conn, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
