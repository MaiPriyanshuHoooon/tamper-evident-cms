package erasuretest

// A hold placed while the run goes on (F11.2; FR-RET-02, FR-WF-10).

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// waiting starts a run while the test holds the ledger lock, calls then once the run waits for the lock, and
// returns what the run ended with.
func waiting(t *testing.T, s *courttest.Site, then func()) error {
	t.Helper()
	tx, err := s.Super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(1)`); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- erase(s, "") }()
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var n int
		if err := s.Super.QueryRow(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND objid = 1 AND NOT granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the run does not wait for the ledger lock")
		}
	}
	then()
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	return <-ended
}

// A hold placed after the checks of the cases, while the run waits for the ledger lock, stops the removal.
func TestErase_AHoldPlacedWhileTheRunWaitsStopsTheRemoval_FR_RET_02_FR_WF_10(t *testing.T) {
	t.Parallel()
	for name, hold := range map[string]func(t *testing.T, s *courttest.Site){
		"of a case": func(t *testing.T, s *courttest.Site) { s.Hold(t, caseA) },
		"of the whole ledger": func(t *testing.T, s *courttest.Site) {
			if err := s.Auditor.Restored(context.Background()); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := erasedBoth(t)
			if err := waiting(t, s, func() { hold(t, s) }); !errors.Is(err, workflow.ErrHeld) {
				t.Errorf("err = %v, want one that says what is on hold", err)
			}
			wantLeft(t, s.Dir, courttest.Erased, "nothing is removed")
		})
	}
}
