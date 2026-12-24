package api_test

// F2.9 (FR-ADM-04, FR-AUTH-01, Q12): a forgotten password or a lost authenticator is replaced in two steps by two
// persons; the officer then sets the new ones with the own DSC.
//
//	POST /api/users/changes/prepare
//	     {"action":"user.proposed","reset":{"user_id","what","reason"}}   what: password, authenticator or both
//	     {"action":"user.confirmed","proposal"}                          content shows reset and reason too
//	GET  /api/waiting      user_changes[].reset and .reason
//	POST /api/setup/account  after a reset:
//	     both           password: the new one                            -> {setup_id, secret, otpauth}
//	     authenticator  password: the present one                        -> {setup_id, secret, otpauth}
//	     password       password: the new one, otp: of the present device -> 204, stored at once
//	     within 24 hours of the confirmation.

import (
	"context"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// ---- through the endpoints

func resetForm(id, what, reason string) map[string]any {
	return map[string]any{"action": "user.proposed", "reset": map[string]any{"user_id": id, "what": what, "reason": reason}}
}

func TestCredentialReset_ProposedAndConfirmedThroughThePages_FR_ADM_04_D_46(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	p := w.prepareUser(uSA, resetForm(uAN, "both", "Lost phone"))
	d := dataOf(t, p.Content)
	if d["user_id"] != uAN || d["reset"] != "both" || d["reason"] != "Lost phone" || d["role"] != "analyst" || d["cert_sha256"] != w.fingerprint(uAN) || d["active"] != true {
		t.Errorf("content of the proposal: %s", p.Content)
	}
	w.userSaved(uSA, p)
	var list struct {
		UserChanges []struct {
			Proposal, Reset, Reason string
			UserID                  string `json:"user_id"`
		} `json:"user_changes"`
	}
	w.get(uLM, "/api/waiting", "waiting of the Lab Manager", &list)
	if len(list.UserChanges) != 1 || list.UserChanges[0].Reset != "both" || list.UserChanges[0].Reason != "Lost phone" || list.UserChanges[0].UserID != uAN {
		t.Fatalf("Lab Manager's list: %+v", list.UserChanges)
	}
	var page struct {
		Pending struct{ Change string } `json:"pending"`
	}
	w.get(uSA, "/api/users", "users page", &page)
	if page.Pending.Change != "Reset of password and authenticator" {
		t.Errorf("the user page says %q", page.Pending.Change)
	}
	c := w.prepareUser(uLM, confirm(p.ID))
	if d := dataOf(t, c.Content); d["reset"] != "both" || d["reason"] != "Lost phone" || d["proposal"] != p.ID {
		t.Errorf("content of the confirmation: %s", c.Content)
	}
	w.userSaved(uLM, c)
	// A replayed confirmation: the prepared step is gone, and the proposal is confirmed once.
	n := w.blocks()
	if rec := w.userCommit(uLM, c, uLM); rec.Code < 400 {
		t.Errorf("the same confirmation again: %d", rec.Code)
	}
	w.wantError(w.tryPrepareUser(uLM, confirm(p.ID)), http.StatusUnprocessableEntity, "user_rules", "confirm again")
	if w.blocks() != n {
		t.Error("a replay saved a block")
	}
}

func TestCredentialReset_WhoMayNotAndWhatIsRefused_FR_ADM_04(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for name, c := range map[string]struct {
		who  string
		body map[string]any
	}{
		"Lab Manager for an analyst": {uLM, resetForm(uAN, "password", "x")},
		"Super Admin for the own":    {uSA, resetForm(uSA, "password", "x")},
		"Lab Manager for the own":    {uLM, resetForm(uLM, "password", "x")},
		"nobody":                     {uSA, resetForm("u-nobody", "password", "x")},
		"nothing":                    {uSA, resetForm(uAN, "", "x")},
		"no reason":                  {uSA, resetForm(uAN, "password", "")},
		"a record as well": {uSA, map[string]any{"action": "user.proposed", "reset": map[string]any{"user_id": uAN, "what": "both", "reason": "x"},
			"record": map[string]any{"user_id": uAN, "name": "n", "role": "analyst", "active": true}}},
		"a long reason": {uSA, resetForm(uAN, "password", string(make([]byte, 501)))},
	} {
		if rec := w.tryPrepareUser(c.who, c.body); rec.Code < 400 || rec.Code > 499 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// An officer has no right to these endpoints at all.
	if rec := w.tryPrepareUser(uAN, resetForm(uAN, "password", "x")); rec.Code != http.StatusForbidden {
		t.Errorf("the officer concerned: %d", rec.Code)
	}
}

// ---- the effect, with real sign-in and set-up

type resetEnv struct {
	*setupEnv
	an   setupOfficer
	keys map[string][]byte // the authenticator of each officer
}

func newResetEnv(t *testing.T) *resetEnv {
	t.Helper()
	e := &resetEnv{setupEnv: newSetupEnv(t), keys: map[string][]byte{}}
	e.install()
	e.an = e.ca.officer(t, "u-an", "Asha Verma", auth.Analyst)
	e.changeUser(e.an, true)
	for _, o := range []setupOfficer{e.sa, e.lm, e.au, e.an} {
		e.keys[o.id] = e.finish(o).key
	}
	e.advance(time.Minute)
	return e
}

// now code of o; the clock moves on first, so that no code is used twice.
func (e *resetEnv) next(o setupOfficer) string {
	e.advance(30 * time.Second)
	return auth.TOTPCode(e.keys[o.id], e.now)
}

func (e *resetEnv) userBlock(actor setupOfficer, action string, data map[string]any) (string, error) {
	e.t.Helper()
	lists := &auth.RevocationLists{DB: e.app}
	hash, _, err := lists.NewestAt(context.Background(), e.ca.cert, e.now)
	if err != nil {
		e.t.Fatal(err)
	}
	id, err := ledger.NewID()
	if err != nil {
		e.t.Fatal(err)
	}
	content, err := ledger.Content{Action: action, Actor: actor.id, Role: string(actor.role), ID: id, Time: e.now, Data: data}.Bytes()
	if err != nil {
		e.t.Fatal(err)
	}
	_, err = users.Save(context.Background(), e.app, ledger.Signed{Content: content, Signatures: []ledger.Signature{{
		By: actor.id, Certs: []string{base64.StdEncoding.EncodeToString(actor.der)},
		CRLs: []string{hex.EncodeToString(hash[:])}, Sig: base64.StdEncoding.EncodeToString(actor.sign(e.t, content)),
	}}}, e.now, e.roots, lists)
	return id, err
}

// reset is the two steps, as the ledger takes them.
func (e *resetEnv) reset(subject, proposer, confirmer setupOfficer, what string) {
	e.t.Helper()
	p, err := e.userBlock(proposer, "user.proposed", map[string]any{"user_id": subject.id, "name": subject.name,
		"role": string(subject.role), "cert_sha256": subject.fingerprint(), "active": true, "reset": what, "reason": "Forgotten"})
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.userBlock(confirmer, "user.confirmed", map[string]any{"proposal": p}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *resetEnv) wantSignIn(what string, o setupOfficer, password string, ok bool) []string {
	e.t.Helper()
	rec := e.signIn(o, password, e.next(o))
	if want := map[bool]int{true: http.StatusNoContent, false: http.StatusUnauthorized}[ok]; rec.Code != want {
		e.t.Errorf("%s: sign-in status %d, want %d", what, rec.Code, want)
	}
	var cookies []string
	for _, c := range rec.Result().Cookies() {
		cookies = append(cookies, c.Name+"="+c.Value)
	}
	return cookies
}

func (e *resetEnv) me(cookie string) *httptest.ResponseRecorder {
	return e.raw("GET", "/api/me", nil, map[string]string{"Cookie": cookie})
}

type resetForm2 struct {
	setupForm
	OTP string `json:"otp,omitempty"`
}

// setUpWith is one set-up request of o over a fresh challenge, signed by the token of holder.
func (e *resetEnv) setUpWith(o, holder setupOfficer, password, otp string) *httptest.ResponseRecorder {
	e.t.Helper()
	c := e.challengeFrom("/api/setup/challenge")
	return e.post("/api/setup/account", resetForm2{setupForm{ID: c.id, UserID: o.id, Password: password, Chain: holder.chain(), Signature: holder.sign(e.t, c.raw)}, otp})
}

// newKey finishes a set-up that showed a new authenticator key.
func (e *resetEnv) newKey(o setupOfficer, rec *httptest.ResponseRecorder) {
	e.t.Helper()
	if rec.Code != http.StatusOK {
		e.t.Fatalf("set-up of %s: %d %s", o.id, rec.Code, rec.Body)
	}
	var b begun
	e.decode(rec, &b)
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(b.Secret)
	if err != nil {
		e.t.Fatal(err)
	}
	b.key = key
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusNoContent {
		e.t.Fatalf("confirm of %s: %d %s", o.id, rec.Code, rec.Body)
	}
	e.keys[o.id] = key
}

func (e *resetEnv) refusedResetSetup(what string, o, holder setupOfficer, password, otp string) {
	e.t.Helper()
	var before, after string
	read := func(to *string) {
		if err := e.super.QueryRow(`SELECT coalesce(string_agg(user_id || password_hash || encode(totp_enc, 'hex'), ',' ORDER BY user_id), '') FROM user_secrets`).Scan(to); err != nil {
			e.t.Fatal(err)
		}
	}
	read(&before)
	rec := e.setUpWith(o, holder, password, otp)
	if rec.Code != http.StatusUnauthorized {
		e.t.Errorf("%s: status %d %s, want 401", what, rec.Code, rec.Body)
	}
	if read(&after); after != before {
		e.t.Errorf("%s: user_secrets changed", what)
	}
}

func TestCredentialReset_TheOldPasswordCodeAndSessionsStopAtOnce_FR_ADM_04(t *testing.T) {
	t.Parallel()
	for _, what := range []string{"password", "authenticator", "both"} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			e := newResetEnv(t)
			cookie := e.wantSignIn("before", e.an, setupPassword, true)[0]
			other := e.wantSignIn("the Lab Manager before", e.lm, setupPassword, true)[0]
			e.reset(e.an, e.sa, e.lm, what)
			if rec := e.me(cookie); rec.Code != http.StatusUnauthorized {
				t.Errorf("the old session: %d", rec.Code)
			}
			if rec := e.me(other); rec.Code != http.StatusOK {
				t.Errorf("another officer's session: %d", rec.Code)
			}
			e.wantSignIn("old password and code", e.an, setupPassword, false)
			last := e.eventsOf("signin")
			if got := last[len(last)-1]["result"]; got != "refused:reset" {
				t.Errorf("the refusal is recorded as %q", got)
			}
		})
	}
}

