package feed_test

// FR-AUD-13 (ADR-057): each hour the main server takes the Auditor's signed statement of the newest heads of its
// audit log and alerts, keeps it, and alerts when a later one shows that the Auditor's records were put back.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

func TestCheckHeads_KeptEachHourAndAChangedLogIsAlertedOnce_FR_AUD_13(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ change, want string }{
		"the newest entry removed": {`DELETE FROM audit_log WHERE user_id = 'u-2'; DELETE FROM audit_heads WHERE entries = 2`, "audit log: 2 kept, 1 now"},
		"an entry rewritten":       {`UPDATE audit_log SET code = decode(repeat('00', 32), 'hex') WHERE user_id = 'u-2'`, "audit log: entry 2 changed"},
		"an alert removed":         {`DELETE FROM alert_chain; DELETE FROM alerts`, "alerts: 1 kept, 0 now"},
		"an alert rewritten":       {`UPDATE alert_chain SET code = decode(repeat('00', 32), 'hex')`, "alerts: entry 1 changed"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			m := newMain(t)
			a := newAudit(t, m)
			now := audittest.Time
			s := waitingSender(t, m, a.ts.URL, a, &now)
			send(t, s, audittest.Preamble)
			for _, user := range []string{"u-1", "u-2"} {
				if err := auditlog.Queue(ctx, m.app, auditlog.Event{Time: now, UserID: user, Action: "signin", Result: "ok"}); err != nil {
					t.Fatal(err)
				}
			}
			deliver(t, s)
			if _, err := a.admin.Exec(`INSERT INTO alerts (time, kind, detail, after_check) VALUES (now(), 'log', '[]', 0)`); err != nil {
				t.Fatal(err)
			}

			checkHeads(t, s, "")
			checkHeads(t, s, "")
			if n := count(t, m.admin, "auditor_heads"); n != 1 {
				t.Fatalf("%d statements kept within the hour, want 1", n)
			}
			now = now.Add(61 * time.Minute)
			checkHeads(t, s, "")
			if n := count(t, m.admin, "auditor_heads"); n != 2 {
				t.Fatalf("%d statements kept after an hour, want 2", n)
			}

			tx, err := a.admin.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec(`SET LOCAL session_replication_role = replica; ` + c.change); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			now = now.Add(61 * time.Minute)
			checkHeads(t, s, c.want)
			deliver(t, s)
			var reason string
			if err := a.admin.QueryRow(`SELECT reason FROM alerts WHERE kind = 'audit_log' ORDER BY alert_no DESC LIMIT 1`).Scan(&reason); err != nil {
				t.Fatalf("no alert on the Auditor: %v", err)
			}
			if !strings.Contains(reason, c.want) {
				t.Errorf("the alert says %q, want %q in it", reason, c.want)
			}
			now = now.Add(61 * time.Minute)
			checkHeads(t, s, "")
		})
	}
}

// The Auditor is off: nothing is kept, and nothing else of the main server depends on it.
func TestCheckHeads_NothingIsKeptWhileTheAuditorIsOff_FR_AUD_13(t *testing.T) {
	t.Parallel()
	m := newMain(t)
	a := newAudit(t, m)
	now := audittest.Time
	s := waitingSender(t, m, a.ts.URL, a, &now)
	a.ts.Close()
	if _, err := s.CheckHeads(context.Background()); err == nil {
		t.Fatal("no error without an Auditor")
	}
	if n := count(t, m.admin, "auditor_heads"); n != 0 {
		t.Fatalf("%d statements kept", n)
	}
	m.append(t, "318/2026")
}

func checkHeads(t *testing.T, s *feed.Sender, want string) {
	t.Helper()
	got, err := s.CheckHeads(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("CheckHeads = %q, want %q", got, want)
	}
}

func deliver(t *testing.T, s *feed.Sender) {
	t.Helper()
	if _, err := s.SendEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
}
