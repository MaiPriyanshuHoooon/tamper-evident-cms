package auditor_test

// M2 audit S1: every change to the record of an Auditor raises an alert on the Auditor server (FR-ADM-05).

import (
	"strings"
	"testing"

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
