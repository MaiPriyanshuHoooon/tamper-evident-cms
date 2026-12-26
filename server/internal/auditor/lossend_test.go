package auditor_test

// F9.6 (D-74, FR-ALR-04): a hold that the Auditor placed because records are missing at the end of the main ledger
// ends by itself once they are all back and a full check matches. The two signatures follow. Any other difference
// keeps the rule of two signatures.

import (
	"cmp"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// What a restore gives today and keeps giving: put back before any comparison, there is no hold at all.
func TestLossEnd_PutBackBeforeAnyComparisonPlacesNoHold_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.keepReceipts(t)
	r := s.restoreTo(t, backupAt)
	r.mustPutBack(t, s.copyOut(t))
	s.ro = dbtestRO(t, r)
	s.clk.advance(30 * time.Second)
	s.clean(t)
	s.check(t)
	s.wantHeld(t)
}

// standing are the holds that still refuse work: neither released nor ended by themselves.
func (s *site) standing(t *testing.T) []string {
	t.Helper()
	out := []string{}
	for _, h := range s.holds(t) {
		if h.Released.IsZero() && h.Ended.IsZero() {
			out = append(out, h.CaseRef)
		}
	}
	slices.Sort(out)
	return out
}

func (s *site) wantStanding(t *testing.T, refs ...string) {
	t.Helper()
	want := append([]string{}, refs...)
	slices.Sort(want)
	if got := s.standing(t); !slices.Equal(got, want) {
		t.Fatalf("standing holds: %q, want %q", got, want)
	}
}

// mainReceipts gives the main database the receipts it does not have yet, as the feed does.
func (s *site) mainReceipts(t *testing.T) {
	t.Helper()
	rows, err := s.admin.Query(`SELECT n, alg, code, received_at, sig, late FROM receipts ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r ledger.Receipt
		var code []byte
		if err := rows.Scan(&r.N, &r.Alg, &code, &r.Time, &r.Sig, &r.Late); err != nil {
			t.Fatal(err)
		}
		if _, err := s.main.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (n) DO NOTHING`, r.N, r.Alg, code, r.Time, r.Sig, r.Late); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// loss is the main ledger without its two newest records, a comment on case A and one on case B. A comment
// gives no row, so the rows agree with what is left, as after a restore.
type loss struct{ a, b ledger.Block }

func (s *site) newRecords(t *testing.T, second string) loss {
	t.Helper()
	var l loss
	for _, p := range []struct {
		ref string
		to  *ledger.Block
	}{{caseA, &l.a}, {second, &l.b}} {
		*p.to = s.comment(p.ref, "before the crash")
		insertMainBlock(t, s.main, *p.to)
		if err := s.send(t, *p.to); err != nil {
			t.Fatal(err)
		}
	}
	s.mainReceipts(t)
	return l
}

func (s *site) lose(t *testing.T) loss {
	t.Helper()
	return s.loseWith(t, caseB)
}

// loseWith is lose with the newest record on the case named.
func (s *site) loseWith(t *testing.T, second string) loss {
	t.Helper()
	l := s.newRecords(t, second)
	s.tamper(t, `DELETE FROM ledger_blocks WHERE n >= $1`, l.a.N)
	s.tamper(t, `DELETE FROM receipts WHERE n >= $1`, l.a.N)
	return l
}

// back puts the lost records and their first receipts back.
func (s *site) back(t *testing.T, l loss) {
	t.Helper()
	insertMainBlock(t, s.main, l.a)
	insertMainBlock(t, s.main, l.b)
	s.mainReceipts(t)
}

// finish is what follows a repair: a full check, then the main server saves what the Auditor offers.
func (s *site) finish(t *testing.T) {
	t.Helper()
	s.clk.advance(time.Minute)
	if _, err := s.aud.Check(context.Background(), s.ro); err != nil {
		t.Fatal(err)
	}
	s.deliverSystem(t)
}

// wantEnded fails unless no hold stands, none is released and each of want has ended.
func (s *site) wantEnded(t *testing.T, want int) {
	t.Helper()
	s.wantStanding(t)
	n := 0
	for _, h := range s.holds(t) {
		if !h.Ended.IsZero() && h.Released.IsZero() {
			n++
		}
	}
	if n != want {
		t.Fatalf("holds %+v: %d ended without the signatures, want %d", s.holds(t), n, want)
	}
}

func (s *site) wantNoEnd(t *testing.T) {
	t.Helper()
	for _, h := range s.holds(t) {
		if !h.Ended.IsZero() {
			t.Fatalf("the hold of alert %d on %q ended by itself", h.Alert, h.CaseRef)
		}
	}
	if s.find(t, "hold.ended") != nil {
		t.Fatal("the Auditor offers to end a hold")
	}
}

func TestLossEnd_RestorePutBackAndMatchEndsTheHoldsAndTheSignaturesFollow_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.keepReceipts(t)
	r := s.restoreTo(t, backupAt)
	s.main, s.ro = r.db, dbtestRO(t, r)
	s.compare(t)
	held := s.standing(t)
	if len(held) < 2 || held[0] != "" {
		t.Fatalf("on hold after the restore: %q, want the whole ledger and cases", held)
	}
	s.wantNoEnd(t)
	file := s.copyOut(t)
	r.mustPutBack(t, file)
	s.clean(t)
	s.wantNoEnd(t) // not before a full check has matched
	s.finish(t)
	s.wantEnded(t, len(held))

	// Work goes on: a record gets its receipt.
	if err := s.send(t, s.comment(caseA, "after the crash")); err != nil {
		t.Fatalf("a record after the hold ended = %v", err)
	}
	insertMainBlock(t, s.main, s.c.Blocks[len(s.c.Blocks)-1])

	// The end is the Auditor's own record, and not a release.
	var ends int
	for _, b := range s.c.Blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		switch actionOf(t, e.Content) {
		case "hold.released":
			t.Fatal("a release was made")
		case "hold.ended":
			ends++
			if len(e.Signatures) != 1 || !ledger.SignedWith(s.key.Public(), e.Content, e.Signatures[0]) {
				t.Fatalf("hold.ended is not signed with the Auditor's key: %+v", e.Signatures)
			}
		}
	}
	if ends != len(held) {
		t.Fatalf("%d hold.ended records, want %d", ends, len(held))
	}

	// The incident stays open until both have signed, as today.
	alert := s.holds(t)[0].Alert
	s.writeRecord(t, alert)
	for range held {
		content := s.prepare(t, alert, "hold.released")
		if !holdsValue(t, content, s.holds(t)[0].Ended.Format(time.RFC3339)) {
			t.Fatalf("the release does not say that the hold had ended: %s", content)
		}
		s.signed(t, content, audittest.AU)
		s.deliverSystem(t)
		if s.find(t, "hold.released") != nil {
			t.Fatal("a release with one signature is offered")
		}
		s.signed(t, content, audittest.LM)
		s.deliverSystem(t)
	}
	for _, h := range s.holds(t) {
		if h.Released.IsZero() {
			t.Fatalf("hold %+v: the incident is still open after both signed", h)
		}
	}
}