func TestCredentialReset_BothAreSetAnewWithTheOwnDSC_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	old := e.keys[e.an.id]
	e.reset(e.an, e.sa, e.lm, "both")
	for _, holder := range []setupOfficer{e.lm, e.sa} {
		e.refusedResetSetup("the token of "+holder.id, e.an, holder, setupOtherPw, "")
	}
	e.newKey(e.an, e.setUpWith(e.an, e.an, setupOtherPw, ""))
	e.wantSignIn("new", e.an, setupOtherPw, true)
	e.wantSignIn("old password", e.an, setupPassword, false)
	e.advance(30 * time.Second)
	if rec := e.signIn(e.an, setupOtherPw, auth.TOTPCode(old, e.now)); rec.Code != http.StatusUnauthorized {
		t.Errorf("the old authenticator: %d", rec.Code)
	}
	// The account is set up: nothing more to do.
	e.refusedResetSetup("a second set-up", e.an, e.an, setupPassword, "")
	entries := e.eventsOf("account.setup")
	var reset int
	for _, ev := range entries {
		if ev["result"] == "ok" && ev["target"] == "reset" && ev["user_id"] == e.an.id {
			reset++
		}
	}
	if reset != 1 {
		t.Errorf("%d entries say that a reset was set up: %v", reset, entries)
	}
}

