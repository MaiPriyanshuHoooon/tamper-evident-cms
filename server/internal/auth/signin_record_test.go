package auth_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

var recKey = [32]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}

const recIP = "10.0.0.5"

type recFixture struct {
	super, app *sql.DB
	secrets    auth.Secrets
	off        officer
	roots      *x509.CertPool
	attempt    auth.Attempt
	now        time.Time
}

// newRecFixture builds a migrated database with active user "u-1" (analyst),
// stored credentials, and an attempt that passes every factor.
func newRecFixture(t *testing.T) recFixture {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	if _, err := app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + strings.Repeat("a", 64) + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	ca := newCA(t, "Test CA")
	off := ca.good(t, "ec")
	fpr := fp(off.cert)
	if _, err := app.Exec(`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
		VALUES ('u-1', 'Test Officer', 'analyst', $1, 'SHA-256', true, 1)`, fpr[:]); err != nil {
		t.Fatal(err)
	}
	// Sign-in needs the issuer's newest revocation list (M2 audit S4).
	if _, err := (&auth.RevocationLists{DB: app}).Store(context.Background(), ca.crl(t, testNow.Add(-time.Hour), 1)); err != nil {
		t.Fatal(err)
	}
	s := auth.Secrets{Key: recKey}
	if err := s.SetCredentials(context.Background(), app, "u-1", siPassword, []byte(siSecretS)); err != nil {
		t.Fatal(err)
	}
	return recFixture{
		super: super, app: app, secrets: s, off: off, roots: ca.pool(), now: testNow,
		attempt: auth.Attempt{
			Password: siPassword, Code: auth.TOTPCode([]byte(siSecretS), testNow),
			Chain: []*x509.Certificate{off.cert}, Challenge: siChallenge, ChallengeSig: off.sign(t, siChallenge),
		},
	}
}

func (f recFixture) authenticate(userID string) (string, auth.Session, error) {
	return f.secrets.Authenticate(context.Background(), f.app, userID, f.attempt, siChallenge, recIP, f.roots, f.now)
}

