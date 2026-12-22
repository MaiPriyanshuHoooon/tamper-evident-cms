package auditor_test

// F6.7 (FR-AUD-04): a full check at once after any live alert (FR-ALR-02), and
// on demand.
//
// Interface fixed by these tests:
//   - (*Auditor).Watch starts a full check as soon as a command alert or a log
//     alert is stored, without waiting for the hour or the next comparison. An
//     alert that comes while a check is running gets a check of its own after
//     it: the running one may have read before the change.
//   - POST /checks/full on (*Auditor).Handler (SDS §11, "Main → Auditor: ask for a
//     full check at once"): the main server's certificate, as for /blocks; 2xx
//     without waiting for the check; 403 without a client certificate. Watch
//     runs the check, with the same rule for one that comes during a check.
//
// The Auditor's clock stands still where a test says so: no check can come from
// the hour or from the 30-second comparison.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

const fullChecks = `checks WHERE kind = 'full'`

// call serves one request with the main server's certificate, or with none.
func (s *site) call(t *testing.T, path, body string, certified bool) int {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.TLS = &tls.ConnectionState{}
	if certified {
		r.TLS.PeerCertificates = []*x509.Certificate{{}} // ServerTLS has verified it
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	t.Cleanup(cancel)
	r = r.WithContext(ctx)
	rec := httptest.NewRecorder()
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		s.aud.Handler().ServeHTTP(rec, r)
	}()
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatalf("POST %s did not answer within 5 seconds", path)
	}
	return rec.Code
}

// byHandRecord is one csvlog record of a sign-in as postgres on the main server:
// an alert.
func byHandRecord(session string, line int) string {
	f := make([]string, 26)
	f[0] = "2026-12-15 09:00:00.000 UTC"
	f[1], f[4], f[5], f[6] = "postgres", "[local]", session, strconv.Itoa(line)
	f[12], f[13] = "00000", "statement: UPDATE items SET seal_no = 'S-9999'"
	return `"` + strings.Join(f, `","`) + `"` + "\n"
}

// watching is a site whose loop has finished its first comparison and full check.
func watching(t *testing.T) (*site, func(what string, ok func() bool)) {
	t.Helper()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	until := watch(t, s, s.ro)
	until("the first checks", func() bool {
		return s.countRows(t, fullChecks) == 1 && s.countRows(t, `checks WHERE kind = 'quick'`) == 1
	})
	return s, until
}

// settle gives the loop some ticks in which nothing more should start.
func settle(until func(string, func() bool)) {
	n := 0
	until("some ticks", func() bool { n++; return n > 25 })
}

const sealChange = `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`

// The change made by hand is found at once, not after up to 30 seconds.
func TestWatch_CommandAlertStartsAFullCheckAtOnce_FR_AUD_04(t *testing.T) {
	t.Parallel()
	s, until := watching(t)
	s.tamper(t, sealChange, caseA)
	if code := s.call(t, "/dblog", byHandRecord("f.1", 1), true); code != http.StatusNoContent {
		t.Fatalf("POST /dblog: %d", code)
	}
	until("the full check after the alert, and what it found", func() bool {
		return s.countRows(t, fullChecks) == 2 && len(ofKind(s.alerts(t), auditor.AlertMismatch)) == 1
	})
	// One alert, one check: the same record sent again, and time that stands, start none.
	s.call(t, "/dblog", byHandRecord("f.1", 1), true)
	settle(until)
	if n := s.countRows(t, fullChecks); n != 2 {
		t.Errorf("%d full checks, want 2", n)
	}
}

