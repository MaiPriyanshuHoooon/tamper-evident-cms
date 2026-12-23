package auditor_test

// D-54: a block that checks 1 to 5 refuse raises an alert at once, of a kind of its own, one alert for one block
// however often it is sent, and no hold.

import (
	"context"
	"net/http"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestHandler_ARefusedBlockRaisesOneAlertAndNoHold_FR_AUD_11(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.c.At = s.clk.Now()
	bad := s.c.Make(s.c.DSC(audittest.IO, caseA, "case.accepted", audittest.AcceptData()))
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	h := httpEnv{env: s.env, server: server, main: main}
	ts := audittest.ServeTLS(t, s.a.Handler(), auditor.ServerTLS(server.TLS, main.FP))
	client := h.client(t, 0, main.TLS)
	before := len(s.alerts(t))
	for range 3 {
		if status, answer := do(t, client, http.MethodPost, ts.URL+"/blocks", bad.Envelope); status != http.StatusConflict {
			t.Fatalf("POST /blocks = %d %s, want 409", status, answer)
		}
	}
	got := s.alerts(t)
	if len(got) != before+1 {
		t.Fatalf("alerts = %+v, want one more", got)
	}
	a := got[len(got)-1]
	if a.Kind != "refused" || len(a.Differences) != 1 || a.Differences[0].Block != bad.N || a.Differences[0].Case != caseA {
		t.Fatalf("alert = %+v, want one of kind refused that names block %d of case %s", a, bad.N, caseA)
	}
	holds, err := s.aud.Holds(context.Background())
	if err != nil || len(holds) != 0 {
		t.Fatalf("holds = %+v (%v), want none", holds, err)
	}
}
