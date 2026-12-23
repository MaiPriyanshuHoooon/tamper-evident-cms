package auditor_test

// What the Auditor's pages read and do (FR-AUD-09, FR-DASH-03, FR-ALR-01, FR-ALR-04, FR-AUD-08). The sign-in
// and the harness are in screens_test.go.
//
// Lists are newest first. Hashes are lower-case hex; times are UTC (the page shows IST). Byte strings (content,
// certificates, signatures) are base64, as on the main server.
//
//	GET  /api/state      last_check{time,type,result}|null, next_full_check, connected, last_comparison, blocks,
//	                     latest_root, blocks_without_receipt, open_incidents, clock{time,difference_ms}|null
//	GET  /api/checks     checks[{time,type:"quick"|"full",blocks,root_calculated,root_copy,result,alert_no}]
//	POST /api/checks/run 202; a full check is asked of the running watch
//	GET  /api/ledger     ?before=n  blocks[{n,time,case_ref,action,signed_by,prev_code,code,received}], 50 a page
//	GET  /api/alerts     alerts[{no,time,kind,case_ref,differences[{table,case,key,field,what,right,found,block}],
//	                     lines,reason}];   GET /api/alerts/{no}
//	GET  /api/incidents  incidents[{alert,case_ref,since,released}]
//	GET  /api/incidents/{alert}  the same and differences, record{account,session,cause,restoration}|null,
//	                     signatures[{action,user_id,role}]
//	PUT  /api/incidents/{alert}/record   {account,session,cause,restoration} 204
//	POST /api/incidents/{alert}/prepare  {action} -> {content}
//	POST /api/incidents/{alert}/sign     {content,chain,signature} 204; the signer is the signed-in officer
//
// /api/audit is in screens_audit_test.go.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

type pageState struct {
	LastCheck *struct {
		Time   time.Time `json:"time"`
		Type   string    `json:"type"`
		Result string    `json:"result"`
	} `json:"last_check"`
	NextFullCheck        time.Time `json:"next_full_check"`
	Connected            bool      `json:"connected"`
	LastComparison       time.Time `json:"last_comparison"`
	Blocks               int64     `json:"blocks"`
	LatestRoot           string    `json:"latest_root"`
	BlocksWithoutReceipt int       `json:"blocks_without_receipt"`
	OpenIncidents        int       `json:"open_incidents"`
}

type pageDifference struct {
	Table string `json:"table"`
	Case  string `json:"case"`
	Key   string `json:"key"`
	Field string `json:"field"`
	What  string `json:"what"`
	Right string `json:"right"`
	Found string `json:"found"`
}

type pageAlert struct {
	No          int64            `json:"no"`
	Time        time.Time        `json:"time"`
	Kind        string           `json:"kind"`
	CaseRef     string           `json:"case_ref"`
	Differences []pageDifference `json:"differences"`
}

type pageIncident struct {
	Alert       int64            `json:"alert"`
	CaseRef     string           `json:"case_ref"`
	Since       time.Time        `json:"since"`
	Released    bool             `json:"released"`
	Differences []pageDifference `json:"differences"`
	Record      *struct {
		Account     string `json:"account"`
		Session     string `json:"session"`
		Cause       string `json:"cause"`
		Restoration string `json:"restoration"`
	} `json:"record"`
	Signatures []struct {
		Action string `json:"action"`
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	} `json:"signatures"`
}

func (p *portal) state(v *visitor) (s pageState) {
	p.t.Helper()
	p.get(v, "/api/state", &s)
	return s
}

func (p *portal) alertList(v *visitor) []pageAlert {
	p.t.Helper()
	var got struct {
		Alerts []pageAlert `json:"alerts"`
	}
	p.get(v, "/api/alerts", &got)
	return got.Alerts
}

func (p *portal) incidents(v *visitor) []pageIncident {
	p.t.Helper()
	var got struct {
		Incidents []pageIncident `json:"incidents"`
	}
	p.get(v, "/api/incidents", &got)
	return got.Incidents
}

func (p *portal) incident(v *visitor, alert int64) (i pageIncident) {
	p.t.Helper()
	p.get(v, "/api/incidents/"+strconv.FormatInt(alert, 10), &i)
	return i
}

