package auditor_test

// F2.9 (FR-ADM-04): the Auditor accepts a reset block like every user block, lists it as a reset, and applies it
// to its own accounts.

import (
	"net/http"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// resetAuditor adds the two blocks of a reset of the Auditor's sign-in and sends them.
func resetAuditor(t *testing.T, p *portal, what string) {
	t.Helper()
	before := len(p.c.Blocks)
	p.c.At = p.clk.Now()
	data := p.c.UserData(audittest.AU, "Auditor", true)
	data["reset"], data["reason"] = what, "Lost phone"
	s := p.c.DSC(audittest.SA, "", "user.proposed", data)
	p.c.Push(s)
	p.c.Confirm(audittest.LM, contentID(t, s.Content))
	for _, b := range p.c.Blocks[before:] {
		if err := p.send(t, b); err != nil {
			t.Fatalf("the Auditor refuses block %d: %v", b.N, err)
		}
	}
}

func TestCredentialReset_TheAuditorAcceptsListsAndAppliesIt_FR_ADM_04(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	v := p.signIn(audittest.AU)
	p.clk.advance(time.Minute)
	resetAuditor(t, p, "both")

	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "the old session", nil)
	p.want(p.attempt(audittest.AU, portalPass, p.code(audittest.AU)), http.StatusUnauthorized, "the old password and code", nil)

	p.setUp(audittest.AU)
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "the old session after the set-up", nil)
	again := p.signIn(audittest.AU)

	var got struct {
		Changes []struct {
			UserID string `json:"user_id"`
			Reset  string
			Reason string
		} `json:"user_changes"`
	}
	p.get(again, "/api/notices", &got)
	if len(got.Changes) == 0 || got.Changes[0].UserID != audittest.AU.ID || got.Changes[0].Reset != "both" || got.Changes[0].Reason != "Lost phone" {
		t.Errorf("notices: %+v", got.Changes)
	}
}
