package auditor_test

// F9.5 (NFR-AVL-01): the records that the Auditor itself signs, and those made under an appointment that has ended,
// are put back as any other.

import (
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// putsBack restores the main database to its first n blocks, puts the rest back and expects the ledger and the
// receipts of the database that lost nothing, and no difference at the Auditor.
func (s *site) putsBack(t *testing.T, n int) {
	t.Helper()
	s.keepReceipts(t)
	r := s.restoreTo(t, n)
	done := r.mustPutBack(t, s.copyOut(t))
	if done.From != int64(n+1) || done.To != int64(len(s.c.Blocks)) {
		t.Errorf("put back blocks %d to %d, want %d to %d", done.From, done.To, n+1, len(s.c.Blocks))
	}
	wantSame(t, tableRows(t, r.db, "ledger_blocks", "receipts"), tableRows(t, s.main, "ledger_blocks", "receipts"))
	res, err := s.aud.Check(t.Context(), dbtestRO(t, r))
	if err != nil || len(res.Differences) != 0 {
		t.Errorf("Check after putting back = %+v, %v", res.Differences, err)
	}
}

// wantActions fails unless the blocks above n hold these actions, so that the test puts back what it names.
func (s *site) wantActions(t *testing.T, n int, actions ...string) {
	t.Helper()
	var have []string
	for _, b := range s.c.Blocks[n:] {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		have = append(have, actionOf(t, e.Content))
	}
	for _, a := range actions {
		if !slices.Contains(have, a) {
			t.Fatalf("the blocks above %d are %q, want %s among them", n, have, a)
		}
	}
}

func TestPutBack_WindowAndClockRecords_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	n := len(s.c.Blocks)
	s.compareClock(t, 2*time.Second)
	s.deliverSystem(t)
	s.openWindow(t)
	s.deliverSystem(t)
	content, err := s.aud.PrepareWindowEnd(t.Context(), audittest.AU.ID)
	if err != nil {
		t.Fatalf("PrepareWindowEnd: %v", err)
	}
	s.signed(t, content, audittest.AU, audittest.LM)
	s.deliverSystem(t)
	s.wantActions(t, n, "clock.compared", "maintenance.opened", "maintenance.closed")
	s.putsBack(t, n)
}

func TestPutBack_AHoldAndItsRelease_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	n := len(s.c.Blocks)
	s.deliverSystem(t)
	s.release(t, alert)
	s.wantHeld(t)
	s.wantActions(t, n, "hold.placed", "hold.released")
	s.putsBack(t, n)
}

func TestPutBack_AStepOfAnAppointmentThatHasEnded_NFR_AVL_01_FR_AUTH_06(t *testing.T) {
	t.Parallel()
	const ref = "9/2026"
	s := newUnloadedSite(t)
	s.c.Case(ref, audittest.FinalReview)
	s.c.AddUser(audittest.TL2)
	n := len(s.c.Blocks)
	from, until := audittest.Time.Add(24*time.Hour), audittest.Time.Add(48*time.Hour)
	s.c.Appoint(audittest.AU, audittest.TL2, audittest.LM, from, until)
	s.c.At = from.Add(time.Hour)
	s.c.Push(s.c.Acting(audittest.TL2, audittest.LM, ref, "report.released", audittest.ReleaseData()))
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	s.clk.advance(until.Add(24 * time.Hour).Sub(s.clk.Now()))
	s.putsBack(t, n)
}
