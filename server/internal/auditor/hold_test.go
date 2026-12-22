package auditor_test

// F6.11: a mismatch puts a hold on the case, and the hold is kept on the Auditor (FR-ALR-01, FR-ALR-03,
// FR-WF-10; SDS 3.6 check 7, 5.3 step 6, 7 "Hold, incident and release"; ADR-013).
//
// THE INTERFACE UNDER TEST (the Auditor's side; hold, incident and release):
//
//	var ErrHeld error                     Receive of a block of a held case (or of any block while the whole
//	                                      ledger is held): stored, no receipt, alert.
//	type Hold struct{ Alert int64; CaseRef string; Since, Released time.Time }
//	                                      CaseRef "" is the whole ledger. Released is zero while it lasts.
//	                                      Alert is the number of the alert, and of its incident.
//	(*Auditor).Holds(ctx) ([]Hold, error)  oldest first
//
// A hold exists as soon as the comparison that found the difference returns. Only the Auditor's own findings
// place one; nothing that the main server says does.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// One change of the main database that concerns case A and nothing else.
const changeSeal = `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`

func (s *site) holds(t *testing.T) []auditor.Hold {
	t.Helper()
	h, err := s.aud.Holds(context.Background())
	if err != nil {
		t.Fatalf("Holds: %v", err)
	}
	return h
}

// held is the case numbers of the holds that still last, sorted; "" is the whole ledger.
func (s *site) held(t *testing.T) []string {
	t.Helper()
	out := []string{}
	for _, h := range s.holds(t) {
		if h.Released.IsZero() {
			out = append(out, h.CaseRef)
		}
	}
	slices.Sort(out)
	return out
}

func (s *site) wantHeld(t *testing.T, refs ...string) {
	t.Helper()
	want := append([]string{}, refs...)
	slices.Sort(want)
	if got := s.held(t); !slices.Equal(got, want) {
		t.Fatalf("on hold: %q, want %q", got, want)
	}
}

// send gives the Auditor a block on time, as the main server would, and returns what it answered.
func (s *site) send(t *testing.T, b ledger.Block) error {
	t.Helper()
	en, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	s.clock.T = en.SavedAt
	_, err = s.a.Receive(context.Background(), b.Envelope, s.clock.T)
	return err
}

// comment is the next block: a comment on the case, at the Auditor's time.
func (s *site) comment(ref, text string) ledger.Block {
	s.c.At = s.clk.Now()
	return s.c.Push(s.c.Session(audittest.IO, ref, "comment.added", map[string]any{"text": text}))
}

// wantStoredWithoutReceipt is check 7 of SDS 3.6: the block is kept, gets no receipt and raises an alert.
func (s *site) wantStoredWithoutReceipt(t *testing.T, b ledger.Block) {
	t.Helper()
	alerts := len(s.alerts(t))
	if err := s.send(t, b); !errors.Is(err, auditor.ErrHeld) {
		t.Fatalf("Receive of block %d of a held case = %v, want ErrHeld", b.N, err)
	}
	var stored []byte
	if err := s.admin.QueryRow(`SELECT envelope FROM blocks WHERE n = $1`, b.N).Scan(&stored); err != nil || !bytes.Equal(stored, b.Envelope) {
		t.Fatalf("block %d was not stored as sent: %v", b.N, err)
	}
	var receipts int
	if err := s.admin.QueryRow(`SELECT count(*) FROM receipts WHERE n = $1`, b.N).Scan(&receipts); err != nil || receipts != 0 {
		t.Fatalf("block %d has %d receipts (%v), want none", b.N, receipts, err)
	}
	if len(s.alerts(t)) <= alerts {
		t.Fatalf("no alert for block %d", b.N)
	}
}

func TestHold_AChangedRowHoldsThatCaseOnly_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.wantHeld(t)
	s.tamper(t, changeSeal, caseA)
	s.clk.advance(30 * time.Second)
	s.compare(t)
	s.wantHeld(t, caseA)
	h, a := s.holds(t)[0], ofKind(s.alerts(t), auditor.AlertMismatch)
	if len(a) != 1 || h.Alert != a[0].No {
		t.Fatalf("hold %+v, alerts %+v: want one alert, the hold naming it", h, a)
	}
	if d := h.Since.Sub(s.clk.Now()); d < -time.Second || d > time.Second {
		t.Fatalf("hold since %s, want the Auditor's clock %s", h.Since, s.clk.Now())
	}
	// Another case goes on; the held one gets no receipt.
	if err := s.send(t, s.comment(caseB, "other case")); err != nil {
		t.Fatalf("a block of another case = %v", err)
	}
	s.wantStoredWithoutReceipt(t, s.comment(caseA, "held case"))
	// The chain goes on behind the block without a receipt.
	if err := s.send(t, s.comment(caseB, "after it")); err != nil {
		t.Fatalf("a block behind a held one = %v", err)
	}
	s.wantStoredWithoutReceipt(t, s.comment(caseA, "held case again"))
}

func TestHold_AChangedBlockThatIsNotTheNewestHoldsItsCase_FR_ALR_03(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	b := resigned(t, s.c.Blocks[midBlock], func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) })
	s.writeEnvelope(t, b.N, b)
	s.compare(t)
	s.wantHeld(t, caseA)
}

