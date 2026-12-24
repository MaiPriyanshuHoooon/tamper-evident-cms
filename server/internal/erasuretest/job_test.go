package erasuretest

// What the job must also hold to (F11.2; FR-RET-02).

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

func erasedBoth(t *testing.T) *courttest.Site {
	t.Helper()
	s := courttest.New(t)
	s.OrderErasure(t, caseA)
	s.OrderErasure(t, caseB)
	return s
}

func TestErase_TwoRunsDoNotGoAtOnce_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	release, err := s.Guard.Files.LockErasure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := erase(s, ""); !errors.Is(err, storage.ErrBusy) {
		t.Errorf("a run while another holds the lock: %v", err)
	}
	wantLeft(t, s.Dir, courttest.Erased, "the second run")
	release()
	if err := erase(s, ""); err != nil {
		t.Errorf("after the first run ended: %v", err)
	}
	wantLeft(t, s.Dir, nil, "after the first run ended")
}

// The job makes each name from a fingerprint: nothing else in the folder is touched, and a link is not followed.
func TestErase_RemovesNothingButTheNamedFiles_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes.txt", storage.MarkName} {
		if err := os.WriteFile(filepath.Join(s.Dir, name), []byte("keep"), 0o600); err != nil && !errors.Is(err, os.ErrPermission) {
			t.Fatal(err)
		}
	}
	p := filepath.Join(s.Dir, courttest.Erased[0])
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, p); err != nil {
		t.Fatal(err)
	}
	if err := erase(s, ""); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{outside, filepath.Join(s.Dir, "notes.txt"), filepath.Join(s.Dir, storage.MarkName)} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	wantLeft(t, s.Dir, nil, "the named files and the link")
}

// One who can write to the database makes an order of one signature and sets the row to erased.
func TestErase_AForgedOrderInTheDatabaseRemovesNothing_FR_RET_02_FR_LED_04(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	order := map[string]any{"ground": "court_order", "reason": "forged", "method": "destroy", "media_by": "x",
		"team_lead": audittest.TL.ID, "order_no": "1", "order": map[string]any{"alg": "SHA-256", "sha256": courttest.OrderSHA}}
	kept := []any{map[string]any{"mark": "M-1", "reason": "Kept."}, map[string]any{"mark": "M-2", "reason": "Kept."}}
	for _, ref := range []string{caseA, caseB} {
		closed := s.Chain.DSC(audittest.LM, ref, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": kept})
		if _, err := s.Guard.Apply(context.Background(), closed, audittest.Time); err != nil {
			t.Fatal(err)
		}
		any := func(context.Context, ledgerTx, ledger.Block) error { return nil }
		if _, err := ledger.AppendChecked(context.Background(), s.Super, s.Chain.DSC(audittest.LM, ref, "erasure.ordered", order),
			audittest.Time, any); err != nil {
			t.Fatal(err)
		}
		s.Tamper(t, `UPDATE cases SET status = 'erased' WHERE case_ref = $1`, ref)
	}
	if _, err := s.Sender.Send(context.Background()); err == nil {
		t.Error("the Auditor took the forged order")
	}
	if err := erase(s, ""); err == nil {
		t.Error("the run reported success")
	}
	wantLeft(t, s.Dir, courttest.Erased, "a forged order")
}

// A file taken in again after the erasure is copied again, and the nightly copy stays quiet about the others.
func TestErase_AFileTakenInAgainIsStoredAndCopiedAgain_FR_RET_02_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	second := t.TempDir()
	copyTo(t, s, second)
	if err := erase(s, second); err != nil {
		t.Fatal(err)
	}
	f, err := s.Guard.Files.Put(context.Background(), strings.NewReader("abc"), "application/pdf", 1<<20, audittest.Time)
	if err != nil || f.SHA256 != sha256.Sum256([]byte("abc")) {
		t.Fatalf("put again: %x, %v", f.SHA256, err)
	}
	copyTo(t, s, second)
	wantLeft(t, s.Dir, []string{audittest.PhotoABC}, "taken in again")
	wantLeft(t, second, []string{audittest.PhotoABC}, "copied again")
	// No file comes back from the second store by hand either.
	for _, h := range courttest.Erased {
		if h != audittest.PhotoABC {
			var sha [32]byte
			copy(sha[:], unhex(t, h))
			if err := storage.Restore(context.Background(), second, s.Dir, sha); err == nil {
				t.Errorf("filerestore brought back %s", h)
			}
		}
	}
}

type ledgerTx = *sql.Tx

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
