package api_test

// F2.10 (FR-AUTH-01, D-75, ADR-042): an officer sets a new password or a new authenticator alone, with the two
// other factors.
//
//	POST /api/setup/renew/challenge
//	POST /api/setup/renew {"id","user_id","factor","password","otp","chain","signature"}
//	     password:      password: the new one, otp: of the present device -> {renew_id, content}
//	     authenticator: password: the present one                        -> {renew_id, content, secret, otpauth}
//	POST /api/setup/renew/confirm {"renew_id","otp","signature"} -> 204; only now is anything stored.
//	     signature is that of the officer's token over content; otp is a code of the new key.

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const renewedPw = "a third long password, set alone 3"

type renewal struct {
	RenewID string `json:"renew_id"`
	Content []byte `json:"content"`
	Secret  string `json:"secret"`
	key     []byte
}

// renewWith is the first request of o, with the token of holder over a fresh challenge.
func (e *resetEnv) renewWith(o, holder setupOfficer, factor, password, otp string) *httptest.ResponseRecorder {
	e.t.Helper()
	c := e.challengeFrom("/api/setup/renew/challenge")
	return e.post("/api/setup/renew", map[string]any{"id": c.id, "user_id": o.id, "factor": factor, "password": password,
		"otp": otp, "chain": holder.chain(), "signature": holder.sign(e.t, c.raw)})
}

func (e *resetEnv) renewal(rec *httptest.ResponseRecorder) renewal {
	e.t.Helper()
	if rec.Code != http.StatusOK {
		e.t.Fatalf("renewal: %d %s", rec.Code, rec.Body)
	}
	var r renewal
	e.decode(rec, &r)
	if r.Secret != "" {
		key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(r.Secret)
		if err != nil {
			e.t.Fatal(err)
		}
		r.key = key
	}
	return r
}

func (e *resetEnv) renewConfirm(o setupOfficer, r renewal, otp string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.post("/api/setup/renew/confirm", map[string]any{"renew_id": r.RenewID, "otp": otp, "signature": o.sign(e.t, r.Content)})
}

func (e *resetEnv) renewPassword(o setupOfficer) {
	e.t.Helper()
	r := e.renewal(e.renewWith(o, o, "password", renewedPw, e.next(o)))
	if rec := e.renewConfirm(o, r, ""); rec.Code != http.StatusNoContent {
		e.t.Fatalf("new password: %d %s", rec.Code, rec.Body)
	}
}

func (e *resetEnv) renewAuthenticator(o setupOfficer, password string) {
	e.t.Helper()
	e.advance(30 * time.Second)
	r := e.renewal(e.renewWith(o, o, "authenticator", password, ""))
	e.advance(30 * time.Second)
	if rec := e.renewConfirm(o, r, auth.TOTPCode(r.key, e.now)); rec.Code != http.StatusNoContent {
		e.t.Fatalf("new authenticator: %d %s", rec.Code, rec.Body)
	}
	e.keys[o.id] = r.key
}

func (e *resetEnv) stored(o setupOfficer) (hash string, sealed []byte, step, passwordBlock, authenticatorBlock int64) {
	e.t.Helper()
	if err := e.super.QueryRow(`SELECT password_hash, totp_enc, totp_last_step, password_reset, totp_reset FROM user_secrets WHERE user_id = $1`,
		o.id).Scan(&hash, &sealed, &step, &passwordBlock, &authenticatorBlock); err != nil {
		e.t.Fatal(err)
	}
	return
}

