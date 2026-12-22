package auth_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// sessionDB returns a migrated database (admin and cms_app connections) with one ledger block (n = 1).
func sessionDB(t *testing.T) (*sql.DB, *sql.DB) {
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

func addUser(t *testing.T, app *sql.DB, id, role string, active bool) {
	t.Helper()
	_, err := app.Exec(`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
		VALUES ($1, 'Test Officer', $2, decode(repeat('ab', 32), 'hex'), 'SHA-256', $3, 1)`, id, role, active)
	if err != nil {
		t.Fatal(err)
	}
}

var sessNow = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func TestSessions_CreateReturnsToken_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	s := auth.Sessions{DB: app}
	token, sess, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token must be 32 random bytes in base64url without padding: len %d, err %v", len(raw), err)
	}
	if sess.UserID != "u-1" || sess.Role != auth.Analyst || sess.CSRF == "" {
		t.Errorf("session = %+v", sess)
	}
}

func TestSessions_TokenNeverStored_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "io", true)
	token, sess, err := auth.Sessions{DB: app}.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte(token))
	var got []byte
	if err := app.QueryRow(`SELECT id_hash FROM sessions`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want[:]) {
		t.Errorf("id_hash is not SHA-256 of the token")
	}
	var anywhere bool
	if err := app.QueryRow(`SELECT bool_or(s::text LIKE '%' || $1 || '%') FROM sessions s`, token).Scan(&anywhere); err != nil {
		t.Fatal(err)
	}
	if anywhere {
		t.Error("the token text appears in a sessions row")
	}
	if sess.CSRF == token {
		t.Error("the CSRF value must differ from the token")
	}
}

func TestSessions_TwoCreatesDiffer_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "io", true)
	s := auth.Sessions{DB: app}
	t1, s1, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	t2, s2, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	if t1 == t2 {
		t.Error("two sessions share a token")
	}
	if s1.CSRF == s2.CSRF {
		t.Error("two sessions share a CSRF value")
	}
}

func TestSessions_CreateRefusesUnknownOrInactiveUser_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-off", "io", false)
	s := auth.Sessions{DB: app}
	for _, id := range []string{"u-missing", "u-off"} {
		if tok, _, err := s.Create(context.Background(), id, "10.0.0.5", sessNow); err == nil || tok != "" {
			t.Errorf("Create for %s: token %q, err %v; want refusal", id, tok, err)
		}
	}
	var n int
	if err := app.QueryRow(`SELECT count(*) FROM sessions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d session rows after refused Creates", n)
	}
}

func TestSessions_LookupFindsSession_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "lab_manager", true)
	s := auth.Sessions{DB: app}
	token, created, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	later := sessNow.Add(5 * time.Minute)
	got, err := s.Lookup(context.Background(), token, later)
	if err != nil {
		t.Fatal(err)
	}
	if got != created {
		t.Errorf("Lookup = %+v, want %+v", got, created)
	}
	var seen time.Time
	if err := app.QueryRow(`SELECT last_seen FROM sessions`).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if !seen.Equal(later) {
		t.Errorf("last_seen = %v, want %v", seen, later)
	}
}

func TestSessions_UnknownTokenRefused_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	s := auth.Sessions{DB: app}
	for _, tok := range []string{"", "nope", base64.RawURLEncoding.EncodeToString(make([]byte, 32))} {
		if _, err := s.Lookup(context.Background(), tok, sessNow); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("Lookup(%q) err = %v, want ErrNoSession", tok, err)
		}
	}
}

func TestSessions_LookupAfterEndRefused_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "io", true)
	s := auth.Sessions{DB: app}
	token, _, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.End(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Lookup(context.Background(), token, sessNow); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after End err = %v, want ErrNoSession", err)
	}
	var n int
	if err := app.QueryRow(`SELECT count(*) FROM sessions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("End left %d rows", n)
	}
}

func TestSessions_RoleChangeSeenAtOnce_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	s := auth.Sessions{DB: app}
	token, _, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Exec(`UPDATE users SET role = 'auditor' WHERE user_id = 'u-1'`); err != nil {
		t.Fatal(err)
	}
	got, err := s.Lookup(context.Background(), token, sessNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Role != auth.Auditor {
		t.Errorf("role = %q after change, want auditor", got.Role)
	}
}

