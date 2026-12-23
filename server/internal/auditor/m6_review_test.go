package auditor_test

// The findings of the code review of M6 (docs/08-reviews/M6-auditor.md). Each test is named after its finding.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// B1: one incident holds two cases. After the first release the page must offer the second case for signature:
// only the signatures of the hold shown count.
func TestM6B1_AnIncidentOfTwoCasesShowsOnlyTheSignaturesOfTheHoldShown_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	s.tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE mark = 'M-1'`)
	s.compare(t)
	s.wantHeld(t, caseA, caseB)
	alert := s.holds(t)[0].Alert
	restore()
	s.clean(t)
	s.check(t)
	s.writeRecord(t, alert)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)

	first := s.release(t, alert)
	released, err := contentOf(first)
	if err != nil {
		t.Fatal(err)
	}
	second := caseB
	if released.Case == caseB {
		second = caseA
	}
	s.wantHeld(t, second)
	got := p.incident(v, alert)
	if got.CaseRef != second || got.Released {
		t.Fatalf("the page shows case %q (released %v), want %q still held", got.CaseRef, got.Released, second)
	}
	if len(got.Signatures) != 0 {
		t.Fatalf("signatures %+v: those of the released case are shown for case %q", got.Signatures, second)
	}
	content := s.prepare(t, alert, "hold.released")
	if code := p.signAs(v, alert, audittest.AU, content); code != 204 {
		t.Fatalf("sign the second case: %d", code)
	}
	if got := p.incident(v, alert); len(got.Signatures) != 1 || got.CaseRef != second {
		t.Fatalf("after the signature: case %q, signatures %+v", got.CaseRef, got.Signatures)
	}
}

// mountPoint is what is left when the storage disk is not mounted: the folder, possibly with what is not a
// stored file.
func mountPoint(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "lost+found"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("mount the storage here"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (s *fileSite) fileAlertReasons(t *testing.T) (reasons []string) {
	t.Helper()
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range ofKind(alerts, auditor.AlertFile) {
		reasons = append(reasons, a.Reason)
	}
	return reasons
}

// B2: an unmounted storage disk leaves an empty folder. That is a store that cannot be read, not the loss of
// every file.
func TestM6B2_AStoreWithNoneOfTheNamedFilesIsNotReadable_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newStoreSite(t)
	dir := mountPoint(t)
	for range 2 {
		s.clk.advance(day)
		res, err := s.aud.CheckFiles(context.Background(), dir)
		if err == nil || len(res.Files) != 0 {
			t.Fatalf("CheckFiles of an empty mount point = %+v, %v: want no file result and an error", res.Files, err)
		}
	}
	if got := s.files.fileAlertReasons(t); len(got) != 1 || got[0] == "" {
		t.Fatalf("file alerts %q, want one that says why", got)
	}
	s.files.wantAlerts(t)
	s.wantHeld(t)
	// The disk is mounted again.
	s.night(t)
	s.wantHeld(t)
}

// B2: the mark that the storage wrote when it was made tells its folder from a mount point, so that the loss of
// the only file, or of every file, still holds.
func TestM6B2_AMarkedStoreThatLostEveryFileStillHolds_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newStoreSite(t)
	s.files.put(t, storage.MarkName, "mark")
	for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA} {
		if err := os.Remove(filepath.Join(s.files.dir, sha)); err != nil {
			t.Fatal(err)
		}
	}
	got := s.night(t)
	if len(got) != 3 || got[audittest.PhotoABC].Result != "missing" {
		t.Fatalf("results %+v, want three missing files", got)
	}
	s.wantHeld(t, caseA)
}

// B2: the second store in the same way. Nothing is held for it, and one alert is enough.
func TestM6B2_AnUnmountedSecondStoreIsOneAlert_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s, _ := newSecondStoreSite(t)
	s.aud.SecondDir = mountPoint(t)
	s.clk.advance(2 * day)
	for range 2 {
		if _, err := s.aud.CheckFiles(context.Background(), s.dir); err == nil {
			t.Fatal("no error for a second store that is not mounted")
		}
		s.clk.advance(day)
	}
	if got := s.fileAlertReasons(t); len(got) != 1 || !strings.Contains(got[0], "second") {
		t.Fatalf("file alerts %q, want one that names the second store", got)
	}
	s.wantSecond(t)
	// A marked second store without the copies: each copy is told of.
	s.aud.SecondDir = t.TempDir()
	putIn(t, s.aud.SecondDir, storage.MarkName, "mark")
	s.run(t)
	s.wantSecond(t, audittest.PhotoABC+" "+caseA+" missing", audittest.PhotoABCDBC+" "+caseA+" missing",
		audittest.FileSHA+" "+caseA+" missing")
}

// B3 (REVIEW.md D-62, Q23): a certificate withdrawn with an earlier date by a list that came after the records
// were received. Nothing can be restored, so nothing is held: an alert names the records, once.
func TestM6B3_ALaterListGivesOneAlertAndNoHold_FR_SIG_02(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	// LM signed blocks of case A and user blocks, which belong to no case.
	s.withdraw(t, audittest.LM, 30*time.Minute, -40*time.Minute)
	s.wantNamed(t, audittest.LM)
	s.wantHeld(t)
	for range 2 {
		s.clk.advance(time.Hour)
		s.wantNamed(t, audittest.LM)
	}
	s.wantHeld(t)
	alerts := ofKind(s.alerts(t), auditor.AlertMismatch)
	if len(alerts) != 1 || len(alerts[0].Differences) != len(signedBy(t, s.c, audittest.LM)) {
		t.Fatalf("alerts %+v, want one that names each block", alerts)
	}
	for _, d := range alerts[0].Differences {
		if d.What != "withdrawn_later" || d.Field != "signature" {
			t.Errorf("difference %+v: want it to say that the signature was withdrawn later", d)
		}
	}
	if err := s.send(t, s.comment(caseA, "work goes on")); err != nil {
		t.Fatalf("a block of case A = %v", err)
	}
}

// B3: the alert that cannot be closed does not stand in the way of the release of another incident of the same
// case.
func TestM6B3_ALaterListDoesNotStopTheReleaseOfAnotherHold_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	restore := s.backup(t)
	s.withdraw(t, audittest.AN2, 30*time.Minute, -40*time.Minute) // AN2 signed blocks of case A
	s.check(t)
	s.wantHeld(t)
	s.tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
	s.compare(t)
	s.wantHeld(t, caseA)
	alert := s.holds(t)[0].Alert
	restore()
	s.clean(t)
	s.check(t)
	s.writeRecord(t, alert)
	s.release(t, alert)
	s.wantHeld(t)
}

// B3 (the scenario of the M8 review): the DSC is withdrawn at 08:40, the list is published at 08:50, the record
// is signed at 09:00 and the list reaches the Auditor later. The Auditor took the signature in good faith and
// nothing can be restored: an alert, no hold.
func TestM6B3_AListPublishedBeforeTheSigningThatArrivesLaterHoldsNothing_FR_SIG_02(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	s.withdraw(t, audittest.AN2, -10*time.Minute, -20*time.Minute)
	s.wantNamed(t, audittest.AN2)
	s.wantHeld(t)
	got := ofKind(s.alerts(t), auditor.AlertMismatch)
	if len(got) != 1 || got[0].Differences[0].What != "withdrawn_later" {
		t.Fatalf("alerts %+v, want one for a later list", got)
	}
}

// B3: a signature that is not good for another reason still holds, also when a later list withdraws the officer.
func TestM6B3_ASignatureBadAtTheTimeStillHolds_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	s.withdraw(t, audittest.AN2, 30*time.Minute, -40*time.Minute)
	// A root that no officer's certificate chains to: no signature was ever good.
	s.aud = auditor.New(s.svc, s.key, s.clk.Now, audittest.NewPKI(t).Pool)
	s.check(t)
	if len(s.held(t)) == 0 {
		t.Fatal("nothing is held for a signature that is not good")
	}
}

// B3: a list that came later keeps every full check from matching. An alert still counts as closed by a full
// check that found nothing else, so that the same fault is told again when it comes back.
func TestM6B3_ALaterListDoesNotSilenceARepeatedFinding_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	ts := audittest.ServeTLS(t, s.aud.Handler(), auditor.ServerTLS(server.TLS, main.FP))
	c := httpEnv{server: server}.client(t, 0, main.TLS)
	report := func() {
		t.Helper()
		if status, _ := do(t, c, "POST", ts.URL+"/checks", []byte(`{"case":"9/2026"}`)); status/100 != 2 {
			t.Fatalf("POST /checks = %d", status)
		}
	}
	s.withdraw(t, audittest.AN2, 30*time.Minute, -40*time.Minute)
	s.check(t)
	report()
	s.clk.advance(time.Hour)
	s.check(t) // nothing but the later list
	report()
	if got := ofKind(s.alerts(t), auditor.AlertCaseCheck); len(got) != 2 {
		t.Fatalf("case check alerts = %d, want 2: the second failure was not told", len(got))
	}
	if got := ofKind(s.alerts(t), auditor.AlertMismatch); len(got) != 1 {
		t.Fatalf("mismatch alerts = %d, want 1", len(got))
	}
}

// B3: a second list that withdraws another officer adds an alert for those records only.
func TestM6B3_ASecondLaterListNamesOnlyTheNewRecords_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := checkedSite(t)
	s.withdraw(t, audittest.AN2, 30*time.Minute, -40*time.Minute)
	s.check(t)
	audittest.StoreList(t, s.admin, s.pki.List(audittest.Time.Add(45*time.Minute),
		s.pki.Revoked(audittest.AN2.Cert, audittest.Time.Add(-40*time.Minute)),
		s.pki.Revoked(audittest.LM.Cert, audittest.Time.Add(-40*time.Minute))))
	s.clk.advance(time.Hour)
	s.check(t)
	alerts := ofKind(s.alerts(t), auditor.AlertMismatch)
	if len(alerts) != 2 {
		t.Fatalf("alerts %+v, want two", alerts)
	}
	named := map[int64]int{}
	for _, a := range alerts {
		for _, d := range a.Differences {
			named[d.Block]++
		}
	}
	for n, times := range named {
		if times != 1 {
			t.Errorf("block %d is named %d times", n, times)
		}
	}
}

// switchOff adds the two user blocks that switch off the officer, and delivers them.
func (s *site) switchOff(t *testing.T, a audittest.Actor, role string) {
	t.Helper()
	s.c.At = s.clk.Now()
	before := len(s.c.Blocks)
	s.c.Confirm(audittest.LM, s.c.Propose(audittest.SA, a, role, false))
	for _, b := range s.c.Blocks[before:] {
		insertMainBlock(t, s.main, b)
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
}

// B4: the first signer is switched off before the second signs. The content is dead: the Lab Manager is told to
// have it prepared again.
func TestM6B4_AReleaseWhoseFirstSignerWasSwitchedOffIsPreparedAgain_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	content := s.prepare(t, alert, "hold.released")
	s.signed(t, content, audittest.AU)
	s.switchOff(t, audittest.AU, "Auditor")
	err := s.sign(content, audittest.LM)
	if !errors.Is(err, auditor.ErrRefused) || !strings.Contains(err.Error(), "no longer active") ||
		!strings.Contains(err.Error(), "prepare it again") {
		t.Fatalf("the Lab Manager's signature = %v, want: the first signer is no longer active, prepare it again", err)
	}
	s.wantHeld(t, caseA)
}

// B4: a release with both signatures whose signer is switched off before the main server saved it is not
// offered to the main server, which would refuse it.
func TestM6B4_ABlockOfASwitchedOffOfficerIsNotOffered_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	s.signed(t, s.prepare(t, alert, "hold.released"), audittest.AU, audittest.LM)
	s.switchOff(t, audittest.AU, "Auditor")
	if s.find(t, "hold.released") != nil {
		t.Fatal("a release signed by a switched-off Auditor is offered")
	}
	if s.find(t, "hold.placed") == nil {
		t.Fatal("hold.placed is no longer offered")
	}
}

// S1 (D-62, which corrects D-54): a refused record that stands in the main database holds the whole ledger as
// soon as the comparison finds it, because the Auditor does not have it.
func TestM6S1_ARefusedRecordOnTheMainServerHoldsTheWholeLedger_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	b := s.c.Push(s.c.Session(audittest.SA, caseA, "comment.added", map[string]any{"text": "by one who may not"}))
	insertMainBlock(t, s.main, b)
	if err := s.send(t, b); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("Receive = %v, want a refusal", err)
	}
	s.wantHeld(t)
	s.compare(t)
	s.wantHeld(t, "")
}