func TestRenew_ANewPasswordWithTheDSCAndTheAuthenticator_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	open := e.wantSignIn("before", e.an, setupPassword, true)
	blocks := e.count("ledger_blocks")
	r := e.renewal(e.renewWith(e.an, e.an, "password", renewedPw, e.next(e.an)))
	var signed struct {
		Action, Actor, Role string
		Data                map[string]any
	}
	if err := json.Unmarshal(r.Content, &signed); err != nil || signed.Action != "account.renewed" || signed.Actor != e.an.id ||
		signed.Data["factor"] != "password" || len(signed.Data) != 1 || r.Secret != "" {
		t.Fatalf("to be signed: %s, %v", r.Content, err)
	}
	if e.count("ledger_blocks") != blocks {
		t.Fatal("a block before the signature")
	}
	if rec := e.renewConfirm(e.an, r, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if got := e.count("ledger_blocks"); got != blocks+1 {
		t.Fatalf("%d blocks, want one more than %d", got, blocks)
	}
	if rec := e.me(open[0]); rec.Code != http.StatusUnauthorized {
		t.Errorf("the session of before: %d", rec.Code)
	}
	// The same confirmation again.
	if rec := e.renewConfirm(e.an, r, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the same confirmation again: %d", rec.Code)
	}
	e.wantSignIn("with the old password", e.an, setupPassword, false)
	cookie := e.wantSignIn("with the new password", e.an, renewedPw, true)
	var me map[string]any
	e.decode(e.me(cookie[0]), &me)
	text, _ := me["secrets_changed"].(string)
	if !strings.Contains(text, `"factor":"password"`) {
		t.Errorf("the officer is not told: %q", text)
	}
	again := e.wantSignIn("the sign-in after that", e.an, renewedPw, true)
	me = nil
	e.decode(e.me(again[0]), &me)
	if text, told := me["secrets_changed"]; told {
		t.Errorf("told a second time: %v", text)
	}
	if n := e.audit("account.renew", "ok", e.an.id); n != 1 {
		t.Errorf("%d audit entries of the renewal", n)
	}
}

func TestRenew_ANewAuthenticatorWithTheDSCAndThePassword_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	old := e.keys[e.an.id]
	e.advance(30 * time.Second)
	r := e.renewal(e.renewWith(e.an, e.an, "authenticator", setupPassword, ""))
	if len(r.key) < 20 {
		t.Fatal("no new key")
	}
	e.advance(30 * time.Second)
	// A code of the old key confirms nothing.
	if rec := e.renewConfirm(e.an, r, auth.TOTPCode(old, e.now)); rec.Code != http.StatusUnauthorized {
		t.Errorf("a code of the old key: %d", rec.Code)
	}
	// Nor does the signature of another token.
	other := e.renewal(e.renewWith(e.an, e.an, "authenticator", setupPassword, ""))
	if rec := e.renewConfirm(e.lm, other, auth.TOTPCode(other.key, e.now)); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed by another: %d", rec.Code)
	}
	e.renewAuthenticator(e.an, setupPassword)
	if rec := e.signIn(e.an, setupPassword, auth.TOTPCode(old, e.now.Add(30*1e9))); rec.Code != http.StatusUnauthorized {
		t.Errorf("with the old device: %d", rec.Code)
	}
	e.wantSignIn("with the new device", e.an, setupPassword, true)
	// A second use goes the same way.
	e.renewAuthenticator(e.an, setupPassword)
	e.renewPassword(e.an)
	e.wantSignIn("after three renewals", e.an, renewedPw, true)
}

func TestRenew_NeedsBothOfTheOtherFactorsAndSaysNotWhich_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	hash, sealed, _, _, _ := e.stored(e.an)
	blocks := e.count("ledger_blocks")
	nobody := e.ca.officer(t, "u-nobody", "Nobody", auth.Analyst)
	e.advance(30 * time.Second)
	wrong := func(o setupOfficer) string {
		good := auth.TOTPCode(e.keys[o.id], e.now)
		if good == "000000" {
			return "111111"
		}
		return "000000"
	}
	var answers []string
	for name, rec := range map[string]func() *httptest.ResponseRecorder{
		"a wrong code": func() *httptest.ResponseRecorder { return e.renewWith(e.an, e.an, "password", renewedPw, wrong(e.an)) },
		"the token of another": func() *httptest.ResponseRecorder {
			return e.renewWith(e.an, e.lm, "password", renewedPw, auth.TOTPCode(e.keys[e.an.id], e.now))
		},
		"a wrong password": func() *httptest.ResponseRecorder {
			return e.renewWith(e.an, e.an, "authenticator", setupOtherPw, "")
		},
		"no such user": func() *httptest.ResponseRecorder {
			return e.renewWith(nobody, nobody, "authenticator", setupPassword, "")
		},
	} {
		got := rec()
		if got.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", name, got.Code, got.Body)
		}
		answers = append(answers, got.Body.String())
	}
	for _, a := range answers {
		if a != answers[0] {
			t.Errorf("the answers differ: %q", answers)
		}
	}
	if rec := e.renewWith(e.an, e.an, "password", setupPassword, e.next(e.an)); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("the old password again: %d %s", rec.Code, rec.Body)
	}
	if rec := e.renewWith(e.an, e.an, "password", "short", e.next(e.an)); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a short password: %d", rec.Code)
	}
	if rec := e.renewWith(e.an, e.an, "both", renewedPw, e.next(e.an)); rec.Code != http.StatusBadRequest {
		t.Errorf("both: %d", rec.Code)
	}
	// A challenge of the set-up is not one of this, and one is used once.
	c := e.challengeFrom("/api/setup/challenge")
	if rec := e.post("/api/setup/renew", map[string]any{"id": c.id, "user_id": e.an.id, "factor": "password", "password": renewedPw,
		"otp": e.next(e.an), "chain": e.an.chain(), "signature": e.an.sign(t, c.raw)}); rec.Code != http.StatusUnauthorized {
		t.Errorf("a challenge of the set-up: %d", rec.Code)
	}
	c = e.challengeFrom("/api/setup/renew/challenge")
	form := map[string]any{"id": c.id, "user_id": e.an.id, "factor": "password", "password": renewedPw,
		"otp": e.next(e.an), "chain": e.an.chain(), "signature": e.an.sign(t, c.raw)}
	if rec := e.post("/api/setup/renew", form); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	form["otp"] = e.next(e.an)
	if rec := e.post("/api/setup/renew", form); rec.Code != http.StatusUnauthorized {
		t.Errorf("a challenge used twice: %d", rec.Code)
	}
	if h, s, _, _, _ := e.stored(e.an); h != hash || string(s) != string(sealed) || e.count("ledger_blocks") != blocks {
		t.Error("something was stored")
	}
}