func (f recFixture) events(t *testing.T) [][]byte {
	t.Helper()
	rows, err := f.app.Query(`SELECT event FROM audit_queue ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

func (f recFixture) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := f.app.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAuthenticate_SuccessCreatesSessionAndEvent_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	token, sess, err := f.authenticate("u-1")
	if err != nil {
		t.Fatal(err)
	}
	if sess.UserID != "u-1" || sess.Role != auth.Analyst || token == "" {
		t.Fatalf("session = %+v", sess)
	}
	looked, err := auth.Sessions{DB: f.app}.Lookup(context.Background(), token, f.now)
	if err != nil || looked.UserID != "u-1" {
		t.Fatalf("token does not work: %+v, %v", looked, err)
	}
	var step int64
	if err := f.app.QueryRow(`SELECT totp_last_step FROM user_secrets WHERE user_id = 'u-1'`).Scan(&step); err != nil {
		t.Fatal(err)
	}
	if step != f.now.Unix()/30 {
		t.Errorf("totp_last_step = %d, want %d", step, f.now.Unix()/30)
	}
	// Expected bytes written by hand: canonical JSON of the SDS §2.5 columns.
	want := `{"action":"signin","ip":"10.0.0.5","result":"ok","role":"analyst","target":"","time":"2026-06-01T12:00:00Z","user_id":"u-1"}`
	ev := f.events(t)
	if len(ev) != 1 || string(ev[0]) != want {
		t.Fatalf("events %q\nwant   %q", ev, want)
	}
}

func TestAuthenticate_ReplayedCodeRefused_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	if _, _, err := f.authenticate("u-1"); err != nil {
		t.Fatal(err)
	}
	_, _, err := f.authenticate("u-1")
	if !errors.Is(err, auth.ErrSignInRefused) || auth.Reason(err) != "code" {
		t.Fatalf("replay: err %v reason %q, want refused code", err, auth.Reason(err))
	}
	ev := f.events(t)
	if len(ev) != 2 || !bytes.Contains(ev[1], []byte(`"result":"refused:code"`)) {
		t.Fatalf("events %q", ev)
	}
	if n := f.count(t, "sessions"); n != 1 {
		t.Errorf("%d sessions, want 1", n)
	}
}

func TestAuthenticate_EachFailureQueuedOnce_FR_AUTH_04(t *testing.T) {
	other := newCA(t, "Rogue CA")
	rogue := other.good(t, "ec")
	cases := []struct {
		name, reason, role string
		user               string
		mod                func(t *testing.T, f *recFixture)
	}{
		{"wrong password", "password", "analyst", "u-1", func(t *testing.T, f *recFixture) { f.attempt.Password = "Wrong-Pw-0000!" }},
		{"wrong code", "code", "analyst", "u-1", func(t *testing.T, f *recFixture) { f.attempt.Code = "000000" }},
		{"untrusted certificate", "certificate", "analyst", "u-1", func(t *testing.T, f *recFixture) {
			f.attempt.Chain = []*x509.Certificate{rogue.cert}
		}},
		{"wrong signature", "signature", "analyst", "u-1", func(t *testing.T, f *recFixture) {
			f.attempt.ChallengeSig = f.off.sign(t, []byte("another challenge"))
		}},
		{"inactive user", "inactive", "analyst", "u-1", func(t *testing.T, f *recFixture) {
			if _, err := f.super.Exec(`UPDATE users SET active = false WHERE user_id = 'u-1'`); err != nil {
				t.Fatal(err)
			}
		}},
		{"unknown user", "password", "", "Sup3r-Secret-Typed-In-The-ID-Box", func(t *testing.T, f *recFixture) {}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newRecFixture(t)
			c.mod(t, &f)
			token, _, err := f.authenticate(c.user)
			if err == nil || token != "" {
				t.Fatalf("sign-in succeeded (token %q)", token)
			}
			if !errors.Is(err, auth.ErrSignInRefused) || auth.Reason(err) != c.reason {
				t.Fatalf("err %v reason %q, want refused %q", err, auth.Reason(err), c.reason)
			}
			ev := f.events(t)
			if len(ev) != 1 {
				t.Fatalf("%d events queued, want 1", len(ev))
			}
			want := `{"action":"signin","ip":"10.0.0.5","result":"refused:` + c.reason +
				`","role":"` + c.role + `","target":"","time":"2026-06-01T12:00:00Z","user_id":"` + c.user + `"}`
			if c.name == "unknown user" {
				// S11: what was typed is not recorded, because people type passwords there.
				want = strings.Replace(want, `"user_id":"`+c.user+`"`, `"user_id":"unknown"`, 1)
			}
			if string(ev[0]) != want {
				t.Errorf("event %q\nwant  %q", ev[0], want)
			}
			if n := f.count(t, "sessions"); n != 0 {
				t.Errorf("%d session rows after a refusal", n)
			}
			var step int64
			if c.user == "u-1" {
				if err := f.app.QueryRow(`SELECT totp_last_step FROM user_secrets WHERE user_id = 'u-1'`).Scan(&step); err != nil {
					t.Fatal(err)
				}
				if step != 0 {
					t.Errorf("totp_last_step = %d after a refusal", step)
				}
			}
		})
	}
}

