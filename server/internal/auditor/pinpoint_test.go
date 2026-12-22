package auditor_test

// F6.5 (FR-AUD-03, SDS §5.3 step 6): a mismatch names the changed blocks and the
// changed records, with the right value and the value found.
//
// A Difference:
//
//	Table  "ledger_blocks", "cases", "case_files", "items", "users" or "auditor_copy".
//	Block  the block number; 0 for a working row.
//	Case   the case it belongs to, taken from the Auditor's block for a block. Empty
//	       for a user row or a block of no case. F6.11 holds this case, or the whole
//	       ledger when it is empty (FR-ALR-03).
//	Key    items: the mark; case_files: the fingerprint in hex; users: the user ID.
//	What   "changed", "missing" (the blocks give it, the main database does not have
//	       it) or "added".
//	Field  the column of a changed row. For a block: "envelope" when the SHA-256 of
//	       the stored bytes is not the Auditor's code, else the column that differs.
//	Right, Found  the value the Auditor's blocks give and the value in the main
//	       database. Text is the text. For a block's envelope: the two codes in hex,
//	       never the envelope itself.
//
// One changed block is one Difference: when the envelope differs, its columns are
// not reported too.

import (
	"encoding/hex"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func sorted(d []auditor.Difference) []string {
	out := make([]string, len(d))
	for i, v := range d {
		out[i] = fmt.Sprintf("%+v", v)
	}
	slices.Sort(out)
	return out
}

// wantDifferences checks that the full check names exactly these, and that its
// alert holds the same.
func (s *site) wantDifferences(t *testing.T, want ...auditor.Difference) {
	t.Helper()
	res := s.check(t)
	if got := sorted(res.Differences); !slices.Equal(got, sorted(want)) {
		t.Errorf("Check found\n %q\nwant\n %q", got, sorted(want))
	}
	alerts := s.alerts(t)
	if len(alerts) != 1 || !slices.Equal(sorted(alerts[0].Differences), sorted(res.Differences)) {
		t.Errorf("alerts = %+v, want one that holds what the check found", alerts)
	}
}

// blockDiff is the difference of a block whose stored bytes are those of found.
func blockDiff(right, found ledger.Block) auditor.Difference {
	return auditor.Difference{Table: "ledger_blocks", Block: right.N, Case: right.CaseRef, What: "changed", Field: "envelope",
		Right: hex.EncodeToString(right.Code[:]), Found: hex.EncodeToString(found.Code[:])}
}

func later(t *testing.T, b ledger.Block) ledger.Block {
	t.Helper()
	return resigned(t, b, func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) })
}

func TestCheck_NamesTheChangedBlock_FR_AUD_03(t *testing.T) {
	t.Parallel()
	for name, codeToo := range map[string]bool{"envelope only": false, "envelope and code together": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			b := s.c.Blocks[midBlock]
			forged := later(t, b)
			if codeToo {
				s.writeEnvelope(t, b.N, forged)
			} else {
				s.tamper(t, `UPDATE ledger_blocks SET envelope = $2 WHERE n = $1`, b.N, forged.Envelope)
			}
			s.wantDifferences(t, blockDiff(b, forged))
		})
	}
}

func TestCheck_NamesTheChangedColumnOfABlock_FR_AUD_03(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	b := s.c.Blocks[midBlock]
	s.tamper(t, `UPDATE ledger_blocks SET case_ref = '999/2026' WHERE n = $1`, b.N)
	s.wantDifferences(t, auditor.Difference{Table: "ledger_blocks", Block: b.N, Case: b.CaseRef, What: "changed",
		Field: "case_ref", Right: b.CaseRef, Found: "999/2026"})
}

func TestCheck_NamesRemovedSwappedAndAddedBlocks_FR_AUD_03(t *testing.T) {
	t.Parallel()
	gone := func(b ledger.Block) auditor.Difference {
		return auditor.Difference{Table: "ledger_blocks", Block: b.N, Case: b.CaseRef, What: "missing"}
	}
	for name, v := range map[string]func(t *testing.T, s *site) []auditor.Difference{
		// Only the removed block: those after it are unchanged.
		"removed from the middle": func(t *testing.T, s *site) []auditor.Difference {
			b := s.c.Blocks[midBlock]
			s.tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, b.N)
			return []auditor.Difference{gone(b)}
		},
		"the last one removed": func(t *testing.T, s *site) []auditor.Difference {
			b := s.c.Blocks[len(s.c.Blocks)-1]
			s.tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, b.N)
			return []auditor.Difference{gone(b)}
		},
		"two swapped": func(t *testing.T, s *site) []auditor.Difference {
			a, b := s.c.Blocks[midBlock], s.c.Blocks[otherBlock]
			s.writeEnvelope(t, a.N, b)
			s.writeEnvelope(t, b.N, a)
			return []auditor.Difference{blockDiff(a, b), blockDiff(b, a)}
		},
		"one added": func(t *testing.T, s *site) []auditor.Difference {
			forged := s.c.Make(s.c.Session(audittest.Actor{ID: "u-nobody", Role: audittest.IO.Role}, caseA, "comment.added",
				map[string]any{"text": "planted"}))
			insertMainBlock(t, replica{s, t}, forged)
			return []auditor.Difference{{Table: "ledger_blocks", Block: forged.N, Case: caseA, What: "added",
				Found: hex.EncodeToString(forged.Code[:])}}
		},
		// A chain rewritten from one block on: every block from there is named.
		"rewritten from the middle on": func(t *testing.T, s *site) []auditor.Difference {
			var want []auditor.Difference
			prev := s.c.Blocks[len(s.c.Blocks)-4].Code
			for _, b := range s.c.Blocks[len(s.c.Blocks)-3:] {
				forged := resigned(t, b, func(e *ledger.Envelope) {
					e.Prev, e.SavedAt = prev, e.SavedAt.Add(time.Second)
				})
				prev = forged.Code
				s.writeEnvelope(t, b.N, forged)
				want = append(want, blockDiff(b, forged))
			}
			return want
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.wantDifferences(t, v(t, s)...)
		})
	}
}

