package auditor_test

// F6.15: what the signing program of an officer may ask the Auditor, directly (FR-AUD-12, FR-SIG-04, FR-AUTH-03;
// SDS 5.2 step 4, 11, 12).
//
// THE INTERFACE UNDER TEST
//
//	func (a *Auditor) Officers() http.Handler      // the address for signing programs; nothing of Handler() is on it
//	func OfficerTLS(cert tls.Certificate) *tls.Config
//	    TLS 1.3 with the Auditor's certificate; a client certificate is required. No authority is consulted in the
//	    handshake: the handler judges the certificate against the Auditor's own user blocks and lists.
//	const AlertReportMismatch = "report_mismatch"
//
//	GET /releases/{case}?nonce=N   only the case's present IO (by the Auditor's blocks)
//	    200 {"count": ledger.CaseCount (signed, with N),
//	         "release": {"envelope": base64, "receipt": ledger.Receipt, "by": name},
//	         "reports": [{"envelope", "receipt", "by"}]}   the report.signed blocks that the release names
//	    400 no nonce · 403 the certificate is not of an active IO, or is withdrawn · 404 unknown case or another
//	    officer's (the same answer) · 409 not released · 423 on hold
//	POST /alerts/report-mismatch {"case","mark","expected","computed"}
//	    2xx; an alert of kind report_mismatch with Differences[0]{Case, Right: expected, Found: computed} and a
//	    Reason that names the officer. Only for the officer's own case. A few an hour for one officer. No hold.
//
// Every call is in the Auditor's audit log (AuditLog), with the officer as user.

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const relCase, unrelCase = "318/2026", "400/2026"

type officeDoor struct {
	env
	chain  *audittest.Chain
	server audittest.Cert
	ts     *httptest.Server
}

// newOfficeDoor has a released case and one still in final review, both of audittest.IO, and a second IO.
func newOfficeDoor(t *testing.T) officeDoor {
	t.Helper()
	d := officeDoor{env: newEnv(t), server: audittest.NewCert(t, "auditor")}
	d.chain = d.env.chain(t)
	d.chain.Case(relCase, audittest.Released)
	d.chain.Case(unrelCase, audittest.FinalReview)
	d.chain.AddUser(audittest.IO2)
	d.load(t, d.chain)
	d.ts = audittest.ServeTLS(t, d.a.Officers(), auditor.OfficerTLS(d.server.TLS))
	return d
}

func (d officeDoor) dsc(n byte) tls.Certificate {
	cert, key := d.pki.Officer(n)
	return tls.Certificate{Certificate: [][]byte{cert.Raw}, PrivateKey: key}
}

func (d officeDoor) as(t *testing.T, certs ...tls.Certificate) *http.Client {
	t.Helper()
	pool := x509.NewCertPool()
	pool.AddCert(d.server.Leaf)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, Certificates: certs}}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr}
}

type releasedBlock struct {
	Envelope []byte         `json:"envelope"`
	Receipt  ledger.Receipt `json:"receipt"`
	By       string         `json:"by"`
}

type releaseAnswer struct {
	Count   ledger.CaseCount `json:"count"`
	Release releasedBlock    `json:"release"`
	Reports []releasedBlock  `json:"reports"`
}

func (d officeDoor) releases(t *testing.T, c *http.Client, ref, nonce string) (int, []byte) {
	t.Helper()
	return do(t, c, "GET", d.ts.URL+"/releases/"+strings.ReplaceAll(ref, "/", "%2F")+"?nonce="+nonce, nil)
}

