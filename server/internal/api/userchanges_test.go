package api_test

// Every change of a user that waits for a second person is described on its own, and tells whether the
// certificate changes (FR-AUTH-03; M5 C21).

import "testing"

func TestUsers_EveryWaitingChangeIsDescribed_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	type change struct {
		UserID         string `json:"user_id"`
		Change         string `json:"change"`
		NewCertificate bool   `json:"new_certificate"`
		ProposedBy     string `json:"proposed_by"`
		Confirmer      string `json:"confirmer"`
	}
	read := func() []change {
		var p struct {
			Waiting []change `json:"waiting"`
		}
		w.get(uSA, "/api/users", "users", &p)
		return p.Waiting
	}
	if got := read(); len(got) != 0 {
		t.Fatalf("waiting %+v before any proposal", got)
	}
	off := w.userRecord(uAN2)
	off["active"] = false
	w.userBlock("user.proposed", uSA, off)
	cert := w.userRecord(uIO)
	cert["cert_sha256"] = "1111111111111111111111111111111111111111111111111111111111111111"
	w.userBlock("user.proposed", uSA, cert)

	got := read()
	if len(got) != 2 {
		t.Fatalf("waiting %+v, want the two changes", got)
	}
	want := []change{
		{uAN2, "Deactivate the account", false, "Super Admin Sen", "Lab Manager"},
		{uIO, "New certificate", true, "Super Admin Sen", "Lab Manager"},
	}
	for i, c := range got {
		if c != want[i] {
			t.Errorf("change %d is %+v, want %+v", i, c, want[i])
		}
	}
}
