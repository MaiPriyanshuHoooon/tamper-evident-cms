// F9.1, the copy of the gateway's recordings (FR-GW-01, ADR-038).
//
// Interface fixed by these tests:
//
//	Gateway, package dblog ("cms-server gatewaylog"):
//	  NewRecorder(ioDir, placeFile, auditorURL string, tlsCfg *tls.Config) (*Recorder, error)
//	  (*Recorder).Forward(ctx) error
//	      Sends every new byte of the sudo I/O logs under ioDir (NN/NN/NN/) to POST /gateway, and
//	      posts also when there is nothing new. A session is ended when its timing file has no write
//	      permission. A file removed or cut before the session ended is reported.
//	Auditor, package auditor:
//	  (*Auditor).Gateway() http.Handler        POST /gateway, served on a port of its own
//	  (*Auditor).ExpectGateway bool            a gateway is installed
//	  (*Auditor).CheckGateway(ctx) error       by the Auditor's clock: silence, a missing recording,
//	                                           a recording that has not ended
//	  (*Auditor).ExportRecordings(ctx, dir) ([]RecordedSession, error)
//	      Writes dir/<session>/<file>. RecordedSession{Session string; Number int64; Ended bool}.
//	Auditor database, add-only: gateway_parts.
package dblog_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/dblog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

type gateway struct {
	*site
	url   string
	io    string // the folder of the recordings on the gateway
	place string
}

func newGateway(t *testing.T) *gateway {
	t.Helper()
	g := &gateway{site: newSite(t, t.TempDir()), io: t.TempDir(), place: filepath.Join(t.TempDir(), "place")}
	g.aud.ExpectGateway = true
	cert := audittest.NewCert(t, "gateway")
	ts := audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.aud.Gateway().ServeHTTP(w, r)
	}), auditor.ServerTLS(g.server.TLS, cert.FP))
	g.url, g.main = ts.URL, cert
	return g
}

// recorder is a new recorder, as after a restart of "cms-server gatewaylog".
func (g *gateway) recorder() *dblog.Recorder {
	g.t.Helper()
	r, err := dblog.NewRecorder(g.io, g.place, g.url, feed.ClientTLS(g.main.TLS, g.server.FP))
	if err != nil {
		g.t.Fatalf("NewRecorder: %v", err)
	}
	return r
}

func (g *gateway) send() {
	g.t.Helper()
	if err := g.recorder().Forward(context.Background()); err != nil {
		g.t.Fatalf("Forward: %v", err)
	}
}

// write sets a file of recording number n, as sudo lays it out.
func (g *gateway) write(n, name, content string) {
	g.t.Helper()
	dir := filepath.Join(g.io, "00", "00", n)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		g.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// start makes a running session; its log file begins with the start time, as sudo writes it.
func (g *gateway) start(n, started, typed string) {
	g.t.Helper()
	g.write(n, "log", started+":asha:cms-gwssh::/dev/pts/0:24:80\n/\nconnect server\n")
	g.write(n, "timing", "4 0.1 1\n")
	g.write(n, "ttyout", typed)
}

func (g *gateway) end(n string) {
	g.t.Helper()
	if err := os.Chmod(filepath.Join(g.io, "00", "00", n, "timing"), 0o400); err != nil {
		g.t.Fatal(err)
	}
}

// export gives what the Auditor holds.
func (g *gateway) export() (map[string]auditor.RecordedSession, string) {
	g.t.Helper()
	dir := filepath.Join(g.t.TempDir(), "out")
	list, err := g.aud.ExportRecordings(context.Background(), dir)
	if err != nil {
		g.t.Fatalf("ExportRecordings: %v", err)
	}
	out := map[string]auditor.RecordedSession{}
	for _, s := range list {
		out[s.Session] = s
	}
	return out, dir
}

func (g *gateway) wantFile(dir, session, name, want string) {
	g.t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, session, name))
	if err != nil || string(got) != want {
		g.t.Errorf("%s/%s at the Auditor is %q (%v), want %q", session, name, got, err, want)
	}
}

func (g *gateway) check() {
	g.t.Helper()
	if err := g.aud.CheckGateway(context.Background()); err != nil {
		g.t.Fatalf("CheckGateway: %v", err)
	}
}

func (g *gateway) wantAlerts(words ...string) {
	g.t.Helper()
	got := g.alerts(auditor.AlertLog)
	if len(got) != len(words) {
		g.t.Fatalf("%d alerts, want %d: %+v", len(got), len(words), got)
	}
	for i, w := range words {
		if !strings.Contains(got[i].Reason, w) {
			g.t.Errorf("alert %d is %q, want it to say %q", i, got[i].Reason, w)
		}
	}
}

func (g *gateway) rows() (n int) {
	g.t.Helper()
	if err := g.admin.QueryRow(`SELECT count(*) FROM gateway_parts`).Scan(&n); err != nil {
		g.t.Fatal(err)
	}
	return n
}

const first = "1800000000-000001"