// Every other difference, at any time while the hold stands, keeps the rule of two signatures.
func TestLossEnd_AnyOtherDifferenceKeepsTheTwoSignatures_FR_ALR_04(t *testing.T) {
	t.Parallel()
	seal := func(t *testing.T, s *site, v string) {
		t.Helper()
		s.tamper(t, `UPDATE items SET seal_no = $2 WHERE case_ref = $1 AND mark = 'M-1'`, caseA, v)
	}
	for name, c := range map[string]struct {
		before func(t *testing.T, s *site)         // before the loss
		first  func(t *testing.T, s *site)         // after the loss, before the first comparison
		during func(t *testing.T, s *site, l loss) // while the hold stands
		second string                              // the case of the newest lost record; caseB if empty
	}{
		"a changed row found with the loss": {first: func(t *testing.T, s *site) { seal(t, s, "S-9999") },
			during: func(t *testing.T, s *site, _ loss) { seal(t, s, "S-1001") }},
		"a row changed while the hold stands and put right again": {during: func(t *testing.T, s *site, _ loss) {
			seal(t, s, "S-9999")
			s.compare(t)
			seal(t, s, "S-1001")
		}},
		"another record under a lost number, as a server that ran writes it": {during: func(t *testing.T, s *site, l loss) {
			b := resigned(t, l.a, func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) })
			insertMainBlock(t, s.main, b)
			s.compare(t)
			s.tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, b.N)
		}},
		"a record added above the Auditor's copy": {during: func(t *testing.T, s *site, l loss) {
			b := s.c.Make(s.c.Session(audittest.IO, caseB, "comment.added", map[string]any{"text": "x"}))
			b.N = l.b.N + 7
			insertMainBlock(t, s.main, b)
			s.compare(t)
			s.tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, b.N)
		}},
		"a hold for another cause": {before: func(t *testing.T, s *site) {
			const offence = `UPDATE cases SET offence = $2 WHERE case_ref = $1`
			var was string
			if err := s.main.QueryRow(`SELECT offence FROM cases WHERE case_ref = $1`, caseB).Scan(&was); err != nil {
				t.Fatal(err)
			}
			s.tamper(t, offence, caseB, "changed")
			s.compare(t)
			s.tamper(t, offence, caseB, was)
		}, second: caseA},
		"the Auditor's own restore": {during: func(t *testing.T, s *site, _ loss) {
			if err := s.aud.Restored(context.Background()); err != nil {
				t.Fatal(err)
			}
		}},
		"a record saved while held": {during: func(t *testing.T, s *site, _ loss) {
			b := s.comment(caseA, "while held")
			s.wantStoredWithoutReceipt(t, b)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			if c.before != nil {
				c.before(t, s)
			}
			l := s.loseWith(t, cmp.Or(c.second, caseB))
			if c.first != nil {
				c.first(t, s)
			}
			s.compare(t)
			if c.during != nil {
				c.during(t, s, l)
			}
			s.back(t, l)
			// What the Auditor took while held is put back too.
			for _, b := range s.c.Blocks[l.b.N:] {
				var held bool
				if err := s.admin.QueryRow(`SELECT EXISTS (SELECT 1 FROM held_blocks WHERE n = $1)`, b.N).Scan(&held); err != nil {
					t.Fatal(err)
				}
				if held {
					insertMainBlock(t, s.main, b)
				}
			}
			s.finish(t)
			s.finish(t)
			s.wantNoEnd(t)
			if len(s.standing(t)) == 0 {
				t.Fatal("no hold stands")
			}
		})
	}
}

