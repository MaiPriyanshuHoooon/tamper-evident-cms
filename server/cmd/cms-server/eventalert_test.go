package main_test

// The running program raises the alert for audit entries that wait too long (FR-LOG-01). The stand-in Auditor
// takes no entries.

import (
	"testing"
	"time"
)

func TestServe_AlertsAnAuditEntryThatWaitsTooLong_FR_LOG_01(t *testing.T) {
	s := newSite(t)
	old := `{"action":"comment.added","ip":"10.0.0.5","result":"ok","role":"analyst","target":"","time":"2026-01-01T00:00:00Z","user_id":"u-1"}`
	if _, err := s.app.Exec(`INSERT INTO audit_queue (event) VALUES ($1)`, []byte(old)); err != nil {
		t.Fatal(err)
	}
	s.start(t)
	eventually(t, 20*time.Second, "one entry audit.overdue waits with the old one", func() bool {
		return s.count(t, `SELECT count(*) FROM audit_queue WHERE position('audit.overdue'::bytea IN event) > 0`) == 1
	})
}
