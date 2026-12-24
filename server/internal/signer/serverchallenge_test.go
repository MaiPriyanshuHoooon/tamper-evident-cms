package signer_test

// M6 audit A6: the sign-in challenge names its purpose and the server it is for, so that a signature asked for by
// one server cannot be used at another.

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

func TestSigner_PairTakesOnlyAChallengeForTheServerThatAsks_M6_A6(t *testing.T) {
	r := &rig{t: t, tok: newFakeToken(t)}
	p, err := signer.New(signer.Config{Token: r.tok, Origin: cmsOrigin, AuditorOrigin: auditorOrigin, Addr: addr,
		Now: r.clock, Open: func(string) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	r.p = p
	random := strings.Repeat("ab", 32)
	for name, c := range map[string]struct{ challenge, says string }{
		"the Auditor's, asked by the CMS page": {"cms-sign-in:v2:sign-in:" + auditorOrigin + ":" + random, "another server"},
		"the old form":                         {"cms-sign-in:v1:" + random, "server must be updated"},
		"no such purpose":                      {"cms-sign-in:v2:release:" + cmsOrigin + ":" + random, "not a sign-in challenge"},
	} {
		w := r.page("POST", "/v1/pair", map[string]any{"challenge": []byte(c.challenge)})
		if !refused(w) || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%s: %d %q, want a refusal that says %q", name, w.Code, w.Body, c.says)
		}
	}
}

func TestSigner_TheWindowShowsForWhatAndForWhichServer_M6_A6(t *testing.T) {
	r := newRig(t)
	r.askPair([]byte("cms-sign-in:v2:set-up:" + cmsOrigin + ":" + strings.Repeat("ab", 32)))
	if page := text(r.window()); !strings.Contains(page, "set-up on <b>"+cmsOrigin+"</b>") {
		t.Errorf("the window does not show the purpose and the server:\n%s", page)
	}
}