func TestSessions_InactiveUserRefused_FR_AUTH_03(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "io", true)
	s := auth.Sessions{DB: app}
	token, _, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Exec(`UPDATE users SET active = false WHERE user_id = 'u-1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Lookup(context.Background(), token, sessNow); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup for inactive user err = %v, want ErrNoSession", err)
	}
}

func TestSessions_ColumnsNoDefaults_FR_AUTH_03(t *testing.T) {
	super, _ := sessionDB(t)
	rows, err := super.Query(`SELECT column_name, data_type, column_default IS NULL
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'sessions' ORDER BY ordinal_position`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := [][2]string{
		{"id_hash", "bytea"}, {"user_id", "text"}, {"created", "timestamp with time zone"},
		{"last_seen", "timestamp with time zone"}, {"ip", "text"}, {"csrf", "text"}, {"sign_in", "bigint"},
	}
	i := 0
	for rows.Next() {
		var name, typ string
		var noDefault bool
		if err := rows.Scan(&name, &typ, &noDefault); err != nil {
			t.Fatal(err)
		}
		if i < len(want) && (name != want[i][0] || typ != want[i][1]) {
			t.Errorf("column %d = %s %s, want %s %s", i+1, name, typ, want[i][0], want[i][1])
		}
		if !noDefault {
			t.Errorf("column %s has a default (SDS §2.1)", name)
		}
		i++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if i != len(want) {
		t.Errorf("sessions has %d columns, want %d", i, len(want))
	}
}

func TestSessions_Rights_FR_AUTH_03(t *testing.T) {
	super, _ := sessionDB(t)
	rights := map[string]string{"cms_app": "DELETE,INSERT,SELECT,UPDATE", "cms_auditor_ro": "", "cms_backup": "", "PUBLIC": ""}
	for who, want := range rights {
		var got string
		err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants WHERE table_name = 'sessions' AND grantee = $1`, who).Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on sessions: rights %q, want %q", who, got, want)
		}
	}
	var exists bool
	if err := super.QueryRow(`SELECT to_regclass('public.sessions') IS NOT NULL`).Scan(&exists); err != nil || !exists {
		t.Errorf("sessions table missing (err %v)", err)
	}
}

// ---------- S3 / D-11: sessions expire ----------

func TestSessionLifetimes_D11(t *testing.T) {
	if auth.SessionMaxAge != 12*time.Hour {
		t.Errorf("SessionMaxAge = %v, want 12h", auth.SessionMaxAge)
	}
	if auth.SessionIdle != 2*time.Hour {
		t.Errorf("SessionIdle = %v, want 2h", auth.SessionIdle)
	}
}

func lastSeen(t *testing.T, app *sql.DB) time.Time {
	t.Helper()
	var ls time.Time
	if err := app.QueryRow(`SELECT last_seen FROM sessions`).Scan(&ls); err != nil {
		t.Fatal(err)
	}
	return ls.UTC()
}

func newSession(t *testing.T) (auth.Sessions, *sql.DB, string) {
	t.Helper()
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	s := auth.Sessions{DB: app}
	token, _, err := s.Create(context.Background(), "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	return s, app, token
}

func TestSessions_AbsoluteLifetimeEvenIfActive_FR_AUTH_03(t *testing.T) {
	s, _, token := newSession(t)
	for h := 1; h <= 11; h++ { // used every hour, so never idle
		if _, err := s.Lookup(context.Background(), token, sessNow.Add(time.Duration(h)*time.Hour)); err != nil {
			t.Fatalf("Lookup at %dh: %v", h, err)
		}
	}
	if _, err := s.Lookup(context.Background(), token, sessNow.Add(12*time.Hour+time.Minute)); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after 12h err = %v, want ErrNoSession", err)
	}
}

func TestSessions_IdleTooLongRefused_FR_AUTH_03(t *testing.T) {
	s, _, token := newSession(t)
	if _, err := s.Lookup(context.Background(), token, sessNow.Add(2*time.Hour+time.Minute)); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after 2h idle err = %v, want ErrNoSession", err)
	}
}

func TestSessions_JustInsideIdleAcceptedAndRefreshed_FR_AUTH_03(t *testing.T) {
	s, app, token := newSession(t)
	at := sessNow.Add(time.Hour + 59*time.Minute)
	if _, err := s.Lookup(context.Background(), token, at); err != nil {
		t.Fatalf("Lookup at 1h59m idle: %v", err)
	}
	if got := lastSeen(t, app); !got.Equal(at) {
		t.Errorf("last_seen = %v, want %v", got, at)
	}
	// Only the refresh makes a second 1h59m gap acceptable (3h58m after creation).
	if _, err := s.Lookup(context.Background(), token, at.Add(time.Hour+59*time.Minute)); err != nil {
		t.Errorf("Lookup 1h59m after the refresh: %v", err)
	}
}

func TestSessions_ExpiredSessionNotRefreshedByLookup_FR_AUTH_03(t *testing.T) {
	s, app, token := newSession(t)
	if _, err := s.Lookup(context.Background(), token, sessNow.Add(2*time.Hour+30*time.Minute)); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("err = %v, want ErrNoSession", err)
	}
	if got := lastSeen(t, app); !got.Equal(sessNow) {
		t.Errorf("a refused Lookup moved last_seen to %v", got)
	}
	// If the refused Lookup had refreshed last_seen, this one would be accepted.
	if _, err := s.Lookup(context.Background(), token, sessNow.Add(4*time.Hour)); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("expired session usable after a refresh attempt: err = %v", err)
	}
}
