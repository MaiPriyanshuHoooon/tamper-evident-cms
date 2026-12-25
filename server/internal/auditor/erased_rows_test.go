package auditor_test

// FR-RET-02, FR-AUD-03 (M11 audit S7): the account of the web server may add to erased_files, the list of the files
// that the nightly copy does not report as lost. The comparison reports a row that no erasure order explains: one
// that counts, of every case that named the file when it was given.

import (
	"encoding/hex"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// A fingerprint that no case names.
var shaNoCase = strings.Repeat("ab", 32)

func TestCompare_ARowOfAnErasedFileThatNoOrderExplainsIsReported_FR_RET_02_FR_AUD_03(t *testing.T) {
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
			for _, name := range c.noted {
				sha, err := hex.DecodeString(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.main.Exec(`INSERT INTO erased_files (sha256, alg, removed_at) VALUES ($1, 'SHA-256', $2)`,
					sha, audittest.Time); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			for _, d := range s.compare(t).Differences {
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
