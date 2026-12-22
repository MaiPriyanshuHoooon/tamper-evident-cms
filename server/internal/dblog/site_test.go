// Package dblog_test: F6.6, the live alert from the database's command log
// (FR-ALR-02, SDS §6, §11, G-02).
//
// Interface fixed by these tests:
//
//	Main server, package dblog ("cms-server dblog", SDS §6):
//	  New(logDir, placeFile, auditorURL string, tlsCfg *tls.Config) (*Forwarder, error)
//	      tlsCfg is feed.ClientTLS. placeFile remembers the reading place.
//	  (*Forwarder).Forward(ctx) error
//	      Sends every complete new record of the *.csv files of logDir to the
//	      Auditor, without the detail column. It returns nil when the Auditor has
//	      stored all of it. On an error the place does not move past what the
//	      Auditor has not acknowledged. A file that was cut short, replaced or
//	      removed with records that may be unread is reported to the Auditor.
//	Auditor, package auditor:
//	  POST /blocks's handler also serves POST /dblog (pinned mutual TLS). It
//	      answers 2xx only after the lines and their alerts are stored.
//	  Auditor.LogRules = LogRules{AuditorAddress string; Admins map[string]string}
//	      The Auditor server's address, and each Super Admin database account with
//	      the address of its computer. Server 1 itself is "[local]".
//	  (*Auditor).Probe(ctx, main *sql.DB) error
//	      One statement on the main database (as cms_auditor_ro) with a new random
//	      value in its text, which must come back through the log.
//	  (*Auditor).CheckLog(ctx) error
//	      By the Auditor's clock: alerts when a probe has not come back within 30 to
//	      60 seconds, or when no log record has arrived for 60 seconds.
//	  (*Auditor).Notices(ctx) ([]LogLine, error), oldest first.
//	  LogLine{Time time.Time; Account, Address, Program, SQLState, Command string}
//	      Command is the statement with every literal, quoted text and comment
//	      taken out. No error message, detail or context is kept.
//	Built on the alert store of F6.3 (Alerts, Alert{No, Time, Kind}, table
//	alerts), with two new kinds and one new field:
//	  AlertCommand ("command"): a sign-in or command that is not expected. One for
//	      each database session; Alert.Lines []LogLine holds that session's lines,
//	      also those that arrive later.
//	  AlertLog ("log"): the log stopped, lost records or could not be read.
//	Auditor database, add-only (SDS §2.5): db_log.
package dblog_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/dblog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

// site is a real Auditor behind its real TLS handler, and the main server's side.
type site struct {
	t          *testing.T
	admin, svc *sql.DB // the Auditor's database: superuser and cms_auditor
	key        *auditor.Key
	clk        *audittest.Clock
	aud        *auditor.Auditor
	server     audittest.Cert
	main       audittest.Cert
	ts         *httptest.Server
	logs       string // the log directory read
	place      string

	mu      sync.Mutex
	sent    []byte // every body received on /dblog
	loseAck bool   // the Auditor stores, but its answer is lost
	down    bool   // the Auditor cannot be reached
}

func newSite(t *testing.T, logDir string) *site {
	t.Helper()
	u, admin := audittest.NewDB(t)
	s := &site{
		t: t, admin: admin, svc: dbtest.As(t, u, "cms_auditor"), key: audittest.Key(t),
		clk:    &audittest.Clock{T: audittest.Time},
		server: audittest.NewCert(t, "auditor"), main: audittest.NewCert(t, "main"),
		logs: logDir, place: filepath.Join(t.TempDir(), "place"),
	}
	s.restartAuditor()
	s.ts = audittest.ServeTLS(t, http.HandlerFunc(s.serve), auditor.ServerTLS(s.server.TLS, s.main.FP))
	return s
}

func (s *site) restartAuditor() {
	a := auditor.New(s.svc, s.key, s.clk.Now, x509.NewCertPool())
	a.LogRules = auditor.LogRules{
		AuditorAddress: "127.0.0.1",
		Admins:         map[string]string{"cms_admin_asha": "127.0.0.1"},
	}
	s.mu.Lock()
	s.aud = a
	s.mu.Unlock()
}