func TestCredentialReset_OnlyThePasswordKeepsTheAuthenticator_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	e.reset(e.an, e.sa, e.lm, "password")
	e.refusedResetSetup("without the code", e.an, e.an, setupOtherPw, "")
	wrong := "000000"
	e.advance(30 * time.Second)
	if auth.TOTPCode(e.keys[e.an.id], e.now) == wrong {
		wrong = "111111"
	}
	e.refusedResetSetup("a wrong code", e.an, e.an, setupOtherPw, wrong)
	code := e.next(e.an)
	if rec := e.setUpWith(e.an, e.an, setupOtherPw, code); rec.Code != http.StatusNoContent {
		t.Fatalf("set-up: %d %s", rec.Code, rec.Body)
	}
	if rec := e.signIn(e.an, setupOtherPw, code); rec.Code != http.StatusUnauthorized {
		t.Errorf("the code of the set-up signs in: %d", rec.Code)
	}
	e.wantSignIn("new password, same device", e.an, setupOtherPw, true)
	e.wantSignIn("old password", e.an, setupPassword, false)
}

func TestCredentialReset_OnlyTheAuthenticatorKeepsThePassword_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	old := e.keys[e.an.id]
	e.reset(e.an, e.sa, e.lm, "authenticator")
	e.refusedResetSetup("another password", e.an, e.an, setupOtherPw, "")
	e.newKey(e.an, e.setUpWith(e.an, e.an, setupPassword, ""))
	e.wantSignIn("same password, new device", e.an, setupPassword, true)
	e.advance(30 * time.Second)
	if rec := e.signIn(e.an, setupPassword, auth.TOTPCode(old, e.now)); rec.Code != http.StatusUnauthorized {
		t.Errorf("the old authenticator: %d", rec.Code)
	}
}

func TestCredentialReset_SetUpOnlyWithin24Hours_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	e.reset(e.an, e.sa, e.lm, "both")
	e.advance(24*time.Hour + time.Second)
	e.refusedResetSetup("after 24 hours", e.an, e.an, setupOtherPw, "")
	// Two persons open it again.
	e.reset(e.an, e.sa, e.lm, "both")
	// The test certificates live 48 hours, so this wait stays short of the full day.
	e.advance(23 * time.Hour)
	e.newKey(e.an, e.setUpWith(e.an, e.an, setupOtherPw, ""))
}

