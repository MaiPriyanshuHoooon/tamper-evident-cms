package auditor_test

// The entries of the officers' calls share the audit log with the main server's and have no number of it (F6.15,
// FR-LOG-01): they raise no alert about the numbering, and the full check holds them as it holds the rest.

import (
	"database/sql"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestOfficers_TheirEntriesLeaveTheMainNumberingAloneAndAreChecked_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	main := linkTo(t, s.aud)
	server := audittest.NewCert(t, "officers")
	door := officeDoor{server: server, ts: audittest.ServeTLS(t, s.aud.Officers(), auditor.OfficerTLS(server.TLS))}
	// A certificate that nobody registered: the call is refused and recorded.
	call := func() {
		client := door.as(t, server.TLS)
		if status, _ := do(t, client, "GET", door.ts.URL+"/releases/318%2F2026?nonce=n", nil); status != 403 {
			t.Fatalf("status %d", status)
		}
	}
	call()
	main.stored(t, wire(1, "u-1", "ok"))
	call()
	main.stored(t, wire(2, "u-2", "ok"))
	call()
	if got := ofKind(s.alerts(t), auditor.AlertAuditLog); len(got) != 0 {
		t.Fatalf("alerts about the audit log: %+v", got)
	}
	if got := auditLog(t, s.aud); len(got) != 5 || got[0].No != 0 || got[1].No != 1 || got[3].No != 2 {
		t.Fatalf("entries %+v", got)
	}
	if res := s.check(t); inTable(res, "audit_log") {
		t.Fatalf("an honest log: %+v", res.Differences)
	}
	asReplica(t, s.admin, func(tx *sql.Tx) {
		if _, err := tx.Exec(`DELETE FROM audit_log WHERE event_no = (SELECT max(event_no) FROM audit_log)`); err != nil {
			t.Fatalf("tamper: %v", err)
		}
	})
	if res := s.check(t); !inTable(res, "audit_log") {
		t.Fatalf("a removed entry of an officer's call was not found: %+v", res.Differences)
	}
}
