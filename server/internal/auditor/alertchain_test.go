package auditor_test

// FR-AUD-13 (ADR-057): the alerts are chained the way the audit log is.

import (
	"database/sql"
	"testing"
)

func TestCheck_AChangedOrRemovedAlertIsFound_FR_AUD_13(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"changed":               `UPDATE alerts SET reason = 'nothing' WHERE reason = 'first'`,
		"removed":               `DELETE FROM alert_chain WHERE alert_no = (SELECT alert_no FROM alerts WHERE reason = 'first'); DELETE FROM alerts WHERE reason = 'first'`,
		"removed from the list": `DELETE FROM alerts WHERE reason = 'second'`,
		"never chained":         `INSERT INTO alerts (time, kind, detail, after_check, reason) VALUES (now(), 'log', '[]', 0, 'third')`,
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			for _, reason := range []string{"first", "second"} {
				if _, err := s.admin.Exec(`INSERT INTO alerts (time, kind, detail, after_check, reason) VALUES (now(), 'log', '[]', 0, $1)`, reason); err != nil {
					t.Fatal(err)
				}
			}
			if res := s.check(t); len(res.Differences) != 0 {
				t.Fatalf("an honest list: %+v", res.Differences)
			}
			asReplica(t, s.admin, func(tx *sql.Tx) {
				if _, err := tx.Exec(change); err != nil {
					t.Fatalf("tamper: %v", err)
				}
			})
			if res := s.check(t); !inTable(res, "alerts") {
				t.Fatalf("not found: %+v", res.Differences)
			}
		})
	}
}
