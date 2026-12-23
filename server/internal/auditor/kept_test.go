package auditor_test

// Finding S4 of the review of M8: receiving a record must not read every earlier record of its case again. What is kept in memory is used only while it follows
// directly from what is stored.

import (
	"context"
	"fmt"
	"runtime"
	"testing"
)

// allocated is what receiving one more comment of case A allocates: it grows with what is read and parsed again.
// These tests run alone (no t.Parallel), so that other tests do not count.
func (s *site) allocated(t *testing.T) uint64 {
	t.Helper()
	b := s.comment(caseA, "one more")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := s.a.Receive(context.Background(), b.Envelope, s.clk.Now())
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	return after.TotalAlloc - before.TotalAlloc
}

func TestM8S4_ReceivingARecordDoesNotReadTheWholeCaseAgain(t *testing.T) {
	s := newSite(t)
	s.allocated(t)
	short := s.allocated(t)
	for i := range 150 {
		if err := s.send(t, s.comment(caseA, fmt.Sprint("comment ", i))); err != nil {
			t.Fatal(err)
		}
	}
	if long := s.allocated(t); long > 2*short {
		t.Fatalf("one record allocates %d bytes after 150 comments and %d before: the case is read again", long, short)
	}
}
