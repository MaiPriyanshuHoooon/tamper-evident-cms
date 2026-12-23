package auditor_test

// Finding S7 of the code review of M6 and finding S4 of the review of M8: receiving a record must not read every
// user record, nor every earlier record of its case, again. What is kept in memory is used only while it follows
// directly from what is stored.

import (
	"context"
	"fmt"
	"runtime"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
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

func TestM6S7_ReceivingARecordDoesNotReadEveryUserRecordAgain(t *testing.T) {
	s := newSite(t)
	s.allocated(t)
	few := s.allocated(t)
	s.c.At = s.clk.Now()
	before := len(s.c.Blocks)
	for i := range 60 {
		s.c.AddUser(audittest.Actor{ID: fmt.Sprintf("u-more-%d", i), Role: audittest.AN.Role, Cert: byte(100 + i)})
	}
	for _, b := range s.c.Blocks[before:] {
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
	s.allocated(t) // the new user records are read once
	if many := s.allocated(t); many > 2*few {
		t.Fatalf("one record allocates %d bytes with 120 user records more and %d without: they are read again", many, few)
	}
}

// What is kept does not outlive the records it was read from: after a restore the same Auditor judges from what is
// stored.
func TestM6S7_WhatIsKeptIsReadAgainWhenTheStoredRecordsChanged(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.switchOff(t, audittest.IO, "IO")
	s.c.At = s.clk.Now()
	b := s.c.Make(s.c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "by one switched off"}))
	err := s.send(t, b)
	if err == nil {
		t.Fatal("a comment of a switched-off IO was taken")
	}
	// The database goes back to before the IO was switched off: the two user records are gone.
	s.goBack(t, 2)
	s.c.Blocks = s.c.Blocks[:len(s.c.Blocks)-2]
	s.c.At = s.clk.Now()
	b = s.c.Push(s.c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "while the IO was active"}))
	if _, err := s.aud.Receive(context.Background(), b.Envelope, s.clk.Now()); err != nil {
		t.Fatalf("after the database went back = %v, want the record taken: the IO is active there", err)
	}
}
