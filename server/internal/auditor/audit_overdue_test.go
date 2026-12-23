package auditor_test

// The alert of a missing comparison (FR-AUD-10) says after which comparison the silence was: a comparison that
// finishes while the alert is being stored must not take the place of that one, or the next silence raises nothing.

import (
	"context"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

func TestCheckOverdue_AComparisonThatFinishesMeanwhileDoesNotHideTheNextSilence_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.clk.advance(61 * time.Second)

	// The alert cannot be stored while this lasts; a comparison that matches stores no alert.
	stop, err := s.admin.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer stop.Rollback()
	if _, err := stop.Exec(`LOCK TABLE alerts IN SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var overdueErr error
	go func() {
		defer close(done)
		overdueErr = s.aud.CheckOverdue(context.Background())
	}()
	if !waitFor(t, s.admin, done, `SELECT EXISTS (SELECT 1 FROM pg_locks l WHERE l.locktype = 'relation' AND NOT l.granted
		AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database()))`) {
		t.Fatalf("CheckOverdue did not wait: %v", overdueErr)
	}
	s.clean(t)
	if err := stop.Rollback(); err != nil {
		t.Fatal(err)
	}
	<-done
	if overdueErr != nil {
		t.Fatalf("CheckOverdue: %v", overdueErr)
	}

	s.clk.advance(61 * time.Second)
	if err := s.aud.CheckOverdue(context.Background()); err != nil {
		t.Fatalf("CheckOverdue: %v", err)
	}
	if got := ofKind(s.alerts(t), auditor.AlertNoComparison); len(got) != 2 {
		t.Fatalf("%d alerts for two silences: %+v", len(got), got)
	}
}
