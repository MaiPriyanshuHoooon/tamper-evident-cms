package auditor_test

// The Auditor's watch on the second write-once store (NFR-AVL-02 with FR-AUD-07). The main server makes the
// copies and is not trusted, so the Auditor reads the second store itself, read only, and takes the list of files
// from its own blocks. This is how a failed or stopped nightly copy is told to someone outside Server 1.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	Auditor.SecondDir: the folder of the second store, read only. When set, CheckFiles (and so Watch) also checks
//	it. Alerts are of kind AlertFile with {Table: "second_files", Key: fingerprint, Case, What}:
//	    missing     a file that the blocks name is not there more than 36 hours after the Auditor received the
//	                block that names it (one night's copy, and a late start); looked for every night
//	    changed, unreadable   at once; every copy is read at least once in 30 days
//	A store that cannot be listed is one alert with a reason. The results of the two stores are kept apart, so
//	that a fault in one does not silence the same file's fault in the other. Files that no block names are not
//	expected in the second store.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

var caseAFiles = map[string]string{
	audittest.PhotoABC:    "abc",
	audittest.PhotoABCDBC: textABCDBC,
	audittest.FileSHA:     strings.Repeat("a", 1000000),
}

func newSecondStoreSite(t *testing.T) (*fileSite, string) {
	t.Helper()
	s := newFileSite(t)
	s.caseAOnly(t)
	second := t.TempDir()
	s.aud.SecondDir = second
	return s, second
}

func putIn(t *testing.T, dir, name, content string) {
	t.Helper()
	(&fileSite{dir: dir}).put(t, name, content)
}

func copyAll(t *testing.T, dir string) {
	t.Helper()
	for sha, content := range caseAFiles {
		putIn(t, dir, sha, content)
	}
}

// secondAlerts lists "fingerprint case what" of the second store.
func (s *fileSite) secondAlerts(t *testing.T) []string {
	t.Helper()
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range ofKind(alerts, auditor.AlertFile) {
		for _, d := range a.Differences {
			if d.Table == "second_files" {
				out = append(out, d.Key+" "+d.Case+" "+d.What)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (s *fileSite) wantSecond(t *testing.T, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := s.secondAlerts(t); !slices.Equal(got, want) {
		t.Errorf("alerts of the second store:\n%q\nwant\n%q", got, want)
	}
}

func TestSecondStore_CompleteCopiesRaiseNoAlert_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s, second := newSecondStoreSite(t)
	copyAll(t, second)
	for range 35 {
		s.clk.advance(day)
		s.run(t)
	}
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ofKind(alerts, auditor.AlertFile); len(got) != 0 {
		t.Errorf("alerts %+v, want none", got)
	}
}

func TestSecondStore_AFileNotCopiedIsAlertedAfterItsNight_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s, second := newSecondStoreSite(t)
	s.clk.advance(12 * time.Hour) // the night's copy need not have run yet
	s.run(t)
	s.wantSecond(t)

	putIn(t, second, audittest.PhotoABC, "abc")
	s.clk.advance(36 * time.Hour)
	s.run(t)
	s.run(t)
	s.wantSecond(t, audittest.PhotoABCDBC+" "+caseA+" missing", audittest.FileSHA+" "+caseA+" missing")

	// The copy catches up, then one file is lost again: that is a new fault. It is seen the next night,
	// although the file was read a short time ago.
	copyAll(t, second)
	s.clk.advance(day)
	s.run(t)
	if err := os.Remove(filepath.Join(second, audittest.PhotoABC)); err != nil {
		t.Fatal(err)
	}
	s.clk.advance(day)
	s.run(t)
	s.wantSecond(t, audittest.PhotoABCDBC+" "+caseA+" missing", audittest.FileSHA+" "+caseA+" missing",
		audittest.PhotoABC+" "+caseA+" missing")
}

func TestSecondStore_AChangedCopyIsAlertedWithin30Days_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s, second := newSecondStoreSite(t)
	copyAll(t, second)
	s.clk.advance(2 * day)
	s.run(t)
	putIn(t, second, audittest.PhotoABC, "abd")
	for range 30 {
		s.clk.advance(day)
		s.run(t)
	}
	s.wantSecond(t, audittest.PhotoABC+" "+caseA+" changed")
	s.wantAlertsOfFirstStore(t)
}

// wantAlertsOfFirstStore lists what is expected of the storage itself.
func (s *fileSite) wantAlertsOfFirstStore(t *testing.T, want ...string) {
	t.Helper()
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range ofKind(alerts, auditor.AlertFile) {
		for _, d := range a.Differences {
			if d.Table == "files" {
				got = append(got, d.Key+" "+d.Case+" "+d.What)
			}
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("alerts of the storage:\n%q\nwant\n%q", got, want)
	}
}

func TestSecondStore_AFaultInBothStoresIsToldForBoth_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s, second := newSecondStoreSite(t)
	copyAll(t, second)
	s.put(t, audittest.PhotoABC, "abd")
	putIn(t, second, audittest.PhotoABC, "abd")
	s.clk.advance(31 * day)
	s.run(t)
	s.wantSecond(t, audittest.PhotoABC+" "+caseA+" changed")
	s.wantAlertsOfFirstStore(t, audittest.PhotoABC+" "+caseA+" changed")
}

func TestSecondStore_AStoreThatCannotBeReadIsAlerted_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s, _ := newSecondStoreSite(t)
	s.aud.SecondDir = filepath.Join(t.TempDir(), "not-mounted")
	s.clk.advance(31 * day)
	// The run tells of the fault; the storage itself is still read.
	for range 2 {
		if _, err := s.aud.CheckFiles(context.Background(), s.dir); err == nil {
			t.Fatal("no error for a second store that is not there")
		}
		s.clk.advance(day)
	}
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ofKind(alerts, auditor.AlertFile); len(got) != 1 || !strings.Contains(got[0].Reason, "second") {
		t.Fatalf("alerts %+v, want one that names the second store", got)
	}
	if n := count(t, s.admin, "file_checks"); n < 3 {
		t.Errorf("%d results kept: the storage itself was not read", n)
	}
}