func TestState_ChecksAndTheMainServersConnection_FR_AUD_09_FR_DASH_03(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)

	got := p.state(v)
	if got.LastCheck != nil || got.Connected {
		t.Errorf("before any check: %+v, want no last check and not connected", got)
	}
	if got.Blocks != int64(count(t, s.admin, "blocks")) {
		t.Errorf("blocks %d", got.Blocks)
	}

	s.check(t)
	full := s.clk.Now()
	s.clk.advance(time.Minute)
	s.clean(t)
	got = p.state(v)
	cps, err := s.aud.Checkpoints(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	root := hex.EncodeToString(cps[len(cps)-1].Root[:])
	if got.LastCheck == nil || got.LastCheck.Type != "quick" || got.LastCheck.Result != "match" ||
		!got.LastCheck.Time.Equal(s.clk.Now()) {
		t.Errorf("last check %+v", got.LastCheck)
	}
	if !got.Connected || !got.LastComparison.Equal(s.clk.Now()) || got.LatestRoot != root ||
		!got.NextFullCheck.Equal(full.Add(time.Hour)) || got.OpenIncidents != 0 {
		t.Errorf("state %+v (root %s, full check at %s)", got, root, full)
	}

	// The main server stops answering: the comparisons stop, and the page says so (SDS 5.3: every 30 seconds).
	s.clk.advance(3 * time.Minute)
	if got := p.state(v); got.Connected {
		t.Errorf("state %+v, want not connected after three minutes without a comparison", got)
	}
}

func TestState_AfterAMismatch_FR_DASH_03(t *testing.T) {
	t.Parallel()
	s, _, _ := heldCase(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	s.compare(t)
	got := p.state(v)
	if got.OpenIncidents != 1 || got.LastCheck == nil || got.LastCheck.Result != "mismatch" {
		t.Errorf("state %+v", got)
	}
	// A new block of the held case is stored without a receipt.
	s.wantStoredWithoutReceipt(t, s.comment(caseA, "while held"))
	if got := p.state(v); got.BlocksWithoutReceipt != 1 {
		t.Errorf("blocks without receipt %d, want 1", got.BlocksWithoutReceipt)
	}
}

func TestChecks_HistoryWithBothRoots_FR_AUD_02_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	s.check(t)
	s.clk.advance(time.Minute)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	var got struct {
		Checks []struct {
			Time    time.Time `json:"time"`
			Type    string    `json:"type"`
			Blocks  int64     `json:"blocks"`
			Calc    string    `json:"root_calculated"`
			Copy    string    `json:"root_copy"`
			Result  string    `json:"result"`
			AlertNo int64     `json:"alert_no"`
		} `json:"checks"`
	}
	p.get(v, "/api/checks", &got)
	// A new difference starts a full check at once (F6.2), which finds it again under the same alert.
	if len(got.Checks) != 3 {
		t.Fatalf("checks %+v, want three", got.Checks)
	}
	again, last, first := got.Checks[0], got.Checks[1], got.Checks[2]
	if again.Type != "full" || again.Result != "mismatch" || again.AlertNo != last.AlertNo {
		t.Errorf("the full check after the difference %+v, want a mismatch of alert %d", again, last.AlertNo)
	}
	if first.Type != "full" || first.Result != "match" || first.Calc != first.Copy || len(first.Calc) != 64 ||
		first.Blocks != int64(count(t, s.admin, "blocks")) || first.AlertNo != 0 {
		t.Errorf("first check %+v", first)
	}
	if last.Type != "quick" || last.Result != "mismatch" || last.AlertNo == 0 || !last.Time.After(first.Time) {
		t.Errorf("last check %+v", last)
	}
}

