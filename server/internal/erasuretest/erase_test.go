// Package erasuretest holds the tests of the removal of the files of erased cases (F11.2; FR-RET-02).
package erasuretest

// THE INTERFACE THESE TESTS ASSUME
//
//	func (g workflow.Guard) Erase(ctx, second string) ([]workflow.Erasure, error)
//
// It removes, from the storage (g.Files.Dir) and from the second store (second; "" for none), the files of every
// case with an erasure order. It is a job of its own (cms-server erase), run after the order, and run again until
// nothing is left.
//
//   - A case counts only when its blocks pass the checks of a release: the Auditor answers, no hold, a receipt for
//     every block, the blocks unchanged. Otherwise nothing of it is removed.
//   - A file is removed only when EVERY case that names it counts. The file of a court order is kept.
//   - A file that cannot be removed (write-once storage) does not stop the others; the run returns an error that
//     names it. A file already gone is no error.
//   - No block, no row of files or case_files is changed: the record and the fingerprints stay. The nightly copy
//     does not then report the removed files, and does not copy them again.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

const caseA, caseB = courttest.CaseA, courttest.CaseB

func erase(s *courttest.Site, second string) error {
	_, err := s.Guard.Erase(context.Background(), second)
	return err
}

// left are the files of the two cases that are still in dir.
func left(t *testing.T, dir string) (out []string) {
	t.Helper()
	for _, h := range courttest.Erased {
		if _, err := os.Lstat(filepath.Join(dir, h)); err == nil {
			out = append(out, h)
		}
	}
	return out
}

func wantLeft(t *testing.T, dir string, want []string, what string) {
	t.Helper()
	if got := left(t, dir); !slices.Equal(got, want) {
		t.Errorf("%s: files left %v, want %v", what, got, want)
	}
}

func count(t *testing.T, s *courttest.Site) (n int) {
	t.Helper()
	if err := s.Super.QueryRow(`SELECT (SELECT count(*) FROM ledger_blocks) + (SELECT count(*) FROM files)
		+ (SELECT count(*) FROM case_files)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func copyTo(t *testing.T, s *courttest.Site, second string) {
	t.Helper()
	got, err := s.Guard.Files.CopyTo(context.Background(), second, func(sha string, err error) { t.Errorf("copy %s: %v", sha, err) })
	if err != nil || got.Faults != 0 {
		t.Errorf("nightly copy: %+v, %v", got, err)
	}
}

func TestErase_RemovesAFileOnlyWhenEveryCaseThatNamesItIsErased_FR_RET_02_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	second := t.TempDir()
	copyTo(t, s, second)
	if err := erase(s, second); err != nil {
		t.Fatalf("with no order: %v", err)
	}
	wantLeft(t, s.Dir, courttest.Erased, "with no order")

	s.OrderErasure(t, caseA)
	wantLeft(t, s.Dir, courttest.Erased, "the order alone removes nothing")
	if err := erase(s, second); err != nil {
		t.Fatalf("case A: %v", err)
	}
	wantLeft(t, s.Dir, courttest.Erased, "case B names the same files")
	wantLeft(t, second, courttest.Erased, "case B names the same files, second store")

	s.OrderErasure(t, caseB)
	before := count(t, s)
	if err := erase(s, second); err != nil {
		t.Fatalf("cases A and B: %v", err)
	}
	wantLeft(t, s.Dir, nil, "both erased")
	wantLeft(t, second, nil, "both erased, second store")
	if _, err := os.Lstat(filepath.Join(s.Dir, courttest.OrderSHA)); err != nil {
		t.Errorf("the file of the court order was removed: %v", err)
	}
	if got := count(t, s); got != before {
		t.Errorf("blocks and fingerprint rows %d -> %d: they stay", before, got)
	}
	if err := erase(s, second); err != nil {
		t.Errorf("a second run: %v", err)
	}
	copyTo(t, s, second)
	wantLeft(t, second, nil, "after the nightly copy")
	s.Check(t)
}

// A run that stopped, or storage that refuses a deletion, is seen and finished by a later run.
func TestErase_AFileThatCannotBeRemovedIsNamedAndRemovedByALaterRun_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.OrderErasure(t, caseA)
	s.OrderErasure(t, caseB)
	gone, stuck := courttest.Erased[0], courttest.Erased[1]
	if err := os.Remove(filepath.Join(s.Dir, gone)); err != nil { // as a run that stopped half way
		t.Fatal(err)
	}
	// A folder that is not empty cannot be removed, also by root.
	p := filepath.Join(s.Dir, stuck)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := erase(s, ""); err == nil || !strings.Contains(err.Error(), stuck) {
		t.Errorf("err = %v, want one that names %s", err, stuck)
	}
	wantLeft(t, s.Dir, []string{stuck}, "the others are removed")
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
	if err := erase(s, ""); err != nil {
		t.Errorf("the run that finishes it: %v", err)
	}
}

// The main server alone does not remove: without the Auditor's answer and receipts, on a hold or on a changed
// record, nothing of the case is removed, nor the files it shares.
func TestErase_RemovesNothingWithoutTheAuditorOnAHoldOrOnAChangedRecord_FR_RET_02_FR_AUD_05_FR_WF_10(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(t *testing.T, s *courttest.Site){
		"the Auditor cannot be reached": func(t *testing.T, s *courttest.Site) { s.Down.Store(true) },
		"a hold":                        func(t *testing.T, s *courttest.Site) { s.Hold(t, caseA) },
		"a receipt is missing": func(t *testing.T, s *courttest.Site) {
			s.Tamper(t, `DELETE FROM receipts WHERE n = (SELECT max(n) FROM ledger_blocks WHERE case_ref = $1)`, caseA)
		},
		"a changed row": func(t *testing.T, s *courttest.Site) {
			s.Tamper(t, `UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, caseA)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := courttest.New(t)
			s.OrderErasure(t, caseA)
			s.OrderErasure(t, caseB)
			spoil(t, s)
			if err := erase(s, ""); err == nil {
				t.Error("the run reported success")
			}
			wantLeft(t, s.Dir, courttest.Erased, "nothing is removed")
		})
	}
}