func TestOfficers_TheIOGetsTheReleaseAndItsReportsWithReceiptsAndTheSignedCount_FR_AUD_12(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	status, body := d.releases(t, d.as(t, d.dsc(audittest.IO.Cert)), relCase, "nonce-1")
	if status != 200 {
		t.Fatalf("status %d %s", status, body)
	}
	var got releaseAnswer
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if err := got.Count.Verify(d.key.Public()); err != nil || got.Count.CaseRef != relCase || got.Count.Nonce != "nonce-1" || got.Count.Held {
		t.Fatalf("count %+v (%v)", got.Count, err)
	}
	var last int64
	var want []ledger.Block // the release, then the reports it names
	var reports []ledger.Block
	for _, b := range d.chain.Blocks {
		if b.CaseRef != relCase {
			continue
		}
		last = b.CaseSeq
		switch actionOf(t, mustContent(t, b.Envelope)) {
		case "report.released":
			want = append(want, b)
		case "report.signed":
			reports = append(reports, b)
		}
	}
	if got.Count.Count != last || got.Count.LastCode != d.chain.Blocks[blockIndex(d.chain, relCase, last)].Code {
		t.Errorf("count %d, want %d and the newest code", got.Count.Count, last)
	}
	blocks := append([]releasedBlock{got.Release}, got.Reports...)
	want = append(want, reports...)
	if len(blocks) != len(want) || len(want) != 3 {
		t.Fatalf("%d blocks, want the release and two reports", len(blocks))
	}
	for i, b := range blocks {
		if !slices.Equal(b.Envelope, want[i].Envelope) {
			t.Errorf("block %d of the answer is not block %d of the ledger", i, want[i].N)
		}
		if err := b.Receipt.Verify(d.key.Public()); err != nil || b.Receipt.N != want[i].N || b.Receipt.Code != want[i].Code || b.Receipt.CaseRef != relCase {
			t.Errorf("receipt of block %d: %+v (%v)", want[i].N, b.Receipt, err)
		}
		if b.By == "" {
			t.Errorf("block %d has no name of who signed it", want[i].N)
		}
	}
}

func mustContent(t *testing.T, envelope []byte) []byte {
	t.Helper()
	e, err := ledger.ParseEnvelope(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return e.Content
}

func blockIndex(c *audittest.Chain, ref string, seq int64) int {
	return slices.IndexFunc(c.Blocks, func(b ledger.Block) bool { return b.CaseRef == ref && b.CaseSeq == seq })
}

func TestOfficers_OnlyTheCasesIOMayAsk_FR_AUD_12_FR_AUTH_03(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	io := d.as(t, d.dsc(audittest.IO.Cert))
	// Another IO's case and no case give the same answer.
	other := d.as(t, d.dsc(audittest.IO2.Cert))
	s1, b1 := d.releases(t, other, relCase, "n")
	s2, b2 := d.releases(t, io, "999/2026", "n")
	if s1 != 404 || s2 != 404 || string(b1) != string(b2) {
		t.Errorf("another's case %d %q, unknown case %d %q", s1, b1, s2, b2)
	}
	for name, cert := range map[string]byte{"the Lab Manager": audittest.LM.Cert, "an analyst": audittest.AN.Cert,
		"the Auditor": audittest.AU.Cert, "an unregistered certificate": 200} {
		if status, body := d.releases(t, d.as(t, d.dsc(cert)), relCase, "n"); status != 403 || strings.Contains(string(body), "envelope") {
			t.Errorf("%s: %d %s, want 403", name, status, body)
		}
	}
	if res, err := d.as(t).Get(d.ts.URL + "/releases/318%2F2026?nonce=n"); err == nil {
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("no certificate: %d", res.StatusCode)
		}
	}
	if status, _ := d.releases(t, io, relCase, ""); status != 400 {
		t.Errorf("no nonce: %d, want 400", status)
	}
	if status, _ := d.releases(t, io, unrelCase, "n"); status != 409 {
		t.Errorf("not released: %d, want 409", status)
	}
}

func TestOfficers_AWithdrawnCertificateGetsNothing_FR_AUD_12_FR_SIG_03(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	audittest.StoreList(t, d.admin, d.pki.List(audittest.Time.Add(-time.Minute), d.pki.Revoked(audittest.IO.Cert, audittest.Time.Add(-time.Hour))))
	if status, body := d.releases(t, d.as(t, d.dsc(audittest.IO.Cert)), relCase, "n"); status != 403 {
		t.Errorf("withdrawn certificate: %d %s, want 403", status, body)
	}
}

func TestOfficers_AHeldCaseGivesNoRelease_FR_AUD_12_FR_WF_10(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	if err := d.a.Restored(t.Context()); err != nil {
		t.Fatal(err)
	}
	if status, body := d.releases(t, d.as(t, d.dsc(audittest.IO.Cert)), relCase, "n"); status != 423 || strings.Contains(string(body), "envelope") {
		t.Errorf("held: %d %s, want 423", status, body)
	}
}