func (s *site) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	a, down, lose := s.aud, s.down, s.loseAck
	s.mu.Unlock()
	if down {
		http.Error(w, "unreachable", http.StatusServiceUnavailable)
		return
	}
	var body strings.Builder
	r.Body = io.NopCloser(io.TeeReader(r.Body, &body))
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, r)
	s.mu.Lock()
	s.sent = append(s.sent, body.String()...)
	s.mu.Unlock()
	if lose {
		http.Error(w, "answer lost", http.StatusBadGateway)
		return
	}
	w.WriteHeader(rec.Code)
	w.Write(rec.Body.Bytes())
}

func (s *site) set(down, loseAck bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down, s.loseAck = down, loseAck
}

func (s *site) received() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.sent)
}

// forwarder is a new forwarder, as after a restart of "cms-server dblog".
func (s *site) forwarder() *dblog.Forwarder {
	s.t.Helper()
	f, err := dblog.New(s.logs, s.place, s.ts.URL, feed.ClientTLS(s.main.TLS, s.server.FP))
	if err != nil {
		s.t.Fatalf("dblog.New: %v", err)
	}
	return f
}

func (s *site) forward() {
	s.t.Helper()
	if err := s.forwarder().Forward(context.Background()); err != nil {
		s.t.Fatalf("Forward: %v", err)
	}
}

func (s *site) alerts(kind string) []auditor.Alert {
	s.t.Helper()
	all, err := s.aud.Alerts(context.Background())
	if err != nil {
		s.t.Fatalf("Alerts: %v", err)
	}
	return slices.DeleteFunc(all, func(a auditor.Alert) bool { return a.Kind != kind })
}

func (s *site) commandAlerts() []auditor.Alert { return s.alerts(auditor.AlertCommand) }

func (s *site) notices() []auditor.LogLine {
	s.t.Helper()
	n, err := s.aud.Notices(context.Background())
	if err != nil {
		s.t.Fatalf("Notices: %v", err)
	}
	return n
}

// quiet fails when anything was alerted.
func (s *site) quiet() {
	s.t.Helper()
	for _, kind := range []string{auditor.AlertCommand, auditor.AlertLog} {
		if got := s.alerts(kind); len(got) != 0 {
			s.t.Errorf("%d %q alerts, want none: %+v", len(got), kind, got)
		}
	}
}

func commands(lines []auditor.LogLine) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.Command + "\n")
	}
	return b.String()
}

// oneAlert returns the only command alert, checking who it names.
func (s *site) oneAlert(account, address string) auditor.Alert {
	s.t.Helper()
	got := s.commandAlerts()
	if len(got) != 1 {
		s.t.Fatalf("%d command alerts, want 1: %+v", len(got), got)
	}
	a := got[0]
	if len(a.Lines) == 0 || a.No < 1 {
		s.t.Fatalf("alert = %+v, want its number and lines", a)
	}
	if l := a.Lines[0]; l.Account != account || !strings.HasPrefix(l.Address, address) {
		s.t.Fatalf("alert names %q from %q, want %q from %q", l.Account, l.Address, account, address)
	}
	return a
}

// record is one line of a PostgreSQL 16 csvlog (26 columns), for the cases that
// a real server cannot be made to write on demand.
func record(account, address, session string, line int, command string) string {
	q := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	f := make([]string, 26)
	f[0] = "2026-12-15 09:00:00.000 UTC"
	f[1], f[2], f[3] = q(account), q("cms"), "4242"
	f[4], f[5], f[6] = q(address), session, strconv.Itoa(line)
	f[7] = q("idle")
	f[8] = "2026-12-15 08:59:00 UTC"
	f[10], f[11], f[12] = "0", "LOG", "00000"
	f[13] = q("statement: " + command)
	f[22], f[23], f[25] = "", q("client backend"), "0"
	return strings.Join(f, ",") + "\n"
}

// appendLog writes to a log file of a made-up log directory.
func appendLog(t *testing.T, dir, name, text string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

const (
	day1 = "postgresql-2026-12-15_000000.csv"
	day2 = "postgresql-2026-12-16_000000.csv"
)

// post sends a body to the Auditor with a client certificate.
func (s *site) post(cert tls.Certificate, body string) (int, error) {
	pool := x509.NewCertPool()
	pool.AddCert(s.server.Leaf)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{cert}}}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 30 * time.Second}
	res, err := c.Post(s.ts.URL+"/dblog", "text/csv", strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}
