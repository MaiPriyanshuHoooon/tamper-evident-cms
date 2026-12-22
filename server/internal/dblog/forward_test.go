package dblog_test

// The reading place: nothing lost, nothing alerted twice, and a log that loses
// records is itself alerted (FR-ALR-02, SDS §6).

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

func line(account, session, command string) string {
	return record(account, "[local]", session, 1, command)
}

func (s *site) wantCounts(commandAlerts, logAlerts int, when string) {
	s.t.Helper()
	c, l := s.commandAlerts(), s.alerts(auditor.AlertLog)
	if len(c) != commandAlerts || len(l) != logAlerts {
		s.t.Fatalf("%s: %d command and %d log alerts, want %d and %d", when, len(c), len(l), commandAlerts, logAlerts)
	}
}

func (s *site) forwardFails(when string) {
	s.t.Helper()
	if err := s.forwarder().Forward(context.Background()); err == nil {
		s.t.Fatalf("%s: Forward = nil, want an error", when)
	}
}

func TestForward_AuditorAwayThenBack_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	s.set(true, false)
	appendLog(t, dir, day1, line("postgres", "f.1", "SELECT 1"))
	s.forwardFails("the Auditor is away")
	// The log rotates while the Auditor is away. That is ordinary.
	appendLog(t, dir, day1, line("postgres", "f.2", "SELECT 2"))
	appendLog(t, dir, day2, line("postgres", "f.3", "SELECT 3"))
	s.forwardFails("still away")
	s.set(false, false)
	s.forward()
	s.wantCounts(3, 0, "back")
}

// The place survives a restart, and a lost answer makes no second alert.
func TestForward_NothingTwiceAfterRestart_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	appendLog(t, dir, day1, line("postgres", "g.1", "SELECT 1"))
	s.set(false, true)
	s.forwardFails("the answer is lost")
	s.set(false, false)
	s.forward()
	s.wantCounts(1, 0, "sent again")

	before := len(s.received())
	s.restartAuditor()
	s.forward()
	if len(s.received()) != before {
		t.Error("a restarted forwarder sent records again")
	}
	appendLog(t, dir, day1, line("postgres", "g.2", "SELECT 2"))
	s.forward()
	s.wantCounts(2, 0, "one more record")
	if strings.Count(s.received(), "SELECT 1") > 2 {
		t.Error("the first record was sent again after it was acknowledged")
	}
}

// A record that is still being written waits, even after a line break inside it.
func TestForward_HalfWrittenRecordWaits_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	two := line("postgres", "h.2", "SELECT\n 2 FROM cases")
	cut := strings.Index(two, "SELECT\n") + len("SELECT\n")
	appendLog(t, dir, day1, line("postgres", "h.1", "SELECT 1")+two[:cut])
	s.forward()
	s.wantCounts(1, 0, "half written")
	appendLog(t, dir, day1, two[cut:])
	s.forward()
	s.wantCounts(2, 0, "finished")
	var last auditor.Alert = s.commandAlerts()[1]
	if !strings.Contains(commands(last.Lines), "FROM cases") {
		t.Errorf("the finished record was not read whole: %q", commands(last.Lines))
	}
}

func TestForward_LostRecordsAreAlerted_FR_ALR_02(t *testing.T) {
	t.Parallel()
	one := line("cms_app", "i.1", "SELECT 1") + line("cms_app", "i.2", "SELECT 2")
	for name, tc := range map[string]func(t *testing.T, s *site, path string){
		"cut short": func(t *testing.T, s *site, path string) {
			if err := os.Truncate(path, 0); err != nil {
				t.Fatal(err)
			}
		},
		"replaced by a longer file": func(t *testing.T, s *site, path string) {
			other := strings.Repeat(line("cms_app", "i.9", "SELECT 9"), 5)
			if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"the file being written removed": func(t *testing.T, s *site, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		},
		"an unread file removed": func(t *testing.T, s *site, path string) {
			s.set(true, false)
			appendLog(t, s.logs, day1, line("postgres", "i.3", "SELECT 3"))
			s.forwardFails("the Auditor is away")
			appendLog(t, s.logs, day2, line("cms_app", "i.4", "SELECT 4"))
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			s.set(false, false)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			s := newSite(t, dir)
			appendLog(t, dir, day1, one)
			s.forward()
			s.wantCounts(0, 0, "before")
			tc(t, s, filepath.Join(dir, day1))
			s.forward()
			s.wantCounts(0, 1, "after")
			s.forward()
			s.wantCounts(0, 1, "the same loss once")
		})
	}
}

// Old files that were fully read may be cleared away, and the server's other
// files in the log directory are not the command log.
func TestForward_OrdinaryHousekeepingIsQuiet_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	appendLog(t, dir, day1, line("cms_app", "j.1", "SELECT 1"))
	appendLog(t, dir, "postgresql-2026-12-15_000000.log", "LOG:  ending log output to stderr\n")
	s.forward()
	appendLog(t, dir, day2, line("cms_app", "j.2", "SELECT 2"))
	s.forward()
	if err := os.Remove(filepath.Join(dir, day1)); err != nil {
		t.Fatal(err)
	}
	s.forward()
	s.wantCounts(0, 0, "after clearing an old file")
	appendLog(t, dir, day2, line("postgres", "j.3", "SELECT 3"))
	s.forward() // and reading goes on
	s.wantCounts(1, 0, "a later record")
}

// The alert is stored before the line counts as taken: if it cannot be stored,
// the line comes again.
func TestForward_AlertNotStoredIsNotAcknowledged_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	exec := func(q string) {
		t.Helper()
		if _, err := s.admin.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`REVOKE INSERT ON alerts FROM cms_auditor`)
	appendLog(t, dir, day1, line("postgres", "k.1", "SELECT 1"))
	s.forwardFails("the alert cannot be stored")
	exec(`GRANT INSERT ON alerts TO cms_auditor`)
	s.forward()
	s.wantCounts(1, 0, "stored")
}
