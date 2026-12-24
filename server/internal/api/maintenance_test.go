package api_test

// F6.17: the maintenance window on the main server's pages (FR-AUD-10). Every signed-in user sees who works and
// until when; the Lab Manager reads the text and signs second, by the route of a release with the number 0.
//
//	GET /api/maintenance -> {"window": null | {what, workers, versions, from, until, open, closing, signers, content}}

import (
	"context"
	"encoding/base64"
	"net/http"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

type maintenanceAnswer struct {
	Window *struct {
		What, Workers string
		From, Until   time.Time
		Open, Closing bool
		Signers       []string
		Content       []byte
	}
}

func (w auditedWorld) auditorSignsWindow(content []byte) {
	w.t.Helper()
	s := w.signed(caseA, "comment.added", map[string]any{"text": "x"}, uAU).Signatures[0] // certificates and list
	s.Sig = base64.StdEncoding.EncodeToString(w.signature(uAU, content))
	if err := w.aud.Sign(context.Background(), content, s); err != nil {
		w.t.Fatal(err)
	}
}

func TestMaintenance_ShownToAllAndSignedByTheLabManager_FR_AUD_10(t *testing.T) {
	a := newWorld(t)
	a.register(caseA, uIO, caseOpts{})
	w := withAuditor(a)
	w.deliver()
	var got maintenanceAnswer
	w.get(uIO, "/api/maintenance", "no window", &got)
	if got.Window != nil {
		t.Fatalf("window %+v, want none", got.Window)
	}
	from := w.now.Truncate(time.Second).Add(time.Minute)
	content, err := w.aud.PrepareWindow(w.ctx, auditor.WindowPlan{What: "Update", Workers: "R. Nair", From: from,
		Until: from.Add(time.Hour)}, uAU)
	if err != nil {
		t.Fatal(err)
	}
	w.auditorSignsWindow(content)

	got = maintenanceAnswer{}
	w.get(uIO, "/api/maintenance", "an officer", &got)
	if got.Window == nil || got.Window.What != "Update" || got.Window.Workers != "R. Nair" || got.Window.Open ||
		!got.Window.Until.Equal(from.Add(time.Hour)) || got.Window.Content != nil {
		t.Fatalf("to an officer: %+v", got.Window)
	}
	got = maintenanceAnswer{}
	w.get(uLM, "/api/maintenance", "the Lab Manager", &got)
	if got.Window == nil || string(got.Window.Content) != string(content) {
		t.Fatalf("to the Lab Manager: %+v", got.Window)
	}
	rec := w.call(uLM, "POST", "/api/incidents/0/release",
		map[string]any{"content": content, "chain": w.chain(uLM), "signature": w.signature(uLM, content)})
	if rec.Code != http.StatusOK {
		t.Fatalf("the Lab Manager's signature: %d %s", rec.Code, rec.Body)
	}
	got = maintenanceAnswer{}
	w.get(uLM, "/api/maintenance", "agreed", &got)
	if got.Window == nil || got.Window.Content != nil || len(got.Window.Signers) != 2 {
		t.Fatalf("agreed: %+v", got.Window)
	}
}
