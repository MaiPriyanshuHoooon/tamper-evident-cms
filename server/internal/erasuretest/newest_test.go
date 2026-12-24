package erasuretest

// The main server alone does not say which files another case names (F11.2; FR-RET-02, FR-AUD-13, ADR-037).
// Under the ledger lock the job asks the Auditor for its newest block, and removes nothing unless the main ledger
// holds exactly that block.

import (
	"context"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const caseC = "1/2026"

// register saves a third case that names the files of cases A and B. It writes no working row.
func register(t *testing.T, s *courttest.Site) ledger.Block {
	t.Helper()
	none := func(context.Context, ledgerTx, ledger.Block) error { return nil }
	b, err := ledger.AppendChecked(context.Background(), s.Super,
		s.Chain.DSC(audittest.IO, caseC, "case.registered", audittest.RegData()), audittest.Time, none)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestErase_TheAuditorNamesItsNewestBlock_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	codes := s.Codes(t)
	got, err := s.Sender.CaseCount(context.Background(), "")
	if err != nil || got.Count != int64(len(codes)) || got.LastCode != codes[len(codes)-1] {
		t.Errorf("answer for the whole ledger: block %d code %x, %v; want block %d code %x", got.Count, got.LastCode,
			err, len(codes), codes[len(codes)-1])
	}
}

// As after a restore of the main server from an older backup: the newest records are on the Auditor only.
func TestErase_RemovesNothingWhenTheMainServerLacksRecords_FR_RET_02_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	b := register(t, s)
	s.Deliver(t)
	s.Tamper(t, `DELETE FROM receipts WHERE n = $1`, b.N)
	s.Tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, b.N)
	if err := erase(s, ""); err == nil {
		t.Error("the run reported success")
	}
	wantLeft(t, s.Dir, courttest.Erased, "a case that names the files is missing on the main server")
}

// The Auditor was restored from an older backup: it lacks a block that the main server has its receipt for. Once it
// is told, or hears of the receipt, it holds the whole ledger (ADR-034) and nothing is removed. Until then the
// receipt on the main server, above the Auditor's newest block, is enough to stop the run.
func TestErase_RemovesNothingAfterARestoreOfTheAuditor_FR_RET_02_FR_AUD_13(t *testing.T) {
	t.Parallel()
	for name, restore := range map[string]func(t *testing.T, s *courttest.Site){
		"reported: the ledger is held": func(t *testing.T, s *courttest.Site) {
			if err := s.Auditor.Restored(context.Background()); err != nil {
				t.Fatal(err)
			}
		},
		"not yet noticed": func(t *testing.T, s *courttest.Site) {
			b := register(t, s) // stands for a record that was saved and receipted before the restore
			s.Tamper(t, `INSERT INTO receipts (n, alg, code, received_at, sig, late)
				VALUES ($1, 'SHA-256', $2, now(), '\x00', false)`, b.N, b.Code[:])
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := erasedBoth(t)
			restore(t, s)
			if err := erase(s, ""); err == nil {
				t.Error("the run reported success")
			}
			wantLeft(t, s.Dir, courttest.Erased, "nothing is removed")
		})
	}
}

// A block that has no receipt yet is above the Auditor's newest one. The files it names stay.
func TestErase_ABlockThatIsNotYetAtTheAuditorKeepsItsFiles_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	named, err := workflow.NamedFiles([]ledger.Block{register(t, s)})
	if err != nil || len(named) == 0 {
		t.Fatalf("files of the new case: %d, %v", len(named), err)
	}
	var want []string
	for _, h := range courttest.Erased {
		if slices.ContainsFunc(named, func(sha [32]byte) bool { return hex.EncodeToString(sha[:]) == h }) {
			want = append(want, h)
		}
	}
	if err := erase(s, ""); err != nil {
		t.Fatal(err)
	}
	wantLeft(t, s.Dir, want, "a case that waits for its receipt")
}
