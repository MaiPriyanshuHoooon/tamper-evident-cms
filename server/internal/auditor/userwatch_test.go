package auditor_test

// M2 audit S1: every change to the record of an Auditor raises an alert on the Auditor server (FR-ADM-05).

import (
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// sendNew sends the blocks of the chain from index from on.
func (s *site) sendNew(t *testing.T, from int) {
	t.Helper()
	for _, b := range s.c.Blocks[from:] {
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
}

// change sends the two blocks of a change of the record of who.
func (s *site) change(t *testing.T, who audittest.Actor, name string, active bool) {
	t.Helper()
	before := len(s.c.Blocks)
	s.c.Confirm(audittest.LM, s.c.Propose(audittest.SA, who, name, active))
	s.sendNew(t, before)
}

func TestAlerts_EveryChangeOfAnAuditorsRecordIsOne_FR_ADM_05(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	raised := func() []auditor.Alert { return ofKind(s.alerts(t), auditor.AlertAuditorChanged) }
	if got := raised(); len(got) != 0 {
		t.Fatalf("the installation raises an alert: %+v", got)
	}
	s.change(t, audittest.Actor{ID: "u-bose", Role: auth.Analyst, Cert: 90}, "Bose", true)
	if got := raised(); len(got) != 0 {
		t.Fatalf("a new analyst raises an alert: %+v", got)
	}

	second := audittest.Actor{ID: "u-au2", Role: auth.Auditor, Cert: 91}
	for n, step := range []func(){
		func() { s.change(t, second, "Second Auditor", true) }, // a new one
		func() {
			s.change(t, audittest.Actor{ID: audittest.AU.ID, Role: auth.Auditor, Cert: 92}, "Auditor", true)
		}, // a new certificate
		func() { s.change(t, second, "Second Auditor", false) }, // deactivated
		func() { s.change(t, second, "Second Auditor", true) },  // activated
		func() {
			s.change(t, audittest.Actor{ID: second.ID, Role: auth.Analyst, Cert: 91}, "Second Auditor", true)
		}, // no longer one
		func() { // a reset of sign-in
			before := len(s.c.Blocks)
			data := s.c.UserData(audittest.Actor{ID: audittest.AU.ID, Role: auth.Auditor, Cert: 92}, "Auditor", true)
			data["reset"], data["reason"] = "both", "Lost phone"
			p := s.c.DSC(audittest.SA, "", "user.proposed", data)
			s.c.Push(p)
			s.c.Confirm(audittest.LM, contentID(t, p.Content))
			s.sendNew(t, before)
		},
	} {
		step()
		got := raised()
		if len(got) != n+1 {
			t.Fatalf("step %d: %d alerts, want %d: %+v", n, len(got), n+1, got)
		}
	}
	for _, a := range raised() {
		for _, words := range []string{audittest.SA.ID, audittest.LM.ID, "block "} {
			if !strings.Contains(a.Reason, words) {
				t.Errorf("the alert %q does not say %q", a.Reason, words)
			}
		}
	}
}

// M2 audit S2: a replaced certificate is named in the list of changes, and a new certificate and a reset of one
// account within 7 days are an alert, whichever comes first.
func TestNotices_NameAReplacedCertificate_FR_ADM_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	bose := audittest.Actor{ID: "u-bose", Role: auth.Analyst, Cert: 90}
	s.change(t, bose, "Bose", true)
	s.change(t, bose, "Bose K", true)
	bose.Cert = 91
	s.change(t, bose, "Bose K", true)
	p := newPortal(t, s)
	var got struct {
		Changes []struct {
			NewCert string `json:"new_cert_sha256"`
		} `json:"user_changes"`
	}
	p.get(p.signIn(audittest.AU), "/api/notices", &got)
	if want := s.c.UserData(bose, "Bose K", true)["cert_sha256"]; len(got.Changes) < 3 || got.Changes[0].NewCert != want {
		t.Fatalf("the newest change is %+v, want the new fingerprint %v", got.Changes, want)
	}
	if got.Changes[1].NewCert != "" || got.Changes[2].NewCert != "" {
		t.Errorf("a certificate is called replaced that was not: %+v", got.Changes[:3])
	}
}

// reset sends the two blocks of a reset of the sign-in of who.
func (s *site) reset(t *testing.T, who audittest.Actor, name string) {
	t.Helper()
	before := len(s.c.Blocks)
	data := s.c.UserData(who, name, true)
	data["reset"], data["reason"] = "both", "Lost phone"
	p := s.c.DSC(audittest.SA, "", "user.proposed", data)
	s.c.Push(p)
	s.c.Confirm(audittest.LM, contentID(t, p.Content))
	s.sendNew(t, before)
}

func TestAlerts_ANewCertificateAndAResetWithin7Days_FR_ADM_04(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	s := newSite(t)
	raised := func() []auditor.Alert { return ofKind(s.alerts(t), auditor.AlertCertificateAndReset) }
	later := func(d time.Duration) {
		s.c.At = s.c.At.Add(d)
		s.clk.advance(d)
	}
	certFirst := audittest.Actor{ID: "u-bose", Role: auth.Analyst, Cert: 90}
	resetFirst := audittest.Actor{ID: "u-sen", Role: auth.Analyst, Cert: 92}
	apart := audittest.Actor{ID: "u-das", Role: auth.Analyst, Cert: 94}
	for _, who := range []audittest.Actor{certFirst, resetFirst, apart} {
		s.change(t, who, who.ID, true)
	}

	s.reset(t, apart, apart.ID)
	later(8 * day)
	apart.Cert = 95
	s.change(t, apart, apart.ID, true)
	if got := raised(); len(got) != 0 {
		t.Fatalf("8 days apart: %+v", got)
	}

	certFirst.Cert = 91
	s.change(t, certFirst, certFirst.ID, true)
	later(6 * day)
	s.reset(t, certFirst, certFirst.ID)
	if got := raised(); len(got) != 1 || !strings.Contains(got[0].Reason, "u-bose") {
		t.Fatalf("a reset 6 days after a new certificate: %+v", got)
	}

	s.reset(t, resetFirst, resetFirst.ID)
	later(6 * day)
	resetFirst.Cert = 93
	s.change(t, resetFirst, resetFirst.ID, true)
	if got := raised(); len(got) != 2 {
		t.Fatalf("a new certificate 6 days after a reset: %+v", got)
	}
}