// A code is used once: one that has signed in renews nothing, and one that renewed signs in no more.
func TestRenew_ACodeIsUsedOnce_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	code := e.next(e.an)
	if rec := e.signIn(e.an, setupPassword, code); rec.Code != http.StatusNoContent {
		t.Fatalf("sign-in: %d", rec.Code)
	}
	if rec := e.renewWith(e.an, e.an, "password", renewedPw, code); rec.Code != http.StatusUnauthorized {
		t.Errorf("a code that signed in: %d", rec.Code)
	}
	code = e.next(e.an)
	r := e.renewal(e.renewWith(e.an, e.an, "password", renewedPw, code))
	if rec := e.signIn(e.an, setupPassword, code); rec.Code != http.StatusNoContent {
		t.Fatalf("sign-in: %d", rec.Code)
	}
	if rec := e.renewConfirm(e.an, r, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("confirmed with a code that signed in meanwhile: %d", rec.Code)
	}
	code = e.next(e.an)
	r = e.renewal(e.renewWith(e.an, e.an, "password", renewedPw, code))
	if rec := e.renewConfirm(e.an, r, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if rec := e.signIn(e.an, renewedPw, code); rec.Code != http.StatusUnauthorized {
		t.Errorf("the code of the renewal signs in: %d", rec.Code)
	}
}

func TestRenew_RefusedAfterAResetByTwoPersonsOrForAUserWhoIsNotActive_FR_ADM_04(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	e.reset(e.an, e.sa, e.lm, "password")
	for factor, password := range map[string]string{"password": renewedPw, "authenticator": setupPassword} {
		if rec := e.renewWith(e.an, e.an, factor, password, e.next(e.an)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s while a reset is under way: %d", factor, rec.Code)
		}
	}
	// The reset is finished as before, and the officer may again act alone.
	if rec := e.setUpWith(e.an, e.an, setupOtherPw, e.next(e.an)); rec.Code != http.StatusNoContent {
		t.Fatalf("set-up after the reset: %d %s", rec.Code, rec.Body)
	}
	e.renewPassword(e.an)
	// A change confirmed between the two requests stops it.
	r := e.renewal(e.renewWith(e.an, e.an, "password", setupPassword, e.next(e.an)))
	e.changeUser(e.an, false)
	if rec := e.renewConfirm(e.an, r, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("confirmed for a user who was deactivated meanwhile: %d", rec.Code)
	}
	if rec := e.renewWith(e.an, e.an, "password", setupPassword, e.next(e.an)); rec.Code != http.StatusUnauthorized {
		t.Errorf("a deactivated user: %d", rec.Code)
	}
}

