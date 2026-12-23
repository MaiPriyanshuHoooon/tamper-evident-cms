package auditor_test

// The checkpoint on removable media states the audit log too. It is the one thing that a false backup of the
// Auditor cannot take along (M7 security audit, B2; FR-AUD-13).

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func TestCompareCheckpoint_ShowsAnAuditLogThatIsNotAllThere_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ctx := context.Background()
	l := linkTo(t, s.aud)
	l.stored(t, wire(1, "u-1", "ok"), wire(2, "u-2", "ok"))
	s.check(t)
	file, c, err := s.aud.ExportCheckpoint(ctx)
	if err != nil || c.AuditEntries == 0 {
		t.Fatalf("checkpoint %+v (%v)", c, err)
	}
	l.stored(t, wire(3, "u-3", "ok")) // later entries change nothing
	if _, err := s.aud.CompareCheckpoint(ctx, file); err != nil {
		t.Fatalf("an honest copy: %v", err)
	}
	asReplica(t, s.admin, func(tx *sql.Tx) {
		// As a backup made by someone who has the public key could: the log, its heads and the checkpoints are gone.
		for _, q := range []string{`DELETE FROM audit_log`, `DELETE FROM audit_heads`, `DELETE FROM checkpoints`} {
			if _, err := tx.Exec(q); err != nil {
				t.Fatalf("tamper: %v", err)
			}
		}
	})
	if _, err := s.aud.CompareCheckpoint(ctx, file); err == nil || !strings.Contains(err.Error(), "audit log") {
		t.Fatalf("CompareCheckpoint = %v, want a refusal that names the audit log", err)
	}
}