// FR-AUD-04 says any alert of FR-ALR-02: also a log that stops.
func TestWatch_LogAlertStartsAFullCheck_FR_AUD_04(t *testing.T) {
	t.Parallel()
	s, until := watching(t)
	s.clk.advance(30 * time.Second)
	until("the second comparison", func() bool { return s.countRows(t, `checks WHERE kind = 'quick'`) == 2 })
	settle(until)
	if n := s.countRows(t, fullChecks); n != 1 {
		t.Fatalf("%d full checks after 30 seconds, want 1", n)
	}
	s.clk.advance(30 * time.Second) // no record of the log for a minute
	until("the log alert", func() bool { return len(ofKind(s.alerts(t), auditor.AlertLog)) > 0 })
	until("the full check after it", func() bool { return s.countRows(t, fullChecks) == 2 })
	if a := ofKind(s.alerts(t), auditor.AlertNoComparison); len(a) != 0 {
		t.Fatalf("the check could come from %+v", a)
	}
}

// A request or an alert during a check is not lost.
func TestWatch_AskedDuringACheckRunsAnother_FR_AUD_04(t *testing.T) {
	t.Parallel()
	for name, ask := range map[string]func(t *testing.T, s *site){
		"a command alert": func(t *testing.T, s *site) {
			if code := s.call(t, "/dblog", byHandRecord("g.1", 1), true); code != http.StatusNoContent {
				t.Fatalf("POST /dblog: %d", code)
			}
		},
		"asked for by the main server, twice": func(t *testing.T, s *site) {
			for range 2 {
				if code := s.call(t, "/checks/full", "", true); code/100 != 2 {
					t.Fatalf("POST /checks/full: %d, want 2xx", code)
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			// The first checks cannot read the table of users until it is let go.
			lock, err := s.main.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Rollback()
			if _, err := lock.Exec(`LOCK TABLE public.users IN ACCESS EXCLUSIVE MODE`); err != nil {
				t.Fatal(err)
			}
			until := watch(t, s, s.ro)
			until("the comparison and the full check wait", func() bool {
				return count(t, s.main, `pg_stat_activity WHERE datname = current_database()
					AND usename = 'cms_auditor_ro' AND wait_event_type = 'Lock'`) == 2
			})
			ask(t, s)
			settle(until)
			if err := lock.Rollback(); err != nil {
				t.Fatal(err)
			}
			until("the running check and one more", func() bool { return s.countRows(t, fullChecks) == 2 })
			settle(until)
			if n := s.countRows(t, fullChecks); n != 2 {
				t.Errorf("%d full checks, want 2", n)
			}
		})
	}
}

func TestChecks_MainServerAsksForOneAtOnce_FR_AUD_04(t *testing.T) {
	t.Parallel()
	s, until := watching(t)
	s.tamper(t, sealChange, caseA)
	if code := s.call(t, "/checks/full", "", false); code != http.StatusForbidden {
		t.Errorf("POST /checks/full without a certificate: %d, want 403", code)
	}
	settle(until)
	if n := s.countRows(t, fullChecks); n != 1 {
		t.Fatalf("%d full checks after a refused request, want 1", n)
	}
	if code := s.call(t, "/checks/full", "", true); code/100 != 2 {
		t.Fatalf("POST /checks/full: %d, want 2xx", code)
	}
	until("the check asked for, and what it found", func() bool {
		return s.countRows(t, fullChecks) == 2 && len(ofKind(s.alerts(t), auditor.AlertMismatch)) == 1
	})
}

// FR-ALR-02: the alert is due within 60 seconds, so the log is taken while a full
// check runs, however long the check is.
func TestLog_IsTakenWhileAFullCheckRuns_FR_ALR_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	lock, err := s.main.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := lock.Exec(`LOCK TABLE public.users IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	until := watch(t, s, s.ro)
	until("the comparison and the full check wait", func() bool {
		return count(t, s.main, `pg_stat_activity WHERE datname = current_database()
			AND usename = 'cms_auditor_ro' AND wait_event_type = 'Lock'`) == 2
	})
	// call fails the test when there is no answer within 5 seconds.
	if code := s.call(t, "/dblog", byHandRecord("h.1", 1), true); code != http.StatusNoContent {
		t.Fatalf("POST /dblog: %d", code)
	}
	if a := ofKind(s.alerts(t), auditor.AlertCommand); len(a) != 1 {
		t.Fatalf("%d command alerts while the check runs, want 1", len(a))
	}
}