// FR-AUD-09 "run a check now". The same watch that runs the hourly check takes the request.
func TestCheckNow_AsksTheRunningWatchForAFullCheck_FR_AUD_02_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	ctx, stop := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() { defer close(done); s.aud.Watch(ctx, s.ro, tick) }()
	t.Cleanup(func() { stop(); <-done })

	full := func() int {
		var n int
		if err := s.admin.QueryRow(`SELECT count(*) FROM checks WHERE kind = 'full'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	wait := func(want int) {
		t.Helper()
		deadline := time.After(20 * time.Second)
		for full() < want {
			select {
			case tick <- s.clk.Now():
			case <-deadline:
				t.Fatalf("%d full checks, want %d", full(), want)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	wait(1) // the first one at the start
	before := full()
	p.want(p.request(v, "POST", "/api/checks/run", map[string]any{}), http.StatusAccepted, "run a check", nil)
	wait(before + 1)
}

func TestLedger_PagesWithTheirCodes_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for i := range 55 {
		if err := s.send(t, s.comment(caseA, "note "+strconv.Itoa(i))); err != nil {
			t.Fatal(err)
		}
	}
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	n := int64(count(t, s.admin, "blocks"))
	type row struct {
		N        int64     `json:"n"`
		Time     time.Time `json:"time"`
		CaseRef  string    `json:"case_ref"`
		Action   string    `json:"action"`
		SignedBy string    `json:"signed_by"`
		PrevCode string    `json:"prev_code"`
		Code     string    `json:"code"`
		Received bool      `json:"received"`
	}
	page := func(query string) []row {
		var got struct {
			Blocks []row `json:"blocks"`
		}
		p.get(v, "/api/ledger"+query, &got)
		return got.Blocks
	}
	first := page("")
	if len(first) != 50 || first[0].N != n || first[49].N != n-49 {
		t.Fatalf("first page: %d rows from %d", len(first), n)
	}
	rest := page("?before=" + strconv.FormatInt(first[49].N, 10))
	if len(rest) != int(n)-50 || rest[len(rest)-1].N != 1 {
		t.Fatalf("second page: %d rows", len(rest))
	}
	all := append(first, rest...)
	for i, r := range all[:len(all)-1] {
		if r.PrevCode != all[i+1].Code {
			t.Errorf("block %d: previous code %q, block %d has %q", r.N, r.PrevCode, all[i+1].N, all[i+1].Code)
		}
	}
	// SDS 3: the code of a block is SHA-256 of its stored envelope.
	var envelope []byte
	if err := s.admin.QueryRow(`SELECT envelope FROM blocks WHERE n = $1`, first[0].N).Scan(&envelope); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(envelope)
	if r := first[0]; r.Code != hex.EncodeToString(sum[:]) || r.CaseRef != caseA || r.Action != "comment.added" ||
		r.SignedBy != "" || !r.Received || r.Time.IsZero() {
		t.Errorf("newest block %+v", r)
	}
	if !slices.ContainsFunc(all, func(r row) bool { return r.SignedBy != "" }) {
		t.Error("no block says who signed it")
	}
	for _, q := range []string{"?before=x", "?before=-1", "?before=1.5"} {
		p.want(p.request(v, "GET", "/api/ledger"+q, nil), http.StatusBadRequest, q, nil)
	}
}

func TestAlerts_WithWhatDiffers_FR_ALR_01_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s, alert, _ := heldCase(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	list := p.alertList(v)
	if len(list) != 1 || list[0].No != alert || list[0].Kind != auditor.AlertMismatch || list[0].CaseRef != caseA {
		t.Fatalf("alerts %+v", list)
	}
	var one pageAlert
	p.get(v, "/api/alerts/"+strconv.FormatInt(alert, 10), &one)
	if !slices.ContainsFunc(one.Differences, func(d pageDifference) bool {
		return d.Table == "items" && d.Key == "M-1" && d.Field == "seal_no" && d.Right == "S-1001" && d.Found == "S-9999"
	}) {
		t.Errorf("differences %+v", one.Differences)
	}
	if body := p.request(v, "GET", "/api/alerts", nil).Body.String(); !strings.Contains(body, `"right":"S-1001"`) {
		t.Errorf("the keys are not as said above: %s", body)
	}
	for _, path := range []string{"/api/alerts/999", "/api/alerts/x", "/api/incidents/999", "/api/incidents/x"} {
		p.want(p.request(v, "GET", path, nil), http.StatusNotFound, path, nil)
	}
}

// signAs signs content with the token of o in the session v.
func (p *portal) signAs(v *visitor, alert int64, o audittest.Actor, content []byte) int {
	p.t.Helper()
	chain, sig := p.token(o, content)
	return p.request(v, "POST", "/api/incidents/"+strconv.FormatInt(alert, 10)+"/sign",
		map[string]any{"content": content, "chain": chain, "signature": sig}).Code
}

// FR-ALR-04 on the Auditor server: the record, the check, the Auditor's signature. The Lab Manager signs in the
// main app (hold_auditor_test.go of package api).
func TestIncident_RecordPrepareAndTheAuditorsSignature_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert, restore := heldCase(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	base := "/api/incidents/" + strconv.FormatInt(alert, 10)

	list := p.incidents(v)
	if len(list) != 1 || list[0].Alert != alert || list[0].CaseRef != caseA || list[0].Released {
		t.Fatalf("incidents %+v", list)
	}
	got := p.incident(v, alert)
	if got.Record != nil || len(got.Differences) == 0 || len(got.Signatures) != 0 {
		t.Errorf("incident %+v", got)
	}
	prepare := func(action string) (int, []byte) {
		var c struct {
			Content []byte `json:"content"`
		}
		rec := p.request(v, "POST", base+"/prepare", map[string]any{"action": action})
		if rec.Code == http.StatusOK {
			p.want(rec, http.StatusOK, "prepare", &c)
		}
		return rec.Code, c.Content
	}
	if code, _ := prepare("hold.released"); code != http.StatusConflict {
		t.Errorf("prepare before the record: %d, want 409", code)
	}
	body := map[string]any{"account": record.Account, "session": record.Session, "cause": record.Cause,
		"restoration": record.Restoration}
	for name, bad := range map[string]map[string]any{
		"no cause":      {"account": "a", "session": "1", "cause": "", "restoration": "r"},
		"names another": {"account": "a", "session": "1", "cause": "c", "restoration": "r", "by": audittest.LM.ID},
	} {
		if rec := p.request(v, "PUT", base+"/record", bad); rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: %d %q, want a refusal", name, rec.Code, rec.Body)
		}
	}
	p.want(p.request(v, "PUT", base+"/record", body), http.StatusNoContent, "the record", nil)
	if got := p.incident(v, alert); got.Record == nil || got.Record.Cause != record.Cause || got.Record.Account != record.Account {
		t.Errorf("record %+v", got.Record)
	}
	if code, _ := prepare("hold.released"); code != http.StatusConflict {
		t.Errorf("prepare before the original is restored: %d, want 409", code)
	}
	restore()
	s.clean(t)
	s.check(t)
	for _, action := range []string{"", "case.registered", "hold.placed"} {
		if code, _ := prepare(action); code < 400 || code >= 500 {
			t.Errorf("prepare %q: %d, want a refusal", action, code)
		}
	}
	code, content := prepare("hold.released")
	if code != http.StatusOK || actionOf(t, content) != "hold.released" || !holdsValue(t, content, audittest.AU.ID) {
		t.Fatalf("prepare: %d %s", code, content)
	}

	changed := []byte(strings.Replace(string(content), "cms_owner", "nobody000", 1))
	for name, code := range map[string]int{
		"the Lab Manager's token in the Auditor's session": p.signAs(v, alert, audittest.LM, content),
		"changed content":  p.signAs(v, alert, audittest.AU, changed),
		"another incident": p.signAs(v, alert+999, audittest.AU, content),
	} {
		if code < 400 || code >= 500 {
			t.Errorf("%s: %d, want a refusal", name, code)
		}
	}
	if code := p.signAs(v, alert, audittest.AU, content); code != http.StatusNoContent {
		t.Fatalf("sign: %d", code)
	}
	got = p.incident(v, alert)
	if len(got.Signatures) != 1 || got.Signatures[0].UserID != audittest.AU.ID || got.Signatures[0].Role != "auditor" ||
		got.Signatures[0].Action != "hold.released" || got.Released {
		t.Errorf("after the Auditor signed: %+v", got)
	}
	s.wantHeld(t, caseA) // one signature releases nothing

	s.signed(t, content, audittest.LM) // as the main server passes it on
	s.deliverSystem(t)
	got = p.incident(v, alert)
	if !got.Released || len(got.Signatures) != 2 || p.state(v).OpenIncidents != 0 {
		t.Errorf("after the release: %+v", got)
	}
}

// CLAUDE.md §6: a page read changes nothing of the record.
func TestScreens_ReadingWritesNothingToTheRecord_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s, alert, _ := heldCase(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	counts := func() (out []int) {
		for _, table := range []string{"blocks", "receipts", "alerts", "checks", "holds", "releases", "incident_records", "prepared"} {
			out = append(out, count(t, s.admin, table))
		}
		return out
	}
	before := counts()
	n := strconv.FormatInt(alert, 10)
	for _, path := range []string{"/api/state", "/api/checks", "/api/ledger", "/api/alerts", "/api/alerts/" + n,
		"/api/incidents", "/api/incidents/" + n, "/api/audit"} {
		p.get(v, path, nil)
	}
	if after := counts(); !slices.Equal(before, after) {
		t.Errorf("rows %v, were %v", after, before)
	}
}
