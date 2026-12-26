package auth_test

// T8 (second security audit of M4, D-43): the number of a sign-in record goes into
// blocks, so the server's database account cannot choose it.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestSignInRecord_TheApplicationCannotChooseTheNumber_FR_AUTH_04(t *testing.T) {
	super, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	// 9223372036854775807 is the last number: a row there would leave the sequence untouched,
	// and any other chosen number would later make a real sign-in fail.
	for _, q := range []string{
		`INSERT INTO sign_ins (no, user_id, at, ip) OVERRIDING SYSTEM VALUE VALUES (1, 'u-1', now(), '10.0.0.9')`,
		`INSERT INTO sign_ins (no, user_id, at, ip) OVERRIDING SYSTEM VALUE VALUES (9223372036854775807, 'u-1', now(), '10.0.0.9')`,
		`INSERT INTO sign_ins (no, user_id, at, ip) OVERRIDING USER VALUE VALUES (1, 'u-1', now(), '10.0.0.9')`,
		`INSERT INTO sign_ins (no, user_id, at, ip) VALUES (DEFAULT, 'u-1', now(), '10.0.0.9')`,
	} {
		_, err := app.Exec(q)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("err = %v, want permission refused (42501) for %q", err, q)
		}
	}

	// The columns it may fill are those a sign-in needs, and no other.
	var got string
	if err := super.QueryRow(`SELECT coalesce(string_agg(column_name, ',' ORDER BY column_name), '')
		FROM information_schema.column_privileges
		WHERE table_name = 'sign_ins' AND grantee = 'cms_app' AND privilege_type = 'INSERT'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "at,cert_not_after,cert_sha256,ip,user_id" {
		t.Errorf("cms_app may insert into columns %q, want at,cert_not_after,cert_sha256,ip,user_id", got)
	}

	// Signing in still works and the database gives the number.
	_, sess, err := auth.Sessions{DB: app}.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil || sess.SignInNo <= 0 {
		t.Fatalf("Create: number %d, err %v", sess.SignInNo, err)
	}
}
