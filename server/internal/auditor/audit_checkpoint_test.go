package auditor_test

// The heads of the audit log lie in the same database as the log, so both can be emptied together, by a false
// backup put back for example. The signed checkpoint states the log too (M7 security audit, B2).

import (
	"database/sql"
	"testing"
)

func TestCheck_AnAuditLogEmptiedWithItsHeadsIsFoundByTheCheckpoint_FR_LOG_01(t *testing.T) {
	t.Parallel()
	for name, change := range map[string][]string{
		"emptied":       {`DELETE FROM audit_log`, `DELETE FROM audit_heads`},
		"newest gone":   {`DELETE FROM audit_log WHERE user_id = 'u-2'`, `DELETE FROM audit_heads`},
		"not as signed": {`UPDATE checkpoints SET audit_entries = NULL, audit_code = NULL`},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			l := linkTo(t, s.aud)
			l.stored(t, wire(1, "u-1", "ok"), wire(2, "u-2", "ok"))
			if res := s.check(t); len(res.Differences) != 0 {
				t.Fatalf("an honest log: %+v", res.Differences)
			}
			asReplica(t, s.admin, func(tx *sql.Tx) {
				for _, c := range change {
					if _, err := tx.Exec(c); err != nil {
						t.Fatalf("tamper: %v", err)
					}
				}
			})
			// Also by the check after it: the checkpoint of a finding does not take the place of the one before.
			for range 2 {
				if res := s.check(t); !inTable(res, "audit_log") {
					t.Fatalf("not found: %+v", res.Differences)
				}
			}
		})
	}
}
