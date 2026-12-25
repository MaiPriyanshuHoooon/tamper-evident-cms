package auditor_test

// FR-RET-02, FR-AUD-03 (M11 audit S7): the account of the web server may add to erased_files, the list of the files
// that the nightly copy does not report as lost. The full check reports a row that no erasure order explains: one
// that counts, of every case that named the file when it was given. The 30-second comparison does not look: it
// would have to read every block.

import (
	"encoding/hex"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// A fingerprint that no case names.
var shaNoCase = strings.Repeat("ab", 32)

// noteErased adds rows to the main server's list of erased files.
func noteErased(t *testing.T, s *site, names ...string) {
	t.Helper()
	for _, name := range names {
		sha, err := hex.DecodeString(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.main.Exec(`INSERT INTO erased_files (sha256, alg, removed_at) VALUES ($1, 'SHA-256', $2)`,
			sha, audittest.Time); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCheck_ARowOfAnErasedFileThatNoOrderExplainsIsReported_FR_RET_02_FR_AUD_03(t *testing.T) {
	files := slices.Sorted(maps.Keys(released))
	rows := func(cases ...string) (out []string) {
		for _, sha := range files {
			for _, ref := range cases {
				out = append(out, sha+" "+ref)
			}
		}
		return out
	}
	for name, c := range map[string]struct {
		ordered []string // the cases with an erasure order, then the case that is made after the order
		later   bool     // case B is registered after the order of case A, with the same files
		noted   []string // the rows of erased_files
		want    []string // "fingerprint case" of each difference
	}{
		"no order":                         {noted: files, want: rows(caseA, caseB)},
		"another case still needs them":    {ordered: []string{caseA}, noted: files, want: rows(caseB)},
		"every case is ordered":            {ordered: []string{caseA, caseB}, noted: files},
		"taken in again after the removal": {ordered: []string{caseA}, later: true, noted: files},
		"the court order, and a file of no case": {ordered: []string{caseA, caseB}, noted: []string{shaOrder, shaNoCase},
			want: []string{shaOrder + " " + caseA, shaOrder + " " + caseB, shaNoCase + " "}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newUnloadedSite(t)
			closed := func(ref string) {
				s.c.Case(ref, audittest.Released)
				s.c.Push(s.c.DSC(audittest.LM, ref, "item.kept", keptBoth()))
			}
			order := func(ref string) {
				s.c.Push(s.c.DSC(audittest.LM, ref, "erasure.ordered", erasureData(), audittest.TL))
			}
			closed(caseA)
			if !c.later {
				closed(caseB)
			}
			for _, ref := range c.ordered {
				order(ref)
			}
			if c.later {
				closed(caseB)
			}
			s.loadMainWith(t, shaOrder)
			s.deliverFirst(t, len(s.c.Blocks))
			s.clean(t)
			noteErased(t, s, c.noted...)
			var got []string
			for _, d := range s.check(t).Differences {
				if d.Table != "erased_files" || d.What != "added" {
					t.Errorf("difference %+v", d)
				}
				got = append(got, d.Key+" "+d.Case)
			}
			slices.Sort(got)
			slices.Sort(c.want)
			if !slices.Equal(got, c.want) {
				t.Errorf("reported:\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

// The comparison runs every 30 seconds and has a time limit: it reads no block for the list of erased files. Here
// the bytes of the Auditor's blocks cannot be parsed once the expected rows are built, so a reading of them fails.
func TestCompare_ReadsNoBlockForTheErasedFiles_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t) // the expected rows are built
	noteErased(t, s, audittest.PhotoABC)
	if _, err := s.admin.Exec(`SET session_replication_role = replica; UPDATE blocks SET envelope = 'x';
		SET session_replication_role = origin`); err != nil {
		t.Fatal(err)
	}
	s.clean(t)
}

// A quick comparison that matches does not see such a row, so it does not end the incident: the next full check
// raises no second alert.
func TestCheck_AnUnexplainedRowIsAlertedOnce_FR_AUD_03(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	noteErased(t, s, audittest.PhotoABC)
	s.check(t)
	raised := len(s.alerts(t))
	if raised == 0 {
		t.Fatal("no alert")
	}
	s.clk.advance(time.Hour)
	s.clean(t)
	s.check(t)
	if got := s.alerts(t); len(got) != raised {
		t.Errorf("%d alerts after a second full check, want %d: %+v", len(got), raised, got)
	}
}
