package auditor_test

// F6.19: the Auditor starts the full check of one case and sees each result (FR-AUD-04, FR-AUD-05, FR-AUD-09).
//
// THE INTERFACE UNDER TEST
//
//	func (a *Auditor) VerifyCase(ctx, main *sql.DB, by, caseRef string) (Verification, error)   // nil main: not reachable
//	Verification{Case, By, Asked, Finished, Failed, Parts, Differences}
//	VerificationPart{Key, Result, Time, Notes, Done, Total}
//	Keys, in order: records, signatures, checkpoint, tables, files. Results: match, mismatch, not_checked.
//	GET /api/verify -> {"check": Verification or null}; POST /api/verify {"case"} -> 204, the running Watch does it.

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// storeOf gives the Auditor a folder with the files of a released case.
func (s *site) storeOf(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for sha, body := range released {
		if err := os.WriteFile(filepath.Join(dir, sha), []byte(body), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	s.aud.FilesDir = dir
	return dir
}

func (s *site) verify(t *testing.T, ref string) auditor.Verification {
	t.Helper()
	v, err := s.aud.VerifyCase(context.Background(), s.ro, audittest.AU.ID, ref)
	if err != nil {
		t.Fatalf("VerifyCase: %v", err)
	}
	return v
}

// wantParts wants the five parts in order with these results, each with its time.
func wantParts(t *testing.T, v auditor.Verification, results ...string) {
	t.Helper()
	var got, keys []string
	for _, p := range v.Parts {
		keys, got = append(keys, p.Key), append(got, p.Result)
		if p.Time == nil {
			t.Errorf("part %s has no time", p.Key)
		}
	}
	if want := []string{"records", "signatures", "checkpoint", "tables", "files"}; !slices.Equal(keys, want) {
		t.Fatalf("parts %v, want %v", keys, want)
	}
	if !slices.Equal(got, results) {
		t.Errorf("results %v, want %v (%+v)", got, results, v.Parts)
	}
	if v.Finished == nil || v.Failed {
		t.Errorf("finished %v, failed %v", v.Finished, v.Failed)
	}
}

func notesOf(v auditor.Verification, key string) string {
	for _, p := range v.Parts {
		if p.Key == key {
			return strings.Join(p.Notes, " ")
		}
	}
	return ""
}

func TestVerifyCase_AnUnchangedCaseMatchesInEveryPart_F6_19(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.storeOf(t)
	s.check(t) // signs the checkpoint
	v := s.verify(t, caseA)
	wantParts(t, v, "match", "match", "match", "match", "match")
	if len(v.Differences) != 0 || v.Case != caseA || v.By != audittest.AU.ID {
		t.Errorf("%+v", v)
	}
	if f := v.Parts[4]; f.Done != len(released) || f.Total != len(released) {
		t.Errorf("files %d of %d, want %d", f.Done, f.Total, len(released))
	}
	if got := s.alerts(t); len(got) != 0 {
		t.Errorf("alerts %+v", got)
	}
	s.wantHeld(t)
}

func TestVerifyCase_AChangedRowIsNamedAlertedAndHeld_F6_19_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.storeOf(t)
	s.check(t)
	s.tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
	s.tamper(t, `UPDATE cases SET offence = 'other' WHERE case_ref = $1`, caseB) // another case: not part of this check
	v := s.verify(t, caseA)
	wantParts(t, v, "match", "match", "match", "mismatch", "match")
	if len(v.Differences) != 1 || v.Differences[0].Table != "items" || v.Differences[0].Key != "M-1" ||
		v.Differences[0].Field != "seal_no" || v.Differences[0].Found != "S-9999" {
		t.Errorf("differences %+v", v.Differences)
	}
	alerts := s.alerts(t)
	if len(alerts) != 1 || alerts[0].Kind != auditor.AlertMismatch {
		t.Fatalf("alerts %+v", alerts)
	}
	s.wantHeld(t, caseA)
	s.verify(t, caseA) // the same finding raises no second alert
	if got := s.alerts(t); len(got) != 1 {
		t.Errorf("alerts after a second check %+v", got)
	}
}

func TestVerifyCase_AChangedFileIsNamedAlertedAndHeld_F6_19(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	dir := s.storeOf(t)
	s.check(t)
	p := filepath.Join(dir, audittest.PhotoABC)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("abd"), 0o444); err != nil {
		t.Fatal(err)
	}
	v := s.verify(t, caseA)
	wantParts(t, v, "match", "match", "match", "match", "mismatch")
	if len(v.Differences) != 1 || v.Differences[0].Key != audittest.PhotoABC || v.Differences[0].What != "changed" {
		t.Errorf("differences %+v", v.Differences)
	}
	if got := ofKind(s.alerts(t), auditor.AlertFile); len(got) != 1 {
		t.Errorf("file alerts %+v", got)
	}
	s.wantHeld(t, caseA, caseB) // both cases name this file
}

func TestVerifyCase_AChangedBlockOfTheOwnCopyHoldsTheWholeLedger_F6_19(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.storeOf(t)
	s.check(t)
	s.changeOwnCopy(t)
	v := s.verify(t, caseA)
	if v.Parts[0].Result != "mismatch" && v.Parts[2].Result != "mismatch" {
		t.Errorf("the changed copy was not seen: %+v", v.Parts)
	}
	if len(v.Differences) == 0 {
		t.Fatal("no difference")
	}
	if !slices.Contains(s.held(t), "") {
		t.Errorf("on hold %q, want the whole ledger", s.held(t))
	}
}

