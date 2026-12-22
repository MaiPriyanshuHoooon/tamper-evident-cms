package feed_test

// F6.9 (FR-AUD-06, SDS §3.6): an alert when a block waits more than 5 minutes for the Auditor's receipt.
// It is raised on the main server, because the Auditor cannot know of a block it never got (MVP step 11:
// the Auditor is switched off).
//
// Interface:
//
//	(*feed.Sender).AlertWaiting(ctx) ([]int64, error)
//	  By the Sender's clock: every block without a receipt that was saved (envelope saved_at) more than
//	  5 minutes ago and has no alert yet gets one, and its number is returned. An alert is one audit
//	  event in audit_queue with action "receipt.overdue", target "block <n>", result "alert". It uses no
//	  network.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

func waitingSender(t *testing.T, m mainSide, url string, a *auditSide, now *time.Time) *feed.Sender {
	t.Helper()
	s, err := feed.New(m.app, url, feed.ClientTLS(m.cert.TLS, a.cert.FP), a.key.Public(), func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// overdueAlerts lists the targets of the alerts in audit_queue, sorted.
func overdueAlerts(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	rows, err := conn.Query(`SELECT event FROM audit_queue ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var e map[string]string
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		if e["action"] == "receipt.overdue" {
			if e["result"] != "alert" {
				t.Errorf("event %v: result is not alert", e)
			}
			out = append(out, e["target"])
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func alertWaiting(t *testing.T, s *feed.Sender, want ...int64) {
	t.Helper()
	got, err := s.AlertWaiting(context.Background())
	if err != nil {
		t.Fatalf("AlertWaiting: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("AlertWaiting = %v, want %v", got, want)
	}
}

func TestAlertWaiting_OncePerBlockAfterMoreThanFiveMinutes_FR_AUD_06(t *testing.T) {
	t.Parallel()
	m := newMain(t)
	a := newAudit(t, m)
	now := audittest.Time
	s := waitingSender(t, m, a.ts.URL, a, &now)
	send(t, s, audittest.Preamble)
	a.ts.Close() // the Auditor is switched off

	m.append(t, "318/2026") // saved at audittest.Time
	n1 := int64(audittest.Preamble + 1)
	for _, after := range []time.Duration{0, 4 * time.Minute, 5 * time.Minute} {
		now = audittest.Time.Add(after)
		alertWaiting(t, s)
	}
	if got := overdueAlerts(t, m.app); len(got) != 0 {
		t.Fatalf("alerts after 5 minutes exactly = %v, want none", got)
	}
	now = audittest.Time.Add(5*time.Minute + time.Second)
	if _, err := s.Send(context.Background()); err == nil {
		t.Fatal("Send reached an Auditor that is switched off")
	}
	alertWaiting(t, s, n1)
	now = now.Add(time.Hour)
	alertWaiting(t, s)
	// A restart does not raise it again.
	alertWaiting(t, waitingSender(t, m, a.ts.URL, a, &now))
	if got := overdueAlerts(t, m.app); !slices.Equal(got, []string{fmt.Sprintf("block %d", n1)}) {
		t.Fatalf("alerts = %v, want one for block %d", got, n1)
	}

	// A later block that waits gets its own, once.
	m.chain.At = now
	n2 := m.append(t, "318/2026").N
	alertWaiting(t, s)
	now = now.Add(6 * time.Minute)
	alertWaiting(t, s, n2)
	alertWaiting(t, s)
	if got := overdueAlerts(t, m.app); len(got) != 2 {
		t.Fatalf("alerts = %v, want two", got)
	}
}

func TestAlertWaiting_NoAlertForABlockWithItsReceipt_FR_AUD_06(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026")
	a := newAudit(t, m)
	now := audittest.Time
	s := waitingSender(t, m, a.ts.URL, a, &now)
	send(t, s, audittest.Preamble+1)
	now = now.Add(24 * time.Hour)
	alertWaiting(t, s)
	if got := overdueAlerts(t, m.app); len(got) != 0 {
		t.Fatalf("alerts = %v, want none", got)
	}
}
