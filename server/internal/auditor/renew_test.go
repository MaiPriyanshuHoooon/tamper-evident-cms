package auditor_test

// F2.10 (FR-AUTH-01, D-75, ADR-042): the Auditor accepts the block of a renewal made on the main server, which
// changes nothing on this server, and the Auditor renews this server's own secrets on it.

import (
	"encoding/base32"
	"net/http"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func (p *portal) renew(o audittest.Actor, factor, password, code string) (status int, renewID string, secret []byte) {
	p.t.Helper()
	body := p.challenge("/api/setup/renew/challenge", o)
	body["user_id"], body["factor"], body["password"], body["otp"] = o.ID, factor, password, code
	rec := p.request(nil, "POST", "/api/setup/renew", body)
	if rec.Code != http.StatusOK {
		return rec.Code, "", nil
	}
	var got struct {
		RenewID string `json:"renew_id"`
		Secret  string
		Content []byte
	}
	p.want(rec, http.StatusOK, "renewal", &got)
	if got.Content != nil {
		p.t.Error("this server has no ledger of its own, so nothing is to be signed")
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(got.Secret)
	if err != nil {
		p.t.Fatal(err)
	}
	return rec.Code, got.RenewID, secret
}

func TestRenew_TheAuditorSetsOneFactorOfThisServerAlone_FR_AUTH_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	const next = "Another-Passphrase-9902"

	if status, _, _ := p.renew(audittest.AU, "password", next, "000000"); status != http.StatusUnauthorized {
		t.Fatalf("a wrong code: %d", status)
	}
	if status, _, _ := p.renew(audittest.LM, "password", next, "000000"); status != http.StatusUnauthorized {
		t.Fatalf("another role: %d", status)
	}
	if status, _, _ := p.renew(audittest.AU, "password", next, p.code(audittest.AU)); status != http.StatusNoContent {
		t.Fatalf("a new password: %d", status)
	}
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "the session of before", nil)
	p.want(p.attempt(audittest.AU, portalPass, p.code(audittest.AU)), http.StatusUnauthorized, "the old password", nil)

	// A new authenticator, twice over.
	for range 2 {
		p.clk.advance(30 * 1e9)
		status, id, secret := p.renew(audittest.AU, "authenticator", next, "")
		if status != http.StatusOK {
			t.Fatalf("a new authenticator: %d", status)
		}
		p.clk.advance(30 * 1e9)
		p.want(p.request(nil, "POST", "/api/setup/renew/confirm",
			map[string]any{"renew_id": id, "otp": auth.TOTPCode(secret, p.clk.Now())}), http.StatusNoContent, "confirm", nil)
		p.totp[audittest.AU.ID] = secret
	}
	rec := p.attempt(audittest.AU, next, p.code(audittest.AU))
	p.want(rec, http.StatusNoContent, "sign-in with both new", nil)
	var me map[string]any
	p.get(&visitor{cookies: rec.Result().Cookies()}, "/api/me", &me)
	text, _ := me["secrets_changed"].(string)
	if !strings.Contains(text, `"factor":"password"`) || !strings.Contains(text, `"factor":"authenticator"`) {
		t.Errorf("the officer is not told: %q", text)
	}
	if got := s.alerts(t); len(got) != 0 {
		t.Errorf("alerts: %+v", got)
	}
}

func TestRenew_ABlockOfTheMainServerIsAcceptedAndChangesNothingHere_FR_ADM_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	before := len(s.c.Blocks)
	s.c.At = p.clk.Now()
	for _, who := range []audittest.Actor{audittest.AU, audittest.LM} {
		s.c.Push(s.c.DSC(who, "", "account.renewed", map[string]any{"factor": "password"}))
	}
	s.sendNew(t, before)
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusOK, "the session here", nil)
	p.signIn(audittest.AU)
	if got := s.alerts(t); len(got) != 0 {
		t.Errorf("alerts: %+v", got)
	}

	// Another person's account cannot be named.
	before = len(s.c.Blocks)
	s.c.Push(s.c.DSC(audittest.LM, "", "account.renewed", map[string]any{"factor": "password", "user_id": audittest.AU.ID}))
	if err := s.send(t, s.c.Blocks[before]); err == nil {
		t.Error("a renewal that names another is accepted")
	}
}

// An officer who renewed after the backup is named by put-back, as one who set up after it: the database that is
// put back has the older secrets, and the ledger no longer accepts them.
func TestRenew_PutBackNamesAnOfficerWhoRenewedAfterTheBackup_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	l := linkTo(t, s.aud)
	renewed := wire(5, "u-an", "ok")
	renewed["event"].(map[string]any)["action"] = "account.renew"
	l.stored(t, wire(1, "u-io", "ok"), wire(2, "u-io", "ok"), wire(3, "u-io", "ok"), wire(4, "u-io", "ok"), renewed)
	r := s.restoreTo(t, backupAt)
	done := r.mustPutBack(t, s.copyOut(t))
	if len(done.Accounts) != 1 || !strings.Contains(done.Accounts[0], "u-an") {
		t.Errorf("accounts named %q, want u-an", done.Accounts)
	}
}
