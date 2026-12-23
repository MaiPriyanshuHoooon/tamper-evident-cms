package api_test

// The Lab Manager on the main server (F6.14, F6.16; FR-ALR-01, FR-ALR-04, FR-DASH-03, FR-AUTH-03): holds and
// alerts in the app, also at the next sign-in, and the second signature of the release. The server asks the
// real Auditor over HTTPS.
//
//	GET  /api/alerts  Lab Manager only. {alerts:[{no,time,kind,case_ref,differences,reason}],
//	                  incidents:[{alert,case_ref,since,differences:[{table,case,key,field,what,right,found}],
//	                  content}]}; content (base64) is there when the Auditor has signed the release.
//	                  409 no_auditor when the Auditor cannot be asked: never an empty list.
//	POST /api/incidents/{alert}/release  {content,chain,signature} 200 with a JSON body. The signer is the signed-in officer.
//	GET  /api/me         "alerts": the number of incidents that last, for the Lab Manager.
//	GET  /api/dashboard  "alert": {case_ref,detail} for the Lab Manager while a case is held.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type labIncident struct {
	Alert       int64  `json:"alert"`
	CaseRef     string `json:"case_ref"`
	Differences []struct {
		Field string `json:"field"`
		Right string `json:"right"`
		Found string `json:"found"`
	} `json:"differences"`
	Content []byte `json:"content"`
}

type labAlerts struct {
	Alerts []struct {
		No      int64  `json:"no"`
		Kind    string `json:"kind"`
		CaseRef string `json:"case_ref"`
	} `json:"alerts"`
	Incidents []labIncident `json:"incidents"`
}

func (w auditedWorld) alerts() (got labAlerts) {
	w.t.Helper()
	w.get(uLM, "/api/alerts", "alerts", &got)
	return got
}

// heldWorld is a world whose case A is on hold.
func heldWorld(t *testing.T) auditedWorld {
	t.Helper()
	a := newWorld(t)
	a.register(caseA, uIO, caseOpts{})
	w := withAuditor(a)
	w.deliver()
	w.holdCase(caseA)
	return w
}

// auditorSigns writes the incident record on the Auditor, checks, and signs the release there.
func (w auditedWorld) auditorSigns() (alert int64, content []byte) {
	w.t.Helper()
	holds, err := w.aud.Holds(w.ctx)
	if err != nil || len(holds) != 1 {
		w.t.Fatalf("holds %+v (%v)", holds, err)
	}
	alert = holds[0].Alert
	ctx := context.Background()
	if _, err := w.aud.Check(ctx, w.super); err != nil {
		w.t.Fatal(err)
	}
	if err := w.aud.RecordIncident(ctx, alert, uAU, auditor.Record{Account: "cms_owner", Session: "4711",
		Cause: "A seal number was changed directly in the database.", Restoration: "The row was put back."}); err != nil {
		w.t.Fatal(err)
	}
	content, err = w.aud.Prepare(ctx, alert, "hold.released", uAU)
	if err != nil {
		w.t.Fatal(err)
	}
	s := w.signed(caseA, "comment.added", map[string]any{"text": "x"}, uAU).Signatures[0] // certificates and list
	s.Sig = base64.StdEncoding.EncodeToString(w.signature(uAU, content))
	if err := w.aud.Sign(ctx, content, s); err != nil {
		w.t.Fatal(err)
	}
	return alert, content
}

func (w auditedWorld) release(who string, alert int64, content []byte) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/release",
		map[string]any{"content": content, "chain": w.chain(who), "signature": w.signature(who, content)})
}

func TestAlerts_TheLabManagerSeesTheHold_FR_ALR_01(t *testing.T) {
	w := heldWorld(t)
	got := w.alerts()
	if len(got.Alerts) != 1 || got.Alerts[0].CaseRef != caseA || got.Alerts[0].Kind != auditor.AlertMismatch {
		t.Fatalf("alerts %+v", got.Alerts)
	}
	if len(got.Incidents) != 1 || got.Incidents[0].CaseRef != caseA || got.Incidents[0].Alert != got.Alerts[0].No ||
		len(got.Incidents[0].Content) != 0 {
		t.Fatalf("incidents %+v", got.Incidents)
	}
	d := got.Incidents[0].Differences
	if !slices.ContainsFunc(d, func(x struct {
		Field string `json:"field"`
		Right string `json:"right"`
		Found string `json:"found"`
	}) bool {
		return x.Field == "seal_no" && x.Found == "S-9999" && x.Right == sealOf["M-1"]
	}) {
		t.Errorf("differences %+v", d)
	}
}

