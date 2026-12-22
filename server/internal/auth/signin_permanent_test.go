package auth_test

import (
	"context"
	"database/sql"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// S6 (docs/08-reviews/M4-workflow.md): a session action stores a sign-in record number in its block, so every
// sign-in leaves a permanent row (migration 0016):
//
//	sign_ins(no bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id text NOT NULL REFERENCES users,
//	         at timestamptz NOT NULL, ip text NOT NULL)      add-only
//	sessions.sign_in bigint NOT NULL REFERENCES sign_ins(no)
//
// auth.Session.SignInNo is that number, and
// auth.CheckSignIn(ctx, q, no, userID, at) is nil only if no is a sign-in of userID that is live at the time at:
// its session still exists, was created at or before at, and is inside SessionMaxAge and SessionIdle at at.
// Otherwise it returns an error for which errors.Is(err, auth.ErrNoSignIn) holds.

type signInRow struct {
	no     int64
	userID string
	at     time.Time
	ip     string
}

func signInRows(t *testing.T, q *sql.DB) []signInRow {
	t.Helper()
	rows, err := q.Query(`SELECT no, user_id, at, ip FROM sign_ins ORDER BY no`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []signInRow
	for rows.Next() {
		var r signInRow
		if err := rows.Scan(&r.no, &r.userID, &r.at, &r.ip); err != nil {
			t.Fatal(err)
		}
		r.at = r.at.UTC()
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAuthenticate_LeavesAPermanentSignInRecord_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	token, sess, err := f.authenticate("u-1")
	if err != nil {
		t.Fatal(err)
	}
	want := signInRow{no: sess.SignInNo, userID: "u-1", at: f.now.UTC(), ip: recIP}
	got := signInRows(t, f.app)
	if sess.SignInNo <= 0 || len(got) != 1 || got[0] != want {
		t.Fatalf("sign_ins = %+v, session number %d, want one row %+v", got, sess.SignInNo, want)
	}
	var linked int64
	if err := f.app.QueryRow(`SELECT sign_in FROM sessions`).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if linked != sess.SignInNo {
		t.Errorf("sessions.sign_in = %d, want %d", linked, sess.SignInNo)
	}
	s := auth.Sessions{DB: f.app}
	looked, err := s.Lookup(context.Background(), token, f.now)
	if err != nil || looked.SignInNo != sess.SignInNo {
		t.Errorf("Lookup: number %d, err %v; want %d", looked.SignInNo, err, sess.SignInNo)
	}
	if err := s.End(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if got := signInRows(t, f.app); len(got) != 1 || got[0] != want {
		t.Errorf("after sign-out sign_ins = %+v, want the row unchanged", got)
	}
}

func TestSignInRecord_NumberNeverReused_FR_AUTH_04(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	s := auth.Sessions{DB: app}
	ctx := context.Background()
	var last int64
	for i := 0; i < 3; i++ {
		token, sess, err := s.Create(ctx, "u-1", "10.0.0.5", sessNow)
		if err != nil {
			t.Fatal(err)
		}
		if sess.SignInNo <= last {
			t.Fatalf("sign-in number %d after %d: must rise, also after a sign-out", sess.SignInNo, last)
		}
		last = sess.SignInNo
		if err := s.End(ctx, token); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(signInRows(t, app)); n != 3 {
		t.Errorf("%d sign-in records, want 3", n)
	}
}

func TestSignInRecord_NoneForARefusedSignIn_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	f.attempt.Password = "Wrong-Pw-0000!"
	if _, _, err := f.authenticate("u-1"); !errors.Is(err, auth.ErrSignInRefused) {
		t.Fatalf("err = %v", err)
	}
	if got := signInRows(t, f.app); len(got) != 0 {
		t.Errorf("sign_ins after a refusal: %+v", got)
	}
}

func TestSignInRecord_AddOnly_FR_LED_03(t *testing.T) {
	super, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	if _, _, err := (auth.Sessions{DB: app}).Create(context.Background(), "u-1", "10.0.0.5", sessNow); err != nil {
		t.Fatal(err)
	}
	before := signInRows(t, app)
	for _, q := range []string{
		`UPDATE sign_ins SET ip = '10.9.9.9'`,
		`DELETE FROM sign_ins`,
		`TRUNCATE sign_ins CASCADE`,
	} {
		if _, err := app.Exec(q); err == nil {
			t.Errorf("cms_app ran %q", q)
		}
		if _, err := super.Exec(q); err == nil {
			t.Errorf("the owner's triggers did not refuse %q", q)
		}
	}
	if got := signInRows(t, app); len(got) != 1 || len(before) != 1 || got[0] != before[0] {
		t.Errorf("sign_ins changed: %+v, was %+v", got, before)
	}
	// cms_app inserts into named columns only, so it holds no INSERT on the table (signin_number_test.go).
	for who, want := range map[string]string{"cms_app": "SELECT", "cms_auditor_ro": "SELECT", "cms_backup": "SELECT", "PUBLIC": ""} {
		var got string
		if err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants WHERE table_name = 'sign_ins' AND grantee = $1`, who).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on sign_ins: rights %q, want %q", who, got, want)
		}
	}
	var identity string
	if err := super.QueryRow(`SELECT coalesce(identity_generation, '') FROM information_schema.columns
		WHERE table_name = 'sign_ins' AND column_name = 'no'`).Scan(&identity); err != nil || identity != "ALWAYS" {
		t.Errorf("sign_ins.no identity = %q (err %v), want ALWAYS", identity, err)
	}
	// The application cannot wind the numbering back.
	if _, err := app.Exec(`SELECT setval(pg_get_serial_sequence('sign_ins', 'no'), 1, false)`); err == nil {
		t.Error("cms_app reset the sign-in numbering")
	}
}

func TestCheckSignIn_OnlyALiveSignInOfThatUser_FR_AUTH_04(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	addUser(t, app, "u-2", "io", true)
	s := auth.Sessions{DB: app}
	ctx := context.Background()
	create := func(user string) (string, int64) {
		t.Helper()
		token, sess, err := s.Create(ctx, user, "10.0.0.5", sessNow)
		if err != nil {
			t.Fatal(err)
		}
		return token, sess.SignInNo
	}
	_, live := create("u-1")
	_, other := create("u-2")
	endedToken, ended := create("u-1")
	if err := s.End(ctx, endedToken); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		no   int64
		user string
		at   time.Duration // from the sign-in
		ok   bool
	}{
		{"live", live, "u-1", time.Minute, true},
		{"at the moment of sign-in", live, "u-1", 0, true},
		{"at the idle limit", live, "u-1", auth.SessionIdle, true},
		{"past the idle limit", live, "u-1", auth.SessionIdle + time.Second, false},
		{"before the sign-in", live, "u-1", -time.Second, false},
		{"another user's number", other, "u-1", time.Minute, false},
		{"signed out", ended, "u-1", time.Minute, false},
		{"no such number", 999999, "u-1", time.Minute, false},
		{"zero", 0, "u-1", time.Minute, false},
		{"negative", -1, "u-1", time.Minute, false},
		{"unknown user", live, "nobody", time.Minute, false},
	} {
		err := auth.CheckSignIn(ctx, app, c.no, c.user, sessNow.Add(c.at))
		if c.ok && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if !c.ok && !errors.Is(err, auth.ErrNoSignIn) {
			t.Errorf("%s: err = %v, want ErrNoSignIn", c.name, err)
		}
	}
}

// The absolute limit, inside a transaction as workflow.Apply calls it; the check is not a use of the session.
func TestCheckSignIn_AbsoluteLifetimeAndReadOnly_FR_AUTH_04(t *testing.T) {
	_, app := sessionDB(t)
	addUser(t, app, "u-1", "analyst", true)
	s := auth.Sessions{DB: app}
	ctx := context.Background()
	token, sess, err := s.Create(ctx, "u-1", "10.0.0.5", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	for h := 1; h <= 12; h++ { // used every hour, so never idle
		if _, err := s.Lookup(ctx, token, sessNow.Add(time.Duration(h)*time.Hour)); err != nil {
			t.Fatalf("Lookup at %dh: %v", h, err)
		}
	}
	tx, err := app.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := auth.CheckSignIn(ctx, tx, sess.SignInNo, "u-1", sessNow.Add(auth.SessionMaxAge)); err != nil {
		t.Errorf("at the age limit: %v", err)
	}
	if err := auth.CheckSignIn(ctx, tx, sess.SignInNo, "u-1", sessNow.Add(auth.SessionMaxAge+time.Second)); !errors.Is(err, auth.ErrNoSignIn) {
		t.Errorf("past the age limit: err = %v, want ErrNoSignIn", err)
	}
	var seen time.Time
	if err := tx.QueryRow(`SELECT last_seen FROM sessions`).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if !seen.Equal(sessNow.Add(12 * time.Hour)) {
		t.Errorf("CheckSignIn moved last_seen to %v", seen)
	}
}

// An unknown user costs the same work as a wrong password: the Argon2id check runs (64 MiB, ADR-016), so
// timing does not tell which user IDs exist. Measured as memory allocated, not wall-clock time.
func TestAuthenticate_UnknownUserRunsThePasswordCheck_FR_AUTH_01(t *testing.T) {
	f := newRecFixture(t)
	f.attempt.Password = "Wrong-Pw-0000!"
	allocated := func(user string) uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, _, err := f.authenticate(user)
		runtime.ReadMemStats(&after)
		if !errors.Is(err, auth.ErrSignInRefused) {
			t.Fatalf("%s: err = %v", user, err)
		}
		return after.TotalAlloc - before.TotalAlloc
	}
	const argonBytes = 64 << 20
	if n := allocated("u-1"); n < argonBytes {
		t.Fatalf("control: a wrong password allocated %d bytes", n)
	}
	if n := allocated("nobody"); n < argonBytes {
		t.Errorf("an unknown user allocated %d bytes, want at least %d: no password check ran", n, argonBytes)
	}
}

// An inactive user costs the same work too, so timing does not tell that the account exists.
func TestAuthenticate_InactiveUserRunsThePasswordCheck_FR_AUTH_01(t *testing.T) {
	f := newRecFixture(t)
	if _, err := f.super.Exec(`UPDATE users SET active = false WHERE user_id = 'u-1'`); err != nil {
		t.Fatal(err)
	}
	for _, pw := range []string{siPassword, "Wrong-Pw-0000!"} {
		f.attempt.Password = pw
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, _, err := f.authenticate("u-1")
		runtime.ReadMemStats(&after)
		if !errors.Is(err, auth.ErrSignInRefused) || auth.Reason(err) != "inactive" {
			t.Fatalf("err %v reason %q, want refused inactive", err, auth.Reason(err))
		}
		if n := after.TotalAlloc - before.TotalAlloc; n < 64<<20 {
			t.Errorf("%d bytes allocated, want at least %d: no password check ran", n, 64<<20)
		}
	}
}
