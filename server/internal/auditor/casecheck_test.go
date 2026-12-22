package auditor_test

// F6.8 (FR-AUD-05, SDS §5.1 step 5 and §11): a main server that finds a case wrong tells the Auditor.
//
// Interface:
//
//	Auditor handler: POST /checks with {"case": "<ref>"}. The answer is a 2xx status, and the Auditor has
//	  stored an alert before it answers: Kind AlertCaseCheck ("case_check"), its own clock, and a
//	  Difference that names the case. It is read with (*Auditor).Alerts (the store of F6.3). A body that
//	  is not that is 400 and raises nothing. The full check that follows is F6.7.

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

func TestPostChecks_ACaseThatFailedItsCheckRaisesAnAlert_FR_AUD_05(t *testing.T) {
	t.Parallel()
	h := newHTTPEnv(t)
	c := h.client(t, 0, h.main.TLS)
	alerts := func() []auditor.Alert {
		t.Helper()
		got, err := h.a.Alerts(context.Background())
		if err != nil {
			t.Fatalf("Alerts: %v", err)
		}
		return got
	}
	for name, body := range map[string]string{"empty": "", "not JSON": "x", "no case": `{}`, "blank case": `{"case":""}`} {
		if status, _ := do(t, c, "POST", h.ts.URL+"/checks", []byte(body)); status != http.StatusBadRequest {
			t.Errorf("%s: POST /checks = %d, want 400", name, status)
		}
	}
	if got := alerts(); len(got) != 0 {
		t.Fatalf("alerts = %+v, want none", got)
	}
	status, body := do(t, c, "POST", h.ts.URL+"/checks", []byte(`{"case":"318/2026"}`))
	if status < 200 || status > 299 {
		t.Fatalf("POST /checks = %d %s", status, body)
	}
	got := alerts()
	if len(got) != 1 || got[0].Kind != auditor.AlertCaseCheck {
		t.Fatalf("alerts = %+v, want one case_check", got)
	}
	if !slices.ContainsFunc(got[0].Differences, func(d auditor.Difference) bool { return d.Case == "318/2026" }) {
		t.Errorf("alert = %+v, want it to name the case", got[0])
	}
	if d := got[0].Time.Sub(h.clock.Now()); d > time.Second || d < -time.Second {
		t.Errorf("alert time = %s, want the Auditor's clock %s", got[0].Time, h.clock.Now())
	}
}