// An alert raised while nobody is signed in is there at the next sign-in.
func TestAlerts_AtTheNextSignIn_FR_ALR_01(t *testing.T) {
	w := heldWorld(t)
	delete(w.logins, uLM)
	var me struct {
		Alerts int `json:"alerts"`
	}
	w.get(uLM, "/api/me", "me", &me)
	if me.Alerts != 1 {
		t.Errorf("/api/me alerts = %d, want 1", me.Alerts)
	}
	var dash struct {
		Alert *struct {
			CaseRef string `json:"case_ref"`
			Detail  string `json:"detail"`
		} `json:"alert"`
	}
	w.get(uLM, "/api/dashboard", "dashboard", &dash)
	if dash.Alert == nil || dash.Alert.CaseRef != caseA || dash.Alert.Detail == "" {
		t.Errorf("dashboard alert %+v", dash.Alert)
	}
}

func TestAlerts_OnlyTheLabManager_FR_AUTH_03_FR_ADM_02(t *testing.T) {
	w := heldWorld(t)
	alert, content := w.auditorSigns()
	for _, who := range []string{uSA, uAU, uTL, uIO, uAN} {
		w.wantError(w.call(who, "GET", "/api/alerts", nil), http.StatusForbidden, "not_allowed", "alerts of "+who)
		w.wantError(w.release(who, alert, content), http.StatusForbidden, "not_allowed", "release by "+who)
	}
	for _, rec := range []*httptest.ResponseRecorder{
		w.call("", "GET", "/api/alerts", nil),
		w.call("", "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/release",
			map[string]any{"content": content, "chain": w.chain(uLM), "signature": w.signature(uLM, content)}),
	} {
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("without a session: %d, want 401", rec.Code)
		}
	}
}

func TestAlerts_AnAuditorThatCannotBeAskedIsSaidSo_FR_ALR_01(t *testing.T) {
	a := newWorld(t)
	cfg := a.config()
	cfg.Auditor = nil
	a.serve(cfg)
	a.wantError(a.call(uLM, "GET", "/api/alerts", nil), http.StatusConflict, "no_auditor", "alerts with no Auditor")
}

func TestRelease_TheLabManagerSignsSecondAndTheHoldEnds_FR_ALR_04_FR_WF_09(t *testing.T) {
	w := heldWorld(t)
	alert, content := w.auditorSigns()
	got := w.alerts()
	if len(got.Incidents) != 1 || string(got.Incidents[0].Content) != string(content) {
		t.Fatalf("the content to sign: %+v", got.Incidents)
	}
	changed := []byte(strings.Replace(string(content), "cms_owner", "nobody000", 1))
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"changed content":  w.release(uLM, alert, changed),
		"another incident": w.release(uLM, alert+999, content),
		"another officer's token": w.call(uLM, "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/release",
			map[string]any{"content": content, "chain": w.chain(uAN), "signature": w.signature(uAN, content)}),
		"a signature of other bytes": w.call(uLM, "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/release",
			map[string]any{"content": content, "chain": w.chain(uLM), "signature": w.signature(uLM, changed)}),
		"the signer named by the page": w.call(uLM, "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/release",
			map[string]any{"content": content, "chain": w.chain(uLM), "signature": w.signature(uLM, content), "by": uAU}),
	} {
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: %d %q, want a refusal", name, rec.Code, rec.Body)
		}
	}
	holds, err := w.aud.Holds(w.ctx)
	if err != nil || len(holds) != 1 || !holds[0].Released.IsZero() {
		t.Fatalf("after refused releases: %+v (%v)", holds, err)
	}

	body, err := json.Marshal(map[string]any{"content": content, "chain": w.chain(uLM), "signature": w.signature(uLM, content)})
	if err != nil {
		t.Fatal(err)
	}
	rec, entry := w.oneEntry(request(w.as(uLM), "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/release",
		"application/json", bytes.NewReader(body)), "release")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") ||
		!json.Valid(rec.Body.Bytes()) {
		t.Fatalf("release: %d %q", rec.Code, rec.Body)
	}
	w.wantWho(entry, uLM, "ok", "release")
	system, err := w.aud.SystemBlocks(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(system, func(b ledger.Signed) bool {
		return strings.Contains(string(b.Content), "hold.released") && len(b.Signatures) >= 2 &&
			b.Signatures[len(b.Signatures)-1].By == uLM
	}) {
		t.Errorf("no release block signed by the Lab Manager: %+v", system)
	}
}