// The two doors stay apart: an officer cannot give the Auditor blocks, and the main server cannot ask as an officer.
func TestOfficers_TheTwoAddressesShareNoCall_FR_AUD_12_NFR_SEC_02(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	before := count(t, d.admin, "blocks")
	io := d.as(t, d.dsc(audittest.IO.Cert))
	for _, call := range []string{"POST /blocks", "POST /events", "POST /checks", "GET /cases/318%2F2026?nonce=n",
		"GET /system-blocks", "GET /incidents", "POST /dblog", "POST /clock"} {
		method, path, _ := strings.Cut(call, " ")
		if status, _ := do(t, io, method, d.ts.URL+path, d.chain.Add(relCase).Envelope); status != 404 && status != 405 {
			t.Errorf("%s on the officers' address: %d", call, status)
		}
	}
	if count(t, d.admin, "blocks") != before {
		t.Error("an officer's call stored a block")
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/releases/318%2F2026?nonce=n", nil)
	cert, _ := d.pki.Officer(audittest.IO.Cert)
	req.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
	d.a.Handler().ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Errorf("GET /releases on the main server's address: %d", rec.Code)
	}
}

func mismatchBody(t *testing.T, ref string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"case": ref, "mark": "M-1", "expected": audittest.RepSHA1, "computed": audittest.RepSHA2})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func reportAlerts(t *testing.T, a *auditor.Auditor) (out []auditor.Alert) {
	t.Helper()
	all, err := a.Alerts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range all {
		if v.Kind == auditor.AlertReportMismatch {
			out = append(out, v)
		}
	}
	return out
}

func TestOfficers_AMismatchAlertNamesTheOfficerAndIsLimited_FR_AUD_12(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	send := func(n byte, ref string) int {
		status, _ := do(t, d.as(t, d.dsc(n)), "POST", d.ts.URL+"/alerts/report-mismatch", mismatchBody(t, ref))
		return status
	}
	if s := send(audittest.IO2.Cert, relCase); s != 404 {
		t.Errorf("alert for another's case: %d, want 404", s)
	}
	if s := send(audittest.LM.Cert, relCase); s != 403 {
		t.Errorf("alert by the Lab Manager: %d, want 403", s)
	}
	if got := reportAlerts(t, d.a); len(got) != 0 {
		t.Fatalf("a refused caller raised %d alerts", len(got))
	}
	if s := send(audittest.IO.Cert, relCase); s/100 != 2 {
		t.Fatalf("status %d", s)
	}
	got := reportAlerts(t, d.a)
	if len(got) != 1 || len(got[0].Differences) != 1 || !strings.Contains(got[0].Reason, audittest.IO.ID) {
		t.Fatalf("alerts %+v", got)
	}
	if df := got[0].Differences[0]; df.Case != relCase || df.Right != audittest.RepSHA1 || df.Found != audittest.RepSHA2 {
		t.Errorf("difference %+v", df)
	}
	// One officer's program, or anyone with that token, cannot fill the alerts.
	limited := false
	for range 30 {
		if send(audittest.IO.Cert, relCase) == 429 {
			limited = true
		}
	}
	if n := len(reportAlerts(t, d.a)); !limited || n > 10 {
		t.Errorf("31 alerts sent: %d stored, limited %v", n, limited)
	}
	// An officer's report alone holds nothing (SDS 7.1: only the Auditor's own findings).
	holds, err := d.a.Holds(t.Context())
	if err != nil || len(holds) != 0 {
		t.Errorf("holds %+v (%v)", holds, err)
	}
}

func TestOfficers_EveryCallIsInTheAuditorsAuditLog_FR_LOG_01(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	d.releases(t, d.as(t, d.dsc(audittest.IO.Cert)), relCase, "n")
	d.releases(t, d.as(t, d.dsc(audittest.IO2.Cert)), relCase, "n")
	log, err := d.a.AuditLog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for who, ok := range map[string]bool{audittest.IO.ID: true, audittest.IO2.ID: false} {
		if !slices.ContainsFunc(log, func(e auditor.AuditEntry) bool {
			return e.UserID == who && e.Role == "io" && strings.Contains(e.Target, relCase) && (e.Result == "ok") == ok
		}) {
			t.Errorf("no entry of %s (answered %v) in %+v", who, ok, log)
		}
	}
}