func TestRecordings_AreCopiedWhileTheSessionRuns_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "$ whoami\r\n")
	g.send()
	list, dir := g.export()
	if s, ok := list[first]; !ok || s.Ended || s.Number != 1 {
		t.Fatalf("the session at the Auditor: %+v", list)
	}
	g.wantFile(dir, first, "ttyout", "$ whoami\r\n")

	g.write("01", "ttyout", "$ whoami\r\nasha\r\n")
	g.send()
	rows := g.rows()
	g.send() // nothing new, after a restart
	if n := g.rows(); n != rows {
		t.Errorf("%d rows after sending nothing new, were %d", n, rows)
	}
	g.end("01")
	g.send()
	list, dir = g.export()
	if !list[first].Ended {
		t.Error("the Auditor does not have the session as ended")
	}
	g.wantFile(dir, first, "ttyout", "$ whoami\r\nasha\r\n")
	g.wantAlerts()
}

func TestRecordings_ALostAnswerStoresNothingTwice_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "one")
	g.send()
	rows := g.rows()
	if err := os.Remove(g.place); err != nil { // the gateway forgot where it was: all is sent again
		t.Fatal(err)
	}
	g.send()
	if n := g.rows(); n != rows {
		t.Errorf("%d rows, want %d", n, rows)
	}
	g.wantAlerts()
}

func TestRecordings_WhatHasArrivedCannotBeChanged_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "drop table x;")
	g.send()
	g.write("01", "ttyout", "select 1;")
	g.send()
	_, dir := g.export()
	g.wantFile(dir, first, "ttyout", "drop table x;")
	if len(g.alerts(auditor.AlertLog)) == 0 {
		t.Fatal("a rewritten recording raised no alert")
	}
	for _, q := range []string{`UPDATE gateway_parts SET data = ''`, `DELETE FROM gateway_parts`, `TRUNCATE gateway_parts`} {
		if _, err := g.admin.Exec(q); err == nil {
			t.Errorf("%s was not refused", q)
		}
		if _, err := g.svc.Exec(q); err == nil {
			t.Errorf("%s by cms_auditor was not refused", q)
		}
	}
}

func TestRecordings_ARemovedOrCutRecordingIsAlerted_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "a long line")
	r := g.recorder()
	if err := r.Forward(context.Background()); err != nil {
		t.Fatal(err)
	}
	g.write("01", "ttyout", "a")
	if err := r.Forward(context.Background()); err != nil {
		t.Fatal(err)
	}
	g.wantAlerts("cut short")
	g.start("02", "1800000050", "x")
	if err := r.Forward(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(g.io, "00", "00", "02")); err != nil {
		t.Fatal(err)
	}
	if err := r.Forward(context.Background()); err != nil {
		t.Fatal(err)
	}
	g.wantAlerts("cut short", "removed")
}

func TestRecordings_AFinishedRecordingMayBeClearedAway_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "x")
	g.end("01")
	g.send()
	if err := os.RemoveAll(filepath.Join(g.io, "00", "00", "01")); err != nil {
		t.Fatal(err)
	}
	g.send()
	g.wantAlerts()
}

func TestRecordings_SilenceOfTheGatewayIsAlerted_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.send() // nothing recorded: still a sign of life
	g.clk.T = g.clk.T.Add(50 * time.Second)
	g.check()
	g.wantAlerts()
	g.clk.T = g.clk.T.Add(11 * time.Second)
	g.check()
	g.check()
	g.wantAlerts("gateway")
}

func TestRecordings_AMissingRecordingIsAlerted_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "x")
	g.end("01")
	g.start("03", "1800000100", "z")
	g.end("03")
	g.send()
	g.check()
	g.wantAlerts() // number 2 may still be on its way
	g.clk.T = g.clk.T.Add(61 * time.Second)
	g.send()
	g.check()
	g.check()
	g.wantAlerts("number 2")
}

func TestRecordings_OneThatNeverEndsIsAlerted_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "x")
	g.send()
	g.clk.T = g.clk.T.Add(25 * time.Hour)
	g.send()
	g.check()
	g.check()
	g.wantAlerts("has not ended")
}

func TestRecordings_ANumberUsedAgainIsAlertedAndBothAreKept_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	g.start("01", "1800000000", "old")
	g.end("01")
	g.send()
	// The gateway's numbering was set back and the first recording written over.
	if err := os.RemoveAll(filepath.Join(g.io, "00")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(g.place); err != nil {
		t.Fatal(err)
	}
	g.start("01", "1800000999", "new")
	g.send()
	_, dir := g.export()
	g.wantFile(dir, first, "ttyout", "old")
	g.wantFile(dir, "1800000999-000001", "ttyout", "new")
	g.wantAlerts("used again")
}

func TestRecordings_OnlyTheFilesOfARecordingAreTaken_FR_GW_01(t *testing.T) {
	g := newGateway(t)
	body := `{"parts":[{"session":"../../etc","file":"ttyout","offset":0,"data":"eA=="},` +
		`{"session":"1800000000-000001","file":"../passwd","offset":0,"data":"eA=="}]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway", strings.NewReader(body))
	req.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{g.main.Leaf}}
	g.aud.Gateway().ServeHTTP(rec, req)
	if rec.Code/100 != 2 || g.rows() != 0 || len(g.alerts(auditor.AlertLog)) == 0 {
		t.Errorf("status %d, %d rows, %d alerts: want the parts named in an alert and not stored",
			rec.Code, g.rows(), len(g.alerts(auditor.AlertLog)))
	}
	// The main server's link takes no recordings.
	rec = httptest.NewRecorder()
	g.aud.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway", strings.NewReader(body)))
	if rec.Code != http.StatusNotFound {
		t.Errorf("the main server's link answered %d to /gateway", rec.Code)
	}
}
