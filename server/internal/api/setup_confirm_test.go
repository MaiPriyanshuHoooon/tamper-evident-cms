package api_test

// D-46 during installation, where it was found: the officer who confirms must be shown the name, role and
// certificate fingerprint in the content that the signing program displays.

import "testing"

func TestSetup_AConfirmationHoldsTheNameRoleAndFingerprintProposed_D_46(t *testing.T) {
	e := newSetupEnv(t)
	e.propose(e.sa, e.sa)
	e.propose(e.lm, e.lm)
	p3 := e.propose(e.sa, e.au)
	p := e.prepare(confirmForm(e.lm, p3))
	d := dataOf(t, p.Content)
	if d["proposal"] != p3 || d["name"] != e.au.name || d["role"] != "auditor" || d["cert_sha256"] != e.au.fingerprint() {
		t.Errorf("content of the confirmation %s: want the proposal with name, role and fingerprint", p.Content)
	}
	e.mustCommit(e.lm, p)
}