// SDS 7 "Whole ledger": the difference is in a user record or in the newest block.
func TestHold_ADifferenceThatBelongsToNoSingleCaseHoldsTheWholeLedger_FR_ALR_03(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T, s *site){
		"a user record": func(t *testing.T, s *site) {
			s.tamper(t, `UPDATE users SET role = 'lab_manager' WHERE user_id = 'u-an'`)
		},
		"the newest block": func(t *testing.T, s *site) {
			last := s.c.Blocks[len(s.c.Blocks)-1]
			b := resigned(t, last, func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) })
			s.writeEnvelope(t, b.N, b)
		},
		"the newest block removed": func(t *testing.T, s *site) {
			s.tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, len(s.c.Blocks))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			change(t, s)
			s.compare(t)
			if got := s.held(t); !slices.Contains(got, "") {
				t.Fatalf("on hold: %q, want the whole ledger", got)
			}
			s.wantStoredWithoutReceipt(t, s.comment(caseB, "any case"))
		})
	}
}

func TestHold_DifferencesInTwoCasesHoldBothAndNotTheLedger_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.tamper(t, changeSeal, caseA)
	s.tamper(t, `UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, caseB)
	s.compare(t)
	s.wantHeld(t, caseA, caseB)
	if h := s.holds(t); h[0].Alert == 0 || h[1].Alert == 0 {
		t.Fatalf("holds %+v: each needs the number of an alert", h)
	}
}

func TestHold_OneHoldForOneIncident_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	first := s.holds(t)
	s.clk.advance(30 * time.Second)
	s.compare(t)
	s.check(t)
	// A further change of the same case while it is held is the same incident.
	s.tamper(t, `UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, caseA)
	s.compare(t)
	got := s.holds(t)
	if len(first) != 1 || len(got) != 1 || got[0].Alert != first[0].Alert || !got[0].Since.Equal(first[0].Since) {
		t.Fatalf("holds %+v, then %+v: want one hold, unchanged", first, got)
	}
}

// The hold is in the Auditor's database. Putting the main database right, or restarting the Auditor, lifts
// nothing (FR-ALR-03, FR-ALR-04).
func TestHold_LastsAfterTheMainDatabaseIsPutRightAndAfterARestart_FR_ALR_03(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	restore()
	s.clean(t)
	s.check(t)
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool)
	s.a = s.restart(s.svc)
	s.wantHeld(t, caseA)
	s.wantStoredWithoutReceipt(t, s.comment(caseA, "still held"))
}

// FR-AUD-10 and FR-ALR-02: the running Auditor places the hold by itself within the 30 seconds of its cycle.
func TestHold_TheRunningAuditorPlacesItWithin30Seconds_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	until := watch(t, s, s.ro)
	until("the first comparison", func() bool { return s.countRows(t, `checks WHERE kind = 'quick'`) > 0 })
	s.tamper(t, changeSeal, caseA)
	changed := s.clk.Now()
	s.clk.advance(30 * time.Second)
	until("the hold", func() bool { return slices.Equal(s.held(t), []string{caseA}) })
	if d := s.holds(t)[0].Since.Sub(changed); d > 60*time.Second {
		t.Fatalf("the hold came %s after the change, want at most 60 s", d)
	}
}

func TestHold_AComparisonThatCannotReachTheMainServerPlacesNone_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	gone := dbtest.As(t, silentServer(t), "cms_auditor_ro")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := s.aud.Compare(ctx, gone); err == nil {
		t.Fatal("Compare with no main server succeeded")
	}
	s.wantHeld(t)
}

// Who writes hold blocks: the Auditor, after checking signatures (SDS 7, 11). A main server with its own
// certificate cannot have one receipted, whoever signed it, and cannot lift or place a hold with it.
func TestReceive_RefusesHoldBlocksTheAuditorDidNotMake_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	data := map[string]any{"alert_no": ofKind(s.alerts(t), auditor.AlertMismatch)[0].No}
	for name, signed := range map[string]ledger.Signed{
		"hold.placed signed by an officer":            s.c.DSC(audittest.AU, caseB, "hold.placed", data),
		"incident.restored not prepared here":         s.c.DSC(audittest.AU, caseA, "incident.restored", data),
		"hold.released with one signature":            s.c.DSC(audittest.LM, caseA, "hold.released", data),
		"hold.released not prepared here":             s.c.DSC(audittest.AU, caseA, "hold.released", data, audittest.LM),
		"hold.released by the Lab Manager twice":      s.c.DSC(audittest.LM, caseA, "hold.released", data, audittest.LM),
		"hold.released by the Auditor and an officer": s.c.DSC(audittest.AU, caseA, "hold.released", data, audittest.IO),
	} {
		b := s.c.Make(signed)
		if err := s.send(t, b); !errors.Is(err, auditor.ErrRefused) {
			t.Fatalf("%s: Receive = %v, want ErrRefused", name, err)
		}
	}
	s.wantHeld(t, caseA)
}

// The addresses of the holds answer the main server only, as every other address of the Auditor does.
func TestHandler_SystemBlocksAndIncidentsOnlyForTheMainServer_NFR_SEC_02(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ts := httptest.NewServer(e.a.Handler())
	t.Cleanup(ts.Close)
	for method, path := range map[string]string{"GET": "/system-blocks", "POST": "/incidents/1/sign"} {
		if status, _ := do(t, ts.Client(), method, ts.URL+path, nil); status != http.StatusForbidden {
			t.Errorf("%s %s without the main server's certificate = %d, want 403", method, path, status)
		}
	}
	if status, _ := do(t, ts.Client(), "GET", ts.URL+"/incidents", nil); status != http.StatusForbidden {
		t.Errorf("GET /incidents without the main server's certificate = %d, want 403", status)
	}
}
