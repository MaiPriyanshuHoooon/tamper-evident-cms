package auditor_test

// A new certificate, and then a password or authenticator set again with it, is the same way of taking over an
// account as a certificate and a reset (F2.10, FR-ADM-04).

import (
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestAlerts_ANewCertificateThenARenewalWithin7Days_FR_ADM_04(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	s := newSite(t)
	raised := func() []auditor.Alert { return ofKind(s.alerts(t), auditor.AlertCertificateAndReset) }
	later := func(d time.Duration) {
		s.c.At = s.c.At.Add(d)
		s.clk.advance(d)
	}
	renew := func(who audittest.Actor) {
		before := len(s.c.Blocks)
		s.c.Push(s.c.DSC(who, "", "account.renewed", map[string]any{"factor": "authenticator"}))
		s.sendNew(t, before)
	}
	soon := audittest.Actor{ID: "u-bose", Role: auth.Analyst, Cert: 90}
	late := audittest.Actor{ID: "u-das", Role: auth.Analyst, Cert: 94}
	for _, who := range []audittest.Actor{soon, late} {
		s.change(t, who, who.ID, true)
	}
	renew(soon) // no new certificate
	late.Cert = 95
	s.change(t, late, late.ID, true)
	later(8 * day)
	renew(late)
	if got := raised(); len(got) != 0 {
		t.Fatalf("no new certificate within 7 days of a renewal: %+v", got)
	}

	soon.Cert = 91
	s.change(t, soon, soon.ID, true)
	later(6 * day)
	renew(soon)
	got := raised()
	if len(got) != 1 || !strings.Contains(got[0].Reason, "u-bose") || !strings.Contains(got[0].Reason, "authenticator") {
		t.Fatalf("a renewal 6 days after a new certificate: %+v", got)
	}
}