func TestLossEnd_NotWhileRecordsOrReceiptsAreMissing_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := s.lose(t)
	s.compare(t)
	s.finish(t)
	s.wantNoEnd(t)
	insertMainBlock(t, s.main, l.a)
	s.finish(t)
	s.wantNoEnd(t) // one record is still missing
	insertMainBlock(t, s.main, l.b)
	s.finish(t)
	s.wantNoEnd(t) // the records are back without their first receipts
	s.mainReceipts(t)
	s.finish(t)
	s.wantEnded(t, 2)
}

func TestLossEnd_EachRestoreIsItsOwnIncident_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := s.lose(t)
	s.compare(t)
	s.back(t, l)
	s.finish(t)
	s.wantEnded(t, 2)
	first := s.holds(t)[0].Alert
	l = s.lose(t)
	s.clk.advance(30 * time.Second)
	s.compare(t)
	s.wantStanding(t, "", caseA)
	s.back(t, l)
	s.finish(t)
	s.wantEnded(t, 4)
	alerts := map[int64]bool{}
	for _, h := range s.holds(t) {
		alerts[h.Alert] = true
	}
	if len(alerts) != 2 || !alerts[first] {
		t.Fatalf("holds %+v: want two incidents", s.holds(t))
	}
}

// The signatures that follow lift nothing: a hold placed since then stays.
func TestLossEnd_TheSignaturesOfAnEndedHoldLiftNoLaterHold_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := s.lose(t)
	s.compare(t)
	s.back(t, l)
	s.finish(t)
	alert := s.holds(t)[0].Alert
	s.writeRecord(t, alert)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	s.tamper(t, `UPDATE items SET seal_no = 'S-1001' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
	s.clk.advance(time.Minute)
	s.check(t)
	s.release(t, alert)
	s.release(t, alert)
	s.wantStanding(t, caseA)
	// The main server reads the same from its blocks: the hold placed since then stands.
	var of []ledger.Block
	for _, blk := range s.c.Blocks {
		if blk.CaseRef == caseA {
			of = append(of, blk)
		}
	}
	state, err := workflow.StateOf(of)
	if err != nil || !state.Held {
		t.Fatalf("case A by its blocks: held %v, %v; want held", state.Held, err)
	}
}

// A hold.ended that the Auditor did not make is refused: by the Auditor, the main server's rules and put-back.
func TestLossEnd_AForgedEndIsRefused_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := s.lose(t)
	s.compare(t)
	s.back(t, l)
	s.clk.advance(time.Minute)
	s.check(t)
	offered := s.find(t, "hold.ended")
	if offered == nil {
		t.Fatal("no end is offered")
	}
	forged := *offered
	sig := s.pki.Sign(audittest.AU.Cert, "auditor", forged.Content)
	forged.Signatures = []ledger.Signature{{By: offered.Signatures[0].By, Certs: []string{}, CRLs: []string{}, Sig: sig.Sig}}
	s.c.At = s.clk.Now()
	b := s.c.Make(forged)
	if err := s.send(t, b); err == nil {
		t.Fatal("the Auditor took a forged hold.ended")
	}
	for _, h := range s.holds(t) {
		if !h.Ended.IsZero() {
			t.Fatalf("a hold ended: %+v", h)
		}
	}

	var faults []error
	workflow.CheckPackage(context.Background(), []ledger.Block{caseEnd(t, s, forged)}, mustHistory(t, s), s.pki.Pool,
		&auth.RevocationLists{DB: s.main}, s.key.Public(), func(_ ledger.Block, err error) { faults = append(faults, err) })
	if len(faults) == 0 {
		t.Fatal("the checks of a court package took a forged hold.ended")
	}
}

// caseEnd is the forged end as a block of case A, which is all that a court package judges.
func caseEnd(t *testing.T, s *site, forged ledger.Signed) ledger.Block {
	t.Helper()
	for _, b := range s.system(t) {
		if actionOf(t, b.Content) != "hold.ended" {
			continue
		}
		if ref, _, err := ledger.ReadContent(b.Content); err == nil && ref == caseA {
			forged.Content = b.Content
			sig := s.pki.Sign(audittest.AU.Cert, "auditor", b.Content)
			forged.Signatures[0].Sig = sig.Sig
			return s.c.Make(forged)
		}
	}
	t.Fatal("no end of case A is offered")
	return ledger.Block{}
}

func mustHistory(t *testing.T, s *site) users.History {
	t.Helper()
	var noCase []ledger.Block
	for _, b := range s.c.Blocks {
		if b.CaseRef == "" {
			noCase = append(noCase, b)
		}
	}
	h, err := users.HistoryOf(noCase)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// The Auditor's check of one case (F6.19) judges the loss as a comparison does: asked while records are missing,
// it spoils nothing. And the report of a period (F6.20) does not give an end as a release.
func TestLossEnd_ACheckOfOneCaseSpoilsNothingAndTheReportSaysEnded_FR_ALR_04(t *testing.T) {
	t.Parallel()
	for name, first := range map[string]bool{"before the first comparison": true, "after it": false} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			l := s.lose(t)
			if !first {
				s.compare(t)
			}
			s.verify(t, caseA)
			s.compare(t)
			s.back(t, l)
			s.finish(t)
			s.wantStanding(t)
			p := newPortal(t, s)
			var got struct {
				Holds []struct{ Released, Ended *time.Time }
			}
			p.get(p.signIn(audittest.AU), "/api/report?from="+s.day()+"&to="+s.day(), &got)
			for _, h := range got.Holds {
				if h.Ended == nil || h.Released != nil {
					t.Fatalf("report hold %+v, want ended and not released", h)
				}
			}
			if len(got.Holds) == 0 {
				t.Fatal("the report names no hold")
			}
		})
	}
}

// A changed row that the check of one case sees is a difference like any other.
func TestLossEnd_AChangeSeenByTheCheckOfOneCaseKeepsTheTwoSignatures_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := s.lose(t)
	s.compare(t)
	s.tamper(t, changeSeal, caseA)
	s.verify(t, caseA)
	s.tamper(t, `UPDATE items SET seal_no = 'S-1001' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
	s.back(t, l)
	s.finish(t)
	s.wantNoEnd(t)
}

