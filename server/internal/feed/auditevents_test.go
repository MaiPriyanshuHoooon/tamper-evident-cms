package feed_test

// The audit entries on their way to the Auditor server (FR-LOG-01, SDS §11 POST /events, §12): they wait in
// audit_queue and are removed only when the Auditor has stored them.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	func (s *feed.Sender) SendEvents(ctx) (int, error)  // sends the whole queue in order; how many left it
//	func (s *feed.Sender) AlertQueue(ctx) (bool, error) // true when it raised an alert now: the oldest entry
//	    has waited more than 5 minutes by the Sender's clock; once, until the queue has been emptied. The alert
//	    is an entry with action "audit.overdue" and result "alert".
//	func (a *auditor.Auditor) AuditLog(ctx) ([]auditor.AuditEntry, error) // as received, oldest first
//	auditor.AlertAuditLog = "audit_log"                                   // a gap, or a number used twice
//
// The number that goes with an entry has no gap when a transaction that queued one is rolled back, so that a gap
// means that an entry was taken out of the queue.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

func entry(i int) auditlog.Event {
	return auditlog.Event{Time: audittest.Time.Add(time.Duration(i) * time.Second), UserID: "u-an", Role: "analyst",
		IP: "10.0.0.5", Action: "comment.added", Target: fmt.Sprintf("%d/2026", i), Result: "ok"}
}

func (m mainSide) queue(t *testing.T, from, to int) {
	t.Helper()
	tx, err := m.app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := from; i <= to; i++ {
		if err := auditlog.Queue(context.Background(), tx, entry(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func (a *auditSide) reader(t *testing.T, m mainSide) *auditor.Auditor {
	t.Helper()
	return auditor.New(a.admin, a.key, (&audittest.Clock{T: audittest.Time}).Now, m.chain.PKI.Pool)
}

// wantLog wants entries 1 to n on the Auditor, each once and in order, with every field as it was made.
func (a *auditSide) wantLog(t *testing.T, m mainSide, targets ...int) {
	t.Helper()
	got, err := a.reader(t, m).AuditLog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(targets) {
		t.Fatalf("the Auditor has %d entries, want %d: %+v", len(got), len(targets), got)
	}
	for i, n := range targets {
		want := entry(n)
		e := got[i].Event
		if !e.Time.Equal(want.Time) || e.UserID != want.UserID || e.Role != want.Role || e.IP != want.IP ||
			e.Action != want.Action || e.Target != want.Target || e.Result != want.Result {
			t.Fatalf("entry %d on the Auditor: %+v, want %+v", i, e, want)
		}
	}
}

func upToInt(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

func (a *auditSide) logAlerts(t *testing.T) int {
	t.Helper()
	return count(t, a.admin, `alerts WHERE kind = 'audit_log'`)
}

func sendEvents(t *testing.T, s *feed.Sender, want int) {
	t.Helper()
	n, err := s.SendEvents(context.Background())
	if err != nil {
		t.Fatalf("SendEvents: %v", err)
	}
	if n != want {
		t.Fatalf("SendEvents = %d, want %d", n, want)
	}
}

func eventsFail(t *testing.T, s *feed.Sender, m mainSide, left int) {
	t.Helper()
	if _, err := s.SendEvents(context.Background()); err == nil {
		t.Fatal("SendEvents returned no error")
	}
	if got := count(t, m.admin, "audit_queue"); got != left {
		t.Fatalf("%d entries wait, want %d: an entry is removed only when the Auditor has it", got, left)
	}
}

func eventsSetup(t *testing.T) (mainSide, *auditSide, *feed.Sender) {
	t.Helper()
	m := newMain(t)
	a := newAudit(t, m)
	return m, a, m.sender(t, a.ts.URL, a.cert, a.key.Public())
}

func TestSendEvents_DeliversInOrderAndEmptiesTheQueue_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m, a, s := eventsSetup(t)
	m.queue(t, 1, 3)
	sendEvents(t, s, 3)
	a.wantLog(t, m, 1, 2, 3)
	if count(t, m.admin, "audit_queue") != 0 {
		t.Fatal("delivered entries still wait")
	}
	sendEvents(t, s, 0)
	m.queue(t, 4, 5)
	sendEvents(t, s, 2)
	a.wantLog(t, m, upToInt(5)...)
	if n := a.logAlerts(t); n != 0 {
		t.Fatalf("%d alerts for an honest queue", n)
	}
}

func TestSendEvents_KeepsTheQueueWhileTheAuditorIsOffAndSendsAfterARestart_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m, a, s := eventsSetup(t)
	a.set(func(int) int { return http.StatusServiceUnavailable }, nil)
	m.queue(t, 1, 3)
	eventsFail(t, s, m, 3)
	a.ts.CloseClientConnections()
	// The main server starts again: a new Sender on the same database.
	s = m.sender(t, a.ts.URL, a.cert, a.key.Public())
	eventsFail(t, s, m, 3)
	m.queue(t, 4, 4)
	a.set(nil, nil)
	sendEvents(t, s, 4)
	a.wantLog(t, m, upToInt(4)...)
}

func TestSendEvents_AnAnswerThatIsLostStoresNothingTwice_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m, a, s := eventsSetup(t)
	// The Auditor stores; the answer does not arrive.
	a.set(nil, func(_ int, res *httptest.ResponseRecorder) { res.Code = http.StatusInternalServerError })
	m.queue(t, 1, 3)
	eventsFail(t, s, m, 3)
	a.wantLog(t, m, 1, 2, 3)
	a.set(nil, nil)
	sendEvents(t, s, 3)
	a.wantLog(t, m, 1, 2, 3)
	if n := a.logAlerts(t); n != 0 {
		t.Fatalf("%d alerts for entries sent again", n)
	}
}

// Only the Auditor's own word that it has stored them removes entries: 204 No Content.
func TestSendEvents_AnotherAnswerKeepsTheQueue_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m, a, s := eventsSetup(t)
	m.queue(t, 1, 2)
	for i, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusConflict, http.StatusFound, http.StatusInternalServerError} {
		a.set(func(int) int { return status }, nil)
		eventsFail(t, s, m, 2)
		if a.calls() <= i {
			t.Fatal("the Auditor was not asked")
		}
	}
}

