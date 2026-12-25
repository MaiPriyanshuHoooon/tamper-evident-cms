package auditor_test

// M2 audit S3: a confirmed change of the Auditor's record ends the sessions of the Auditor's own pages.

import (
	"net/http"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestSession_EndsWithAChangeOfTheAuditorsRecord_FR_AUTH_05(t *testing.T) {
	t.Parallel()
	p := newPortal(t, newSite(t))
	// A second Auditor, so that the first can be changed.
	other := audittest.Actor{ID: "u-au2", Role: auth.Auditor, Cert: 91}
	p.change(t, other, "Second Auditor", true)
	v := p.signIn(other)
	p.change(t, other, "Second Auditor", false)
	p.change(t, other, "Second Auditor", true)
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "the session of before a deactivation", nil)

	p.clk.advance(time.Minute)
	v = p.signIn(other)
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusOK, "a new session", nil)
	replaced := other
	replaced.Cert = 92
	p.change(t, replaced, "Second Auditor", true)
	p.want(p.request(v, "GET", "/api/me", nil), http.StatusUnauthorized, "the session of the old certificate", nil)
}