func TestVerifyCase_ASignatureWithAnotherKeyIsNamed_F6_19(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.storeOf(t)
	s.check(t)
	// The same checks by an Auditor that trusts another root: no signature holds.
	other := auditor.New(s.svc, s.key, s.clk.Now, audittest.NewPKI(t).Pool)
	other.FilesDir = s.aud.FilesDir
	v, err := other.VerifyCase(context.Background(), nil, audittest.AU.ID, caseA)
	if err != nil {
		t.Fatal(err)
	}
	wantParts(t, v, "match", "mismatch", "match", "not_checked", "match")
	if len(v.Differences) == 0 || v.Differences[0].Field != "signature" {
		t.Errorf("differences %+v", v.Differences)
	}
}

func TestVerifyCase_WhatCannotBeReachedIsSaidNotChecked_F6_19(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.aud.FilesDir = filepath.Join(t.TempDir(), "not-mounted")
	// No full check yet: no checkpoint. The main database is closed.
	s.ro.Close()
	v := s.verify(t, caseA)
	wantParts(t, v, "match", "match", "not_checked", "not_checked", "not_checked")
	for key, words := range map[string]string{"checkpoint": "no checkpoint", "tables": "main server", "files": "storage"} {
		if got := notesOf(v, key); !strings.Contains(got, words) {
			t.Errorf("%s: note %q, want %q", key, got, words)
		}
	}
	if len(v.Differences) != 0 {
		t.Errorf("differences %+v", v.Differences)
	}
	s.wantHeld(t)
}

func TestVerifyCase_ErasedFilesAreSaidToBeErased_F6_19_FR_RET_02(t *testing.T) {
	t.Parallel()
	f := twoReleased(t)
	f.c.Push(f.c.DSC(audittest.LM, caseB, "item.kept", keptBoth()))
	f.erase(t, caseA)
	f.erase(t, caseB)
	f.removeAll(t, f.dir)
	f.aud.FilesDir = f.dir
	v, err := f.aud.VerifyCase(context.Background(), nil, audittest.AU.ID, caseA)
	if err != nil {
		t.Fatal(err)
	}
	files := v.Parts[4]
	if files.Result != "match" || !strings.Contains(notesOf(v, "files"), "erased by a valid order") {
		t.Errorf("%+v", files)
	}
	f.wantAlerts(t)
}

func TestVerifyCase_ACaseThatIsNotHeldHereIsRefused_F6_19(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if _, err := s.aud.VerifyCase(context.Background(), s.ro, audittest.AU.ID, "999/2026"); err == nil {
		t.Error("no error for a case that the Auditor does not hold")
	}
}

// The page shows a check as finished when its entry is stored. When it cannot be stored, the page says so.
func TestVerifyCase_ACheckWhoseEntryCannotBeStoredIsNotShownAsGood_F6_19_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.storeOf(t)
	if _, err := s.admin.Exec(`CREATE FUNCTION refuse_entry() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'the entry is refused'; END $$;
		CREATE TRIGGER refuse_entry BEFORE INSERT ON public.audit_log FOR EACH ROW EXECUTE FUNCTION refuse_entry()`); err != nil {
		t.Fatal(err)
	}
	v, err := s.aud.VerifyCase(context.Background(), s.ro, audittest.AU.ID, caseA)
	if err == nil {
		t.Fatal("no error for an entry that was not stored")
	}
	if v.Finished == nil || !v.Failed {
		t.Errorf("finished %v, failed %v: the page shows a finished check without its entry", v.Finished, v.Failed)
	}
}

func TestVerifyPage_OneCheckAtATimeForTheAuditorOnlyAndOnRecord_F6_19_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.storeOf(t)
	p := newPortal(t, s)
	for _, method := range []string{"GET", "POST"} {
		p.want(p.request(nil, method, "/api/verify", nil), http.StatusUnauthorized, method+" without a session", nil)
	}
	v := p.signIn(audittest.AU)
	var got struct {
		Check *auditor.Verification `json:"check"`
	}
	p.get(v, "/api/verify", &got)
	if got.Check != nil {
		t.Fatalf("a check before any: %+v", got.Check)
	}
	start := func(ref string, status int) {
		t.Helper()
		p.want(p.request(v, "POST", "/api/verify", map[string]any{"case": ref}), status, "start "+ref, nil)
	}
	start("999/2026", http.StatusNotFound)
	start("no case", http.StatusNotFound)
	start(caseA, http.StatusNoContent)
	start(caseB, http.StatusConflict)
	p.get(v, "/api/verify", &got)
	if got.Check == nil || got.Check.Case != caseA || got.Check.Finished != nil {
		t.Fatalf("waiting: %+v", got.Check)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.aud.Watch(ctx, s.ro, make(chan time.Time))
	}()
	defer func() {
		cancel()
		<-done
	}()
	for end := time.Now().Add(time.Minute); got.Check.Finished == nil; {
		if time.Now().After(end) {
			t.Fatalf("not finished: %+v", got.Check)
		}
		time.Sleep(50 * time.Millisecond)
		p.get(v, "/api/verify", &got)
	}
	if got.Check.Failed || got.Check.Parts[4].Result != "match" {
		t.Errorf("%+v", got.Check)
	}
	wantEntry := func(action, target string) {
		t.Helper()
		if !slices.ContainsFunc(p.own(v), func(e pageEntry) bool {
			return strings.HasPrefix(e.Action, action) && e.Target == target && e.UserID == audittest.AU.ID
		}) {
			t.Errorf("no entry %q about %s in %+v", action, target, p.own(v))
		}
	}
	wantEntry("POST /api/verify", caseA)
	wantEntry("case.verified", caseA)
	start(caseB, http.StatusNoContent) // the first has finished
}
