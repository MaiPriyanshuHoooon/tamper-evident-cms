package dblog_test

// "Or if the log stops" (FR-ALR-02) and "Proof that the log is running" (SDS §6).

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

func (s *site) advance(d time.Duration) { s.clk.T = s.clk.T.Add(d) }

func (s *site) wantStopped(want int, when string) {
	s.t.Helper()
	if err := s.aud.CheckLog(context.Background()); err != nil {
		s.t.Fatalf("%s: CheckLog: %v", when, err)
	}
	if got := s.alerts(auditor.AlertLog); len(got) != want {
		s.t.Fatalf("%s: %d log alerts, want %d", when, len(got), want)
	}
}

func TestCheckLog_NoRecordFor60Seconds_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	s.advance(59 * time.Second)
	s.wantStopped(0, "59 s after the start")
	s.advance(2 * time.Second)
	s.wantStopped(1, "61 s with no record at all")
	s.advance(time.Minute)
	s.wantStopped(1, "the same silence")

	appendLog(t, dir, day1, line("cms_app", "l.1", "SELECT 1"))
	s.forward()
	s.advance(59 * time.Second)
	s.wantStopped(1, "59 s after a record")
	s.advance(2 * time.Second)
	s.wantStopped(2, "silent again")

	appendLog(t, dir, day1, line("cms_app", "l.2", "SELECT 2"))
	s.forward()
	s.restartAuditor()
	s.advance(2 * time.Minute)
	s.wantStopped(3, "silent across a restart of the Auditor")
}

// probing gives the Auditor's own reading connection to a running cluster.
func probing(t *testing.T) (*cluster, *site, *sql.DB) {
	t.Helper()
	c := newCluster(t)
	s := newSite(t, c.logs)
	return c, s, c.open(t, c.tcp("cms_auditor_ro", "cms"))
}

func (s *site) probe(ro *sql.DB) {
	s.t.Helper()
	if err := s.aud.Probe(context.Background(), ro); err != nil {
		s.t.Fatalf("Probe: %v", err)
	}
}

func TestProbe_ComesBackThroughTheLog_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c, s, ro := probing(t)
	for i := range 3 {
		s.probe(ro)
		c.flushed(t)
		s.forward()
		s.advance(30 * time.Second)
		s.wantStopped(0, "probe "+string(rune('1'+i))+" came back")
	}
	if got := s.commandAlerts(); len(got) != 0 {
		t.Fatalf("the probes raised %+v", got)
	}
	// One that does not come back, with other records still arriving.
	s.probe(ro)
	c.flushed(t) // written, but not forwarded
	quiet := t.TempDir()
	appendLog(t, quiet, day1, line("cms_app", "m.1", "SELECT 1"))
	s.logs, s.place = quiet, filepath.Join(quiet, "place")
	s.advance(20 * time.Second)
	s.forward()
	s.wantStopped(0, "20 s: not yet due")
	s.advance(40 * time.Second)
	appendLog(t, quiet, day1, line("cms_app", "m.2", "SELECT 2"))
	s.forward()
	s.wantStopped(1, "60 s without the probed value, though records arrive")
}

// The value counts only in the Auditor's own command, from the Auditor server.
func TestProbe_EchoByAnotherAccountDoesNotCount_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c, s, ro := probing(t)
	s.probe(ro)
	c.flushed(t)
	// The same records, rewritten as if cms_app on Server 1 had made them.
	text := strings.ReplaceAll(c.logText(t), `"cms_auditor_ro"`, `"cms_app"`)
	for _, part := range strings.Split(text, `"127.0.0.1:`)[1:] {
		port, _, _ := strings.Cut(part, `"`)
		text = strings.ReplaceAll(text, `"127.0.0.1:`+port+`"`, `"[local]"`)
	}
	echo := t.TempDir()
	if err := os.WriteFile(filepath.Join(echo, day1), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s.logs = echo
	s.forward()
	s.advance(61 * time.Second)
	appendLog(t, echo, day1, line("cms_app", "n.1", "SELECT 1"))
	s.forward()
	s.wantStopped(1, "only an echo came back")
}

// Switching the statement log off on the running server is noticed: the
// superuser turns it off for the Auditor's own account.
func TestProbe_LogSwitchedOff_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c, s, ro := probing(t)
	s.probe(ro)
	c.flushed(t)
	s.forward()
	s.wantStopped(0, "logging on")
	ro.Close()

	c.run(t, byHand(c.socket("postgres", "postgres")), `ALTER ROLE cms_auditor_ro SET log_statement = 'none'`)
	s.advance(30 * time.Second)
	ro = c.open(t, c.tcp("cms_auditor_ro", "cms"))
	s.probe(ro)
	ro.Close()
	s.advance(61 * time.Second)
	c.stop(t)
	s.forward() // other records still arrive
	s.wantStopped(1, "the statement log is off")
	if got := s.commandAlerts(); len(got) != 1 || got[0].Lines[0].Account != "postgres" {
		t.Fatalf("command alerts = %+v, want the command that switched the log off", got)
	}
}
