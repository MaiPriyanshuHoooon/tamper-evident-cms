package auditor_test

// F6.16: the whole ledger is held after the Auditor's own check fails or after it is restored from a backup,
// until both officers sign the block count against a checkpoint (FR-AUD-13; SDS 7 "Whole ledger"; ADR-013
// #15, #16).
//
// THE INTERFACE UNDER TEST, besides hold_test.go and release_test.go:
//
//	(*Auditor).Restored(ctx) error   the Auditor's database was restored from a backup: whole-ledger hold

import (
	"context"
	"database/sql"
	"encoding/hex"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// changeOwnCopy alters one block of the Auditor's own copy, and returns the function that puts it back.
func (s *site) changeOwnCopy(t *testing.T) (repair func()) {
	t.Helper()
	b := s.c.Blocks[midBlock]
	later := resigned(t, b, func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) })
	write := func(x ledger.Block) {
		asReplica(t, s.admin, func(tx *sql.Tx) {
			if _, err := tx.Exec(`UPDATE blocks SET envelope = $2, code = $3 WHERE n = $1`, b.N, x.Envelope, x.Code[:]); err != nil {
				t.Fatal(err)
			}
		})
	}
	write(later)
	return func() { write(b) }
}

func (s *site) wholeHeld(t *testing.T) int64 {
	t.Helper()
	for _, h := range s.holds(t) {
		if h.CaseRef == "" && h.Released.IsZero() {
			return h.Alert
		}
	}
	t.Fatalf("holds %+v: want the whole ledger held", s.holds(t))
	return 0
}

func TestWholeHold_TheAuditorsOwnCheckFails_FR_AUD_13(t *testing.T) {
	t.Parallel()
	for name, check := range map[string]func(t *testing.T, s *site){
		"at the full check":       func(t *testing.T, s *site) { s.check(t) },
		"at the quick comparison": func(t *testing.T, s *site) { s.compare(t) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			s.changeOwnCopy(t)
			check(t, s)
			s.wholeHeld(t)
			s.wantStoredWithoutReceipt(t, s.comment(caseB, "another case"))
			s.wantStoredWithoutReceipt(t, s.comment(caseA, "this case"))
		})
	}
}

// Nothing is restored from the Auditor's copy, and nothing released, until its own check passes again.
func TestWholeHold_NoReleaseWhileTheOwnCheckFails_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	repair := s.changeOwnCopy(t)
	s.check(t)
	alert := s.wholeHeld(t)
	s.writeRecord(t, alert)
	if _, err := s.aud.Prepare(context.Background(), alert, "hold.released", audittest.AU.ID); err == nil {
		t.Fatal("a release was prepared while the Auditor's own check fails")
	}
	if got := s.system(t); len(got) != 0 {
		t.Fatalf("%d system blocks while the Auditor's own check fails", len(got))
	}
	repair()
	s.check(t)
	s.wholeHeld(t) // a passing check releases nothing by itself
	content := s.release(t, alert)
	if c, err := contentOf(content); err != nil || c.Case != "" {
		t.Fatalf("content %s: a release of the whole ledger names no case (%v)", content, err)
	}
	s.wantHeld(t)
	if err := s.send(t, s.comment(caseA, "after the release")); err != nil {
		t.Fatalf("a block after the release = %v", err)
	}
}

func TestRestored_HoldsTheWholeLedgerAtOnceAndAfterARestart_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if err := s.aud.Restored(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.wholeHeld(t)
	s.clean(t)
	s.check(t)
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool)
	s.a = s.restart(s.svc)
	s.wholeHeld(t)
	s.wantStoredWithoutReceipt(t, s.comment(caseA, "held"))
}

// Both sign the count of blocks and the root that stand in a checkpoint, so that they can compare them with
// the checkpoint on removable media. The root here is computed by the RFC 6962 code of this package's tests.
func TestRelease_AfterARestoreSignsTheBlockCountAgainstACheckpoint_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ctx := context.Background()
	if err := s.aud.Restored(ctx); err != nil {
		t.Fatal(err)
	}
	alert := s.wholeHeld(t)
	s.writeRecord(t, alert)
	if _, err := s.aud.Prepare(ctx, alert, "hold.released", audittest.AU.ID); err == nil {
		t.Fatal("a release was prepared with no full check since the restore")
	}
	s.clk.advance(time.Minute)
	s.check(t)
	root := rfcRoot(codes(s.c.Blocks))
	s.wantCheckpoint(t, s.checkpoints(t)[len(s.checkpoints(t))-1], s.c.Blocks)
	content := s.prepare(t, alert, "hold.released")
	if !holdsValue(t, content, hex.EncodeToString(root[:])) || !holdsValue(t, content, len(s.c.Blocks)) {
		t.Fatalf("content %s: want the count %d and the root %x", content, len(s.c.Blocks), root)
	}
	s.signed(t, content, audittest.AU)
	s.wholeHeld(t)
	s.signed(t, content, audittest.LM)
	s.deliverSystem(t)
	s.wantHeld(t)
}

// An Auditor restored from an older backup lacks the newest blocks. The main server sends them again; they are
// kept without a receipt until the release, and receipted then.
func TestRestored_TakesTheBlocksAboveItsBackupAndReceiptsThemAfterTheRelease_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	const lost = 3
	keep := len(s.c.Blocks) - lost
	asReplica(t, s.admin, func(tx *sql.Tx) {
		for _, q := range []string{`DELETE FROM receipts WHERE n > $1`, `DELETE FROM blocks WHERE n > $1`} {
			if _, err := tx.Exec(q, keep); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err := s.aud.Restored(context.Background()); err != nil {
		t.Fatal(err)
	}
	alert := s.wholeHeld(t)
	s.a = s.restart(s.svc)
	for _, b := range s.c.Blocks[keep:] {
		s.wantStoredWithoutReceipt(t, b)
	}
	s.clean(t)
	s.check(t)
	s.writeRecord(t, alert)
	s.release(t, alert)
	for i, b := range s.c.Blocks[keep : keep+lost] {
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d of %d after the release = %v, want its receipt", i+1, lost, err)
		}
	}
	s.wantHeld(t)
}
