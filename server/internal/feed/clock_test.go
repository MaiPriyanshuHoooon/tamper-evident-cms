package feed_test

// The Auditor is the clock (FR-AUD-08). The operating system's time service sets the clocks (SDS §12); the
// programs measure the difference and the Auditor raises the alert.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	func (s *feed.Sender) CheckClock(ctx) (time.Duration, error) // the main server's clock minus the Auditor's,
//	    with the network delay taken out; the Auditor records it. An error wrapping feed.ErrNoAnswer when the
//	    Auditor does not answer.
//	auditor.AlertClock = "clock": one alert while the difference stays above 60 seconds; Alert.Reason says so
//	a table clock_checks in the Auditor's database (SDS §2.5), add-only

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

// timeline is the true time and how far each server's clock is from it. A request takes there to arrive and its
// answer back to return.
type timeline struct {
	mu          sync.Mutex
	t           time.Time
	main        time.Duration // the main server's clock minus true time
	there, back time.Duration
}

func (l *timeline) read(off time.Duration) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.t.Add(off)
}

func (l *timeline) set(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f()
}

func (l *timeline) pass(d *time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.t = l.t.Add(*d)
}

type clockSite struct {
	line *timeline
	s    *feed.Sender
	aud  *auditor.Auditor
	a    *auditSide
	m    mainSide
	ts   func() // switches the Auditor off
}

func newClockSite(t *testing.T) *clockSite {
	t.Helper()
	m := newMain(t)
	u, admin := audittest.NewDB(t)
	key, cert := audittest.Key(t), audittest.NewCert(t, "auditor")
	line := &timeline{t: audittest.Time}
	aud := auditor.New(dbtest.As(t, u, "cms_auditor"), key, func() time.Time { return line.read(0) }, m.chain.PKI.Pool)
	real := aud.Handler()
	ts := audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		line.pass(&line.there)
		defer line.pass(&line.back) // runs before the answer is flushed
		real.ServeHTTP(w, r)
	}), auditor.ServerTLS(cert.TLS, m.cert.FP))
	s, err := feed.New(m.app, ts.URL, feed.ClientTLS(m.cert.TLS, cert.FP), key.Public(), func() time.Time { return line.read(line.main) })
	if err != nil {
		t.Fatal(err)
	}
	return &clockSite{line: line, s: s, aud: aud, a: &auditSide{admin: admin, key: key}, m: m, ts: ts.Close}
}

func (c *clockSite) check(t *testing.T, offset time.Duration) time.Duration {
	t.Helper()
	c.line.set(func() { c.line.main = offset })
	d, err := c.s.CheckClock(context.Background())
	if err != nil {
		t.Fatalf("CheckClock: %v", err)
	}
	return d
}

func (c *clockSite) alerts(t *testing.T) []auditor.Alert {
	t.Helper()
	all, err := c.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []auditor.Alert
	for _, a := range all {
		if a.Kind == auditor.AlertClock {
			out = append(out, a)
		}
	}
	return out
}

func near(got, want time.Duration) bool { return (got - want).Abs() <= time.Second }

func TestCheckClock_AlertsForMoreThan60SecondsForwardsOrBack_FR_AUD_08(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		offset time.Duration
		alerts int
	}{
		"the same":      {0, 0},
		"59 s ahead":    {59 * time.Second, 0},
		"59 s behind":   {-59 * time.Second, 0},
		"61 s ahead":    {61 * time.Second, 1},
		"61 s behind":   {-61 * time.Second, 1},
		"a day behind":  {-24 * time.Hour, 1},
		"an hour ahead": {time.Hour, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newClockSite(t)
			if d := s.check(t, c.offset); !near(d, c.offset) {
				t.Errorf("difference %v, want %v", d, c.offset)
			}
			got := s.alerts(t)
			if len(got) != c.alerts {
				t.Fatalf("%d alerts, want %d: %+v", len(got), c.alerts, got)
			}
			if c.alerts == 1 && got[0].Reason == "" {
				t.Error("the alert gives no reason")
			}
		})
	}
}

func TestCheckClock_OneAlertWhileTheClockStaysWrongAndANewOneLater_FR_AUD_08(t *testing.T) {
	t.Parallel()
	s := newClockSite(t)
	for range 3 {
		s.check(t, 2*time.Minute)
		s.line.set(func() { s.line.t = s.line.t.Add(time.Minute) })
	}
	if n := len(s.alerts(t)); n != 1 {
		t.Fatalf("%d alerts while the clock stays wrong, want 1", n)
	}
	s.check(t, 0) // corrected
	s.check(t, -2*time.Minute)
	if n := len(s.alerts(t)); n != 2 {
		t.Fatalf("%d alerts, want a second one", n)
	}
}

// A slow network is not a wrong clock: 70 seconds each way, and the clocks agree.
func TestCheckClock_TheNetworkDelayIsNotADifference_FR_AUD_08(t *testing.T) {
	t.Parallel()
	s := newClockSite(t)
	s.line.set(func() { s.line.there, s.line.back = 70*time.Second, 70*time.Second })
	if d := s.check(t, 0); !near(d, 0) {
		t.Errorf("difference %v, want none", d)
	}
	if got := s.alerts(t); len(got) != 0 {
		t.Fatalf("alerts %+v", got)
	}
	if d := s.check(t, 90*time.Second); !near(d, 90*time.Second) {
		t.Errorf("difference %v, want 90s", d)
	}
	if len(s.alerts(t)) != 1 {
		t.Fatal("a wrong clock behind a slow network raised no alert")
	}
}

func TestCheckClock_AuditorOffIsNoAnswer_FR_AUD_08(t *testing.T) {
	t.Parallel()
	s := newClockSite(t)
	s.ts()
	if _, err := s.s.CheckClock(context.Background()); !errors.Is(err, feed.ErrNoAnswer) {
		t.Fatalf("err = %v, want ErrNoAnswer", err)
	}
}

func TestCheckClock_IsRecordedOnTheAuditorAddOnly_FR_AUD_08(t *testing.T) {
	t.Parallel()
	s := newClockSite(t)
	s.check(t, 0)
	s.check(t, 2*time.Minute)
	if n := count(t, s.a.admin, "clock_checks"); n != 2 {
		t.Fatalf("%d rows in clock_checks, want 2", n)
	}
	for _, q := range []string{`UPDATE clock_checks SET time = now()`, `DELETE FROM clock_checks`, `TRUNCATE clock_checks`} {
		if _, err := s.a.admin.Exec(q); err == nil {
			t.Errorf("%s was allowed", q)
		}
	}
}
