package auditor_test

// S4 of the code review of M6: the newest checkpoint is copied to removable media, and a restored Auditor is
// compared with the copy (FR-AUD-13).

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestExportCheckpoint_ARestoredServerIsComparedWithTheCopy_FR_AUD_13(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	if _, _, err := s.aud.ExportCheckpoint(ctx); err == nil {
		t.Fatal("a checkpoint was given before any full check")
	}
	s.check(t)
	s.clk.advance(time.Hour)
	s.check(t)
	file, c, err := s.aud.ExportCheckpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.aud.Checkpoints(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.Size != int64(len(s.c.Blocks)) || !c.Time.Equal(all[len(all)-1].Time) {
		t.Fatalf("checkpoint %+v, want the newest, over %d blocks", c, len(s.c.Blocks))
	}
	if got, err := s.aud.CompareCheckpoint(ctx, file); err != nil || got.Size != c.Size {
		t.Fatalf("CompareCheckpoint of the copy just made = %+v, %v", got, err)
	}
	// Newer blocks change nothing.
	if err := s.send(t, s.comment(caseA, "after the copy")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.aud.CompareCheckpoint(ctx, file); err != nil {
		t.Fatalf("with one record more: %v", err)
	}
	changed := []byte(strings.Replace(string(file), `"size":`, `"size":1`, 1))
	if _, err := s.aud.CompareCheckpoint(ctx, changed); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("a changed copy = %v, want the signature refused", err)
	}
	// A server that went back lacks records that the copy covers.
	asReplica(t, s.admin, func(tx *sql.Tx) {
		for _, q := range []string{`DELETE FROM receipts WHERE n >= $1`, `DELETE FROM blocks WHERE n >= $1`} {
			if _, err := tx.Exec(q, c.Size); err != nil {
				t.Fatal(err)
			}
		}
	})
	if _, err := s.aud.CompareCheckpoint(ctx, file); err == nil || !strings.Contains(err.Error(), "fewer") {
		t.Fatalf("after the server went back = %v, want: it holds fewer records", err)
	}
}
