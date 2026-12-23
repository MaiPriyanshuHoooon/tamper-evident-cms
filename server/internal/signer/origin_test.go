package signer_test

// The Auditor signs on the pages of the Auditor server, which have their own address (FR-AUD-09, FR-ALR-04).
// The program takes that one address besides the CMS address, and no other (SDS 11, D-ADR-017).
//
//	Config.AuditorOrigin  optional; the address of the Auditor server's pages

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

const auditorOrigin = "https://auditor.lab.example"

func TestSigner_TakesTheAuditorsPagesAsASecondAddress_FR_AUD_09_FR_SIG_03(t *testing.T) {
	call := func(r *rig, method, origin string) (int, string) {
		w := r.raw(method, "http://"+addr+"/v1/pair", addr, map[string]string{"Origin": origin,
			"Access-Control-Request-Method": "POST", "Access-Control-Request-Private-Network": "true"}, nil)
		return w.Code, w.Header().Get("Access-Control-Allow-Origin")
	}
	r := &rig{t: t, tok: newFakeToken(t)}
	p, err := signer.New(signer.Config{Token: r.tok, Origin: cmsOrigin, AuditorOrigin: auditorOrigin, Addr: addr,
		Now: r.clock, Open: func(string) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	r.p = p
	for _, origin := range []string{cmsOrigin, auditorOrigin} {
		if code, allow := call(r, "OPTIONS", origin); code >= 300 || allow != origin {
			t.Errorf("%s: %d, allowed %q", origin, code, allow)
		}
	}
	for _, origin := range []string{"https://evil.example", "null", "http://auditor.lab.example", auditorOrigin + "/"} {
		if code, allow := call(r, "OPTIONS", origin); code != 403 || allow != "" {
			t.Errorf("%s: %d, allowed %q, want a refusal", origin, code, allow)
		}
	}
	// Without the setting only the CMS address is taken.
	if code, allow := call(newRig(t), "OPTIONS", auditorOrigin); code != 403 || allow != "" {
		t.Errorf("not configured: %d, allowed %q", code, allow)
	}
}
