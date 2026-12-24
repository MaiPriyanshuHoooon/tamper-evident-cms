package auditor_test

// F6.17 on the Auditor's pages:
//
//	GET  /api/maintenance         {window: null | {...}, windows: [{what, workers, from, until, ended, ended_by,
//	                              matched, signers, entries}]}
//	POST /api/maintenance/prepare {what, workers, versions, from, until} or {end: true} -> {content}
//	POST /api/maintenance/sign    {content, chain, signature} 204; the signer is the signed-in officer

import (
	"net/http"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func (p *portal) signWindow(v *visitor, o audittest.Actor, content []byte) int {
	p.t.Helper()
	chain, sig := p.token(o, content)
	return p.request(v, "POST", "/api/maintenance/sign",
		map[string]any{"content": content, "chain": chain, "signature": sig}).Code
}

func TestScreens_AWindowIsPreparedSignedAndListed_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	type view struct {
		Window *struct {
			What          string
			Open, Closing bool
			Signers       []string
		}
		Windows []struct {
			What    string
			EndedBy string `json:"ended_by"`
		}
	}
	plan := s.plan()
	body := map[string]any{"what": plan.What, "workers": plan.Workers, "versions": plan.Versions,
		"from": plan.From.Format(time.RFC3339), "until": plan.Until.Format(time.RFC3339)}
	var prepared struct{ Content []byte }
	p.want(p.request(v, "POST", "/api/maintenance/prepare", body), http.StatusOK, "prepare", &prepared)
	if code := p.signWindow(v, audittest.AU, prepared.Content); code != http.StatusNoContent {
		t.Fatalf("sign: %d", code)
	}
	var got view
	p.get(v, "/api/maintenance", &got)
	if got.Window == nil || got.Window.What != plan.What || len(got.Window.Signers) != 1 || got.Window.Open {
		t.Fatalf("proposed: %+v", got.Window)
	}
	// The second signature is the Lab Manager's, on the main server.
	s.signed(t, prepared.Content, audittest.LM)
	s.clk.advance(11 * time.Minute)
	got = view{}
	p.get(v, "/api/maintenance", &got)
	if got.Window == nil || !got.Window.Open || len(got.Windows) != 1 {
		t.Fatalf("open: %+v %+v", got.Window, got.Windows)
	}
	p.want(p.request(v, "POST", "/api/maintenance/prepare", map[string]any{"end": true}), http.StatusOK, "end", &prepared)
	if code := p.signWindow(v, audittest.AU, prepared.Content); code != http.StatusNoContent {
		t.Fatalf("sign the end: %d", code)
	}
	got = view{}
	p.get(v, "/api/maintenance", &got)
	if got.Window == nil || !got.Window.Closing {
		t.Fatalf("closing: %+v", got.Window)
	}
	p.want(p.request(v, "POST", "/api/maintenance/prepare", body), http.StatusConflict, "a second window", nil)
}