// A key that was shown before a second reset cannot be confirmed after it.
func TestCredentialReset_ASetUpBegunBeforeAnotherResetIsRefused_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	e.reset(e.an, e.sa, e.lm, "both")
	rec := e.setUpWith(e.an, e.an, setupOtherPw, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var b begun
	e.decode(rec, &b)
	b.key, _ = base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(b.Secret)
	e.reset(e.an, e.sa, e.lm, "both")
	if rec := e.confirmCode(b, e.code(b)); rec.Code != http.StatusUnauthorized {
		t.Errorf("confirm of the old set-up: %d %s", rec.Code, rec.Body)
	}
}

// user_secrets is a working copy: an older row put back does not undo a reset.
func TestCredentialReset_AnOldRowPutBackIsNotAccepted_CLAUDE_6(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	var hash string
	var enc []byte
	if err := e.super.QueryRow(`SELECT password_hash, totp_enc FROM user_secrets WHERE user_id = 'u-an'`).Scan(&hash, &enc); err != nil {
		t.Fatal(err)
	}
	old := e.keys[e.an.id]
	e.reset(e.an, e.sa, e.lm, "both")
	restore := func(query string) {
		t.Helper()
		if _, err := e.super.Exec(query, hash, enc); err != nil {
			t.Fatal(err)
		}
	}
	try := func(what string) {
		t.Helper()
		e.advance(30 * time.Second)
		if rec := e.signIn(e.an, setupPassword, auth.TOTPCode(old, e.now)); rec.Code == http.StatusNoContent {
			t.Errorf("%s: the old password and device sign in", what)
		}
	}
	const whole = `UPDATE user_secrets SET password_hash = $1, totp_enc = $2, password_reset = 0, totp_reset = 0 WHERE user_id = 'u-an'`
	restore(whole)
	try("before the set-up")
	e.newKey(e.an, e.setUpWith(e.an, e.an, setupOtherPw, ""))
	restore(whole)
	try("after the set-up")
	// The old values under the new row's numbers: the sealed key does not open.
	e.reset(e.an, e.sa, e.lm, "both")
	e.newKey(e.an, e.setUpWith(e.an, e.an, setupOtherPw, ""))
	restore(`UPDATE user_secrets SET password_hash = $1, totp_enc = $2 WHERE user_id = 'u-an'`)
	try("old values, new numbers")
}

// A sign-in that had read the account before the confirmation gets no session after it.
func TestCredentialReset_ASignInUnderWayGetsNoSession_FR_ADM_04(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	store := auth.Database(e.app)
	acct, found, err := store.Account(context.Background(), e.an.id)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	e.reset(e.an, e.sa, e.lm, "authenticator")
	e.advance(30 * time.Second)
	if _, _, err := store.StartSession(context.Background(), acct.Account, acct.LastTOTPStep+100, addrA, e.now); !errors.Is(err, auth.ErrReplay) {
		t.Errorf("a session after the reset: %v", err)
	}
	if n := e.count("sessions WHERE user_id = 'u-an'"); n != 0 {
		t.Errorf("%d sessions", n)
	}
}

func TestCredentialReset_TheSuperAdminAndTheLabManager_FR_ADM_04(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	e.reset(e.sa, e.lm, e.au, "both")
	e.wantSignIn("the Super Admin's old", e.sa, setupPassword, false)
	e.newKey(e.sa, e.setUpWith(e.sa, e.sa, setupOtherPw, ""))
	e.wantSignIn("the Super Admin's new", e.sa, setupOtherPw, true)
	e.reset(e.lm, e.sa, e.au, "both")
	e.newKey(e.lm, e.setUpWith(e.lm, e.lm, setupOtherPw, ""))
	e.wantSignIn("the Lab Manager's new", e.lm, setupOtherPw, true)
}

func TestCredentialReset_TheOfficerIsToldAtTheNextSignIn_FR_ADM_04(t *testing.T) {
	t.Parallel()
	e := newResetEnv(t)
	e.wantSignIn("before", e.an, setupPassword, true)
	e.advance(time.Minute)
	e.reset(e.an, e.sa, e.lm, "password")
	if rec := e.setUpWith(e.an, e.an, setupOtherPw, e.next(e.an)); rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	cookie := e.wantSignIn("after", e.an, setupOtherPw, true)[0]
	var me map[string]any
	e.decode(e.me(cookie), &me)
	for k, want := range map[string]any{"account_changed_reset": "password", "account_changed_proposed_by": "Meera Nair", "account_changed_confirmed_by": "Arjun Rao"} {
		if me[k] != want {
			t.Errorf("%s is %v, want %v", k, me[k], want)
		}
	}
}