func TestSendEvents_ALongBacklogAllArrives_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m, a, s := eventsSetup(t)
	m.queue(t, 1, 2500)
	sendEvents(t, s, 2500)
	a.wantLog(t, m, upToInt(2500)...)
	if count(t, m.admin, "audit_queue") != 0 {
		t.Fatal("entries still wait")
	}
}

func TestSendEvents_ARolledBackEntryIsNoGap_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m, a, s := eventsSetup(t)
	m.queue(t, 1, 1)
	tx, err := m.app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := auditlog.Queue(context.Background(), tx, entry(9)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	m.queue(t, 2, 2)
	sendEvents(t, s, 2)
	a.wantLog(t, m, 1, 2)
	if n := a.logAlerts(t); n != 0 {
		t.Fatalf("%d alerts, want none", n)
	}
}

// cms_app may delete from the queue (it does after sending). An entry deleted before it was sent is seen on the
// Auditor when the next one arrives.
func TestSendEvents_AnEntryRemovedBeforeItWasSentIsAlerted_FR_LOG_01(t *testing.T) {
	t.Parallel()
	for name, sent := range map[string]int{"after others were sent": 2, "the very first": 0} {
		t.Run(name, func(t *testing.T) {
			m, a, s := eventsSetup(t)
			if sent > 0 {
				m.queue(t, 1, sent)
				sendEvents(t, s, sent)
			}
			m.queue(t, sent+1, sent+3)
			if _, err := m.app.Exec(`DELETE FROM audit_queue WHERE id = (SELECT min(id) FROM audit_queue)`); err != nil {
				t.Fatal(err)
			}
			sendEvents(t, s, 2)
			if n := a.logAlerts(t); n != 1 {
				t.Fatalf("%d alerts, want one for the missing entry", n)
			}
		})
	}
}

// A row that is no audit entry, put into the queue by hand, does not stop the entries after it, and is not
// dropped in silence.
func TestSendEvents_ARowThatIsNoEntryStopsNothingAndIsAlerted_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m, a, s := eventsSetup(t)
	m.queue(t, 1, 1)
	if _, err := m.app.Exec(`INSERT INTO audit_queue (event) VALUES ('not an entry'::bytea)`); err != nil {
		t.Fatal(err)
	}
	m.queue(t, 2, 2)
	_, first := s.SendEvents(context.Background()) // an error is allowed, a stop is not
	_, err := s.SendEvents(context.Background())
	got, rerr := a.reader(t, m).AuditLog(context.Background())
	if rerr != nil {
		t.Fatal(rerr)
	}
	targets := map[string]bool{}
	for _, e := range got {
		targets[e.Target] = true
	}
	if !targets["1/2026"] || !targets["2/2026"] {
		t.Fatalf("the Auditor has %+v (errors %v, %v), want both true entries", got, first, err)
	}
	if n := a.logAlerts(t); n < 1 {
		t.Fatal("no alert for the row that is no entry")
	}
}

// The queue does not grow without anybody noticing: the alert is made by the main server, as for blocks.
func TestAlertQueue_AnEntryWaitingMoreThanFiveMinutesRaisesOneAlert_FR_LOG_01(t *testing.T) {
	t.Parallel()
	m := newMain(t)
	a := newAudit(t, m)
	now := audittest.Time
	s, err := feed.New(m.app, a.ts.URL, feed.ClientTLS(m.cert.TLS, a.cert.FP), a.key.Public(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	alert := func(want bool, what string) {
		t.Helper()
		got, err := s.AlertQueue(context.Background())
		if err != nil {
			t.Fatalf("%s: AlertQueue: %v", what, err)
		}
		if got != want {
			t.Fatalf("%s: AlertQueue = %v, want %v", what, got, want)
		}
	}
	overdue := func() int {
		return count(t, m.admin, `audit_queue WHERE convert_from(event, 'UTF8') LIKE '%"action":"audit.overdue"%' AND convert_from(event, 'UTF8') LIKE '%"result":"alert"%'`)
	}
	alert(false, "an empty queue")
	m.queue(t, 0, 0) // made at audittest.Time
	now = audittest.Time.Add(5 * time.Minute)
	alert(false, "5 minutes")
	now = audittest.Time.Add(5*time.Minute + time.Second)
	alert(true, "more than 5 minutes")
	now = now.Add(time.Hour)
	alert(false, "the same wait")
	if n := overdue(); n != 1 {
		t.Fatalf("%d entries audit.overdue, want 1", n)
	}
	sendEvents(t, s, 2)
	alert(false, "after the queue was sent")
	m.queue(t, 3600*3, 3600*3)
	now = audittest.Time.Add(4 * time.Hour)
	alert(true, "a second wait")
}
