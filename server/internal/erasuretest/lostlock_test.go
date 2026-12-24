package erasuretest

// The ledger lock lives in one connection. When that connection breaks, another program can save records, so the
// removal stops (F11.2; FR-RET-02).

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestErase_StopsWhenTheConnectionWithTheLedgerLockBreaks_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	var once sync.Once
	clock := s.Guard.Now
	// The clock is read at each removal: the first reading ends the connection that holds the ledger lock.
	s.Guard.Now = func() time.Time {
		once.Do(func() {
			var ended bool
			if err := s.Super.QueryRow(`SELECT pg_terminate_backend(pid, 10000) FROM pg_locks WHERE locktype = 'advisory'
				AND objid = 1 AND granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).
				Scan(&ended); err != nil || !ended {
				t.Errorf("end the connection with the lock: %v %v", ended, err)
			}
		})
		return clock()
	}
	done, err := s.Guard.Erase(context.Background(), "")
	if err == nil {
		t.Error("the run reported success")
	}
	if got := left(t, s.Dir); len(got) != len(courttest.Erased)-1 {
		t.Errorf("%d files left, want all but the one that was being removed", len(got))
	}
	for _, e := range done {
		if e.Left != len(courttest.Erased)-1 {
			t.Errorf("case %s: %d still to remove, want %d", e.CaseRef, e.Left, len(courttest.Erased)-1)
		}
	}
}