func TestCheck_NamesTheChangedRecordAndValues_FR_AUD_03(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	row := func(table, caseRef, key, field, right, found string) auditor.Difference {
		return auditor.Difference{Table: table, Case: caseRef, Key: key, What: "changed", Field: field, Right: right, Found: found}
	}
	whole := func(table, caseRef, key, what string) auditor.Difference {
		return auditor.Difference{Table: table, Case: caseRef, Key: key, What: what}
	}
	for name, v := range map[string]struct {
		query string
		want  []auditor.Difference
	}{
		"case field": {`UPDATE cases SET offence = 'Theft' WHERE case_ref = '318/2026'`,
			[]auditor.Difference{row("cases", caseA, "", "offence", "Cheating by personation", "Theft")}},
		"item field": {`UPDATE items SET seal_no = 'S-9999' WHERE case_ref = '318/2026' AND mark = 'M-1'`,
			[]auditor.Difference{row("items", caseA, "M-1", "seal_no", "S-1001", "S-9999")}},
		"a field set by a later step": {`UPDATE items SET new_seal_no = 'S-9999' WHERE case_ref = '318/2026' AND mark = 'M-1'`,
			[]auditor.Difference{row("items", caseA, "M-1", "new_seal_no", "S-2001", "S-9999")}},
		"user field": {`UPDATE users SET role = 'lab_manager' WHERE user_id = 'u-an'`,
			[]auditor.Difference{row("users", "", "u-an", "role", "analyst", "lab_manager")}},
		"two fields of two records": {`WITH a AS (UPDATE cases SET court = 'x' WHERE case_ref = '9/2026' RETURNING 1)
			UPDATE cases SET court = 'y' WHERE case_ref = '318/2026'`,
			[]auditor.Difference{row("cases", caseB, "", "court", "CJM Court, Lucknow", "x"),
				row("cases", caseA, "", "court", "CJM Court, Lucknow", "y")}},
		"case row removed": {`DELETE FROM cases WHERE case_ref = '9/2026'`,
			[]auditor.Difference{whole("cases", caseB, "", "missing")}},
		"item row added": {`INSERT INTO items SELECT (json_populate_record(i, '{"mark": "M-9"}')).* FROM items i WHERE case_ref = '9/2026' AND mark = 'M-1'`,
			[]auditor.Difference{whole("items", caseB, "M-9", "added")}},
		"document row removed": {`DELETE FROM case_files WHERE case_ref = '9/2026' AND kind = 'seizure_list'`,
			[]auditor.Difference{whole("case_files", caseB, audittest.PhotoABCDBC, "missing")}},
		"user row added": {`INSERT INTO users SELECT (json_populate_record(u, '{"user_id": "u-planted"}')).* FROM users u WHERE user_id = 'u-an'`,
			[]auditor.Difference{whole("users", "", "u-planted", "added")}},
	} {
		s.tamper(t, v.query)
		res := s.check(t)
		if got := sorted(res.Differences); !slices.Equal(got, sorted(v.want)) {
			t.Errorf("%s: Check found\n %q\nwant\n %q", name, got, sorted(v.want))
		}
		restore()
		if res := s.check(t); len(res.Differences) != 0 {
			t.Fatalf("%s: still %+v after it was put right", name, res.Differences)
		}
	}
}

// An administrator changes a block and its row together. The expected rows come
// from the Auditor's blocks, so both are named.
func TestCheck_NamesBlockAndRecordChangedTogether_FR_AUD_03(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	s.c.Case(caseA, audittest.Registered)
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	b := s.c.Blocks[len(s.c.Blocks)-1]
	// The same registration with another offence, signed again by the IO.
	data := audittest.RegData()
	data["case"].(map[string]any)["offence"] = "Theft"
	signed := s.c.DSC(audittest.IO, caseA, "case.registered", data)
	forged := resigned(t, b, func(e *ledger.Envelope) { e.Content, e.Signatures = signed.Content, signed.Signatures })
	s.writeEnvelope(t, b.N, forged)
	s.tamper(t, `UPDATE ledger_blocks SET action_id = $2 WHERE n = $1`, b.N, forged.ActionID)
	s.tamper(t, `UPDATE cases SET offence = 'Theft' WHERE case_ref = $1`, caseA)
	s.wantDifferences(t, blockDiff(b, forged), auditor.Difference{Table: "cases", Case: caseA, What: "changed",
		Field: "offence", Right: "Cheating by personation", Found: "Theft"})
}

// FR-AUD-03: change one among 10,000.
func TestCheck_NamesOneChangedBlockAmong10000_FR_AUD_03(t *testing.T) {
	t.Parallel()
	s := bigSite(t, 10000)
	b := s.c.Blocks[7321]
	forged := later(t, b)
	s.writeEnvelope(t, b.N, forged)
	s.wantDifferences(t, blockDiff(b, forged))
}