// The block is what keeps the old password out: the row of before, put back by the owner of the database, is not
// accepted, and renews nothing.
func TestRenew_AnOldRowPutBackDoesNotBringTheOldPasswordBack_FR_ADM_04(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	hash, sealed, step, pw, device := e.stored(e.an)
	e.renewPassword(e.an)
	if _, _, _, got, _ := e.stored(e.an); got == pw {
		t.Fatal("the stored row does not name the block of the renewal")
	}
	if _, err := e.super.Exec(`UPDATE user_secrets SET password_hash = $2, totp_enc = $3, totp_last_step = $4, password_reset = $5,
		totp_reset = $6 WHERE user_id = $1`, e.an.id, hash, sealed, step, pw, device); err != nil {
		t.Fatal(err)
	}
	e.wantSignIn("with the old row and the old password", e.an, setupPassword, false)
	if rec := e.renewWith(e.an, e.an, "authenticator", setupPassword, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a renewal from the old row: %d", rec.Code)
	}
	if rec := e.setUpWith(e.an, e.an, setupOtherPw, e.next(e.an)); rec.Code != http.StatusUnauthorized {
		t.Errorf("a set-up from the old row: %d", rec.Code)
	}
}

// As the reset by two persons, a renewal is a block, and no officer's block is saved while the whole ledger is held.
func TestRenew_RefusedWhileTheWholeLedgerIsOnHold_FR_ALR_03(t *testing.T) {
	t.Parallel()
	a := newWorld(t)
	w := withAuditor(a)
	w.deliver()
	key := []byte("12345678901234567890")
	if err := (auth.Secrets{}).SetCredentials(w.ctx, w.super, uAN, setupPassword, key); err != nil {
		t.Fatal(err)
	}
	cfg := w.config()
	cfg.Auditor = w.sender
	h, err := api.New(api.SetupRoutes(cfg), auth.Sessions{DB: w.app})
	if err != nil {
		t.Fatal(err)
	}
	w.h = h
	begin := func() *httptest.ResponseRecorder {
		w.advance(30 * time.Second)
		var c struct {
			ID        string
			Challenge []byte
		}
		w.json(w.serveReq(request(nil, "POST", "/api/setup/renew/challenge", "", nil)), &c, "challenge")
		body, err := json.Marshal(map[string]any{"id": c.ID, "user_id": uAN, "factor": "password", "password": renewedPw,
			"otp": auth.TOTPCode(key, w.now), "chain": w.chain(uAN), "signature": w.signature(uAN, c.Challenge)})
		if err != nil {
			t.Fatal(err)
		}
		return w.serveReq(request(nil, "POST", "/api/setup/renew", "application/json", bytes.NewReader(body)))
	}
	var r renewal
	w.json(begin(), &r, "renew")
	w.restored() // the whole ledger is held until both officers have signed
	blocks := w.blocks()
	body, err := json.Marshal(map[string]any{"renew_id": r.RenewID, "otp": "", "signature": w.signature(uAN, r.Content)})
	if err != nil {
		t.Fatal(err)
	}
	w.wantError(w.serveReq(request(nil, "POST", "/api/setup/renew/confirm", "application/json", bytes.NewReader(body))),
		http.StatusConflict, "held", "confirm under the hold")
	w.wantError(begin(), http.StatusConflict, "held", "a renewal under the hold")
	if w.blocks() != blocks {
		t.Error("a block was saved")
	}
}

// audit counts the entries of the audit queue with the action, result and user.
func (e *resetEnv) audit(action, result, user string) (n int) {
	e.t.Helper()
	if err := e.super.QueryRow(`SELECT count(*) FROM audit_queue WHERE convert_from(event, 'UTF8')::jsonb @>
		jsonb_build_object('action', $1::text, 'result', $2::text, 'user_id', $3::text)`, action, result, user).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// /api/me looks for the renewals made since the sign-in before. It reads the blocks of no case from the newest, and
// stops at the first that is older than that sign-in: not every block of the past years.
func TestRenew_WhoAmIReadsNoBlockOlderThanTheSignInBefore(t *testing.T) {
	w := newWorld(t)
	// The oldest block is made unreadable, so that reading it shows in the log.
	tx, err := w.super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE ledger_blocks SET envelope = 'x' WHERE n = (SELECT min(n) FROM ledger_blocks WHERE case_ref IS NULL)`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	w.advance(time.Hour)
	w.as(uIO) // the sign-in before
	w.advance(time.Hour)
	clear(w.logins)
	w.as(uIO)
	logged := captureLog(t)
	w.me(uIO)
	if strings.Contains(logged.String(), "cannot be read") {
		t.Errorf("a block of before the sign-in before was read:\n%s", logged)
	}
}