// A hold that ended by itself refuses nothing while the two signatures are missing: an erasure by order removes the
// files of the case, and the nightly check does not report them.
func TestLossEnd_AfterAHoldEndedByItselfAnErasureIsNoLoss_FR_ALR_04_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	s.c.Case(caseA, audittest.Released)
	s.c.Case(caseB, audittest.Released)
	s.c.Push(s.c.DSC(audittest.LM, caseA, "item.kept", keptBoth()))
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	st := storeSite{s, &fileSite{env: s.env, clk: s.clk, aud: s.aud, dir: t.TempDir()}}
	for sha, body := range released {
		st.files.put(t, sha, body)
	}

	l := s.lose(t)
	s.compare(t)
	s.back(t, l)
	s.finish(t)
	s.wantStanding(t)
	st.night(t) // the files are read as good after the holds began
	before := len(s.holds(t))

	// Case B names the same files, so it is erased too; it is first closed.
	s.c.At = s.clk.Now()
	for _, b := range []ledger.Block{
		s.c.Push(s.c.DSC(audittest.LM, caseB, "item.kept", keptBoth())),
		s.c.Push(s.c.DSC(audittest.LM, caseA, "erasure.ordered", erasureData(), audittest.TL)),
		s.c.Push(s.c.DSC(audittest.LM, caseB, "erasure.ordered", erasureData(), audittest.TL)),
	} {
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d after the hold ended: %v", b.N, err)
		}
		insertMainBlock(t, s.main, b)
	}
	st.files.put(t, shaOrder, textOrder)
	st.files.removeAll(t, st.files.dir)
	s.clk.advance(31 * day) // every file has its turn again
	st.night(t)
	st.files.wantAlerts(t)
	if got := s.holds(t); len(got) != before {
		t.Errorf("holds %+v: an erasure by order placed a hold", got)
	}
	s.wantStanding(t)
}