func TestAuthenticate_NoSecretsInEventsOrStore_NFR_SEC_01(t *testing.T) {
	f := newRecFixture(t)
	wrong := "Wrong-Pw-0000!"
	f.attempt.Password = wrong
	if _, _, err := f.authenticate("u-1"); err == nil {
		t.Fatal("wrong password accepted")
	}
	f.attempt.Password = siPassword
	f.attempt.Code = "424242"
	if _, _, err := f.authenticate("u-1"); err == nil {
		t.Fatal("wrong code accepted")
	}
	f.attempt.Code = auth.TOTPCode([]byte(siSecretS), f.now)
	if _, _, err := f.authenticate("u-1"); err != nil {
		t.Fatal(err)
	}
	secrets := [][]byte{[]byte(siPassword), []byte(wrong), []byte("424242"), []byte(f.attempt.Code), []byte(siSecretS)}
	ev := f.events(t)
	if len(ev) != 3 {
		t.Fatalf("%d events, want 3", len(ev))
	}
	for i, e := range ev {
		for _, s := range secrets {
			if bytes.Contains(e, s) {
				t.Errorf("event %d contains a secret: %q", i, e)
			}
		}
	}
	var hash string
	var enc []byte
	if err := f.app.QueryRow(`SELECT password_hash, totp_enc FROM user_secrets WHERE user_id = 'u-1'`).Scan(&hash, &enc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hash, siPassword) {
		t.Error("password_hash contains the password")
	}
	if len(enc) == 0 || bytes.Contains(enc, []byte(siSecretS)) {
		t.Error("totp_enc is empty or contains the plain TOTP secret")
	}
	if len(enc) < 12+len(siSecretS)+16 {
		t.Errorf("totp_enc is %d bytes, want nonce(12) || ciphertext || tag(16)", len(enc))
	}
}

func TestSetCredentials_EncryptsFreshlyEachTime_NFR_SEC_01(t *testing.T) {
	f := newRecFixture(t)
	var first []byte
	if err := f.app.QueryRow(`SELECT totp_enc FROM user_secrets WHERE user_id = 'u-1'`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.SetCredentials(context.Background(), f.app, "u-1", siPassword, []byte(siSecretS)); err != nil {
		t.Fatal(err)
	}
	var second []byte
	if err := f.app.QueryRow(`SELECT totp_enc FROM user_secrets WHERE user_id = 'u-1'`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, second) {
		t.Error("same nonce and ciphertext twice: each encryption needs a fresh random nonce")
	}
}

func TestSetCredentials_ReplacesEarlierRow_FR_AUTH_04(t *testing.T) {
	f := newRecFixture(t)
	if err := f.secrets.SetCredentials(context.Background(), f.app, "u-1", "New-Pw-1111!", []byte(siSecretS)); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "user_secrets"); n != 1 {
		t.Fatalf("%d user_secrets rows, want 1", n)
	}
	_, _, err := f.authenticate("u-1")
	if auth.Reason(err) != "password" {
		t.Fatalf("old password: err %v, want refused password", err)
	}
	f.attempt.Password = "New-Pw-1111!"
	if _, _, err := f.authenticate("u-1"); err != nil {
		t.Fatalf("new password refused: %v", err)
	}
}

func TestUserSecrets_TableRights_NFR_SEC_01(t *testing.T) {
	f := newRecFixture(t)
	cases := []struct {
		role, priv string
		want       bool
	}{
		{"cms_app", "SELECT", true}, {"cms_app", "INSERT", true}, {"cms_app", "UPDATE", true},
		{"cms_app", "DELETE", false},
		{"cms_backup", "SELECT", true}, {"cms_backup", "INSERT", false},
		{"cms_backup", "UPDATE", false}, {"cms_backup", "DELETE", false},
		{"cms_auditor_ro", "SELECT", false}, {"cms_auditor_ro", "INSERT", false},
	}
	for _, c := range cases {
		var got bool
		if err := f.super.QueryRow(`SELECT has_table_privilege($1, 'user_secrets', $2)`, c.role, c.priv).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s %s = %v, want %v", c.role, c.priv, got, c.want)
		}
	}
	var public int
	if err := f.super.QueryRow(`SELECT count(*) FROM pg_class c, aclexplode(c.relacl) a
		WHERE c.relname = 'user_secrets' AND a.grantee = 0`).Scan(&public); err != nil {
		t.Fatal(err)
	}
	if public != 0 {
		t.Errorf("PUBLIC holds %d rights on user_secrets", public)
	}
}
