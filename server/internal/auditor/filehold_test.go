package auditor_test

// The open part of F6.11 (FR-ALR-01, FR-AUD-07, SDS 5.4 and 7.1): an evidence file that the nightly check finds
// changed, missing or unreadable holds each case that names it. The release needs that file read again and found
// good. No new interface: CheckFiles places the hold under the number of its file alert.
//
// JUDGEMENT: CheckFiles reads the files of a held case on every run, so that a repaired file is found good on the
// next night and not up to 28 days later.
//
// FR-ALR-04 also asks that the record the two officers sign says what changed: the content of hold.released and
// of incident.restored carries the differences.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// storeSite is the ordinary ledger of two cases in both databases, with a store holding every file they name.
type storeSite struct {
	*site
	files *fileSite
}

// newStoreSite has cases A and B, registered, and the files of case A in the store (case B names the same ones).
func newStoreSite(t *testing.T) storeSite {
	t.Helper()
	s := newUnloadedSite(t)
	s.c.Case(caseA, audittest.Registered)
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	f := &fileSite{env: s.env, clk: s.clk, aud: s.aud, dir: t.TempDir()}
	f.put(t, audittest.PhotoABC, "abc")
	f.put(t, audittest.PhotoABCDBC, textABCDBC)
	f.put(t, audittest.FileSHA, strings.Repeat("a", 1000000))
	return storeSite{s, f}
}

// night lets a day pass and reads the files.
func (s storeSite) night(t *testing.T) map[string]auditor.FileResult {
	t.Helper()
	s.clk.advance(day)
	return s.files.run(t)
}

// onlyHold is the one hold there is.
func (s storeSite) onlyHold(t *testing.T) auditor.Hold {
	t.Helper()
	h := s.holds(t)
	if len(h) != 1 {
		t.Fatalf("holds %+v, want one", h)
	}
	return h[0]
}

// damage makes the stored file of the fingerprint "abc" changed, missing or unreadable.
func (s storeSite) damage(t *testing.T, sha, what string) {
	t.Helper()
	p := filepath.Join(s.files.dir, sha)
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
	switch what {
	case "changed":
		s.files.put(t, sha, "abd")
	case "unreadable": // root reads any mode, so a folder stands in its place
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func (s storeSite) fileAlertNo(t *testing.T) int64 {
	t.Helper()
	a := ofKind(s.alerts(t), auditor.AlertFile)
	if len(a) == 0 {
		t.Fatal("no file alert")
	}
	return a[len(a)-1].No
}

func TestHold_ABadEvidenceFileHoldsItsCase_FR_ALR_01(t *testing.T) {
	t.Parallel()
	for _, what := range []string{"changed", "missing", "unreadable"} {
		t.Run(what, func(t *testing.T) {
			s := newStoreSite(t)
			s.damage(t, audittest.PhotoABC, what)
			s.night(t)
			s.wantHeld(t, caseA)
			h := s.onlyHold(t)
			if h.Alert != s.fileAlertNo(t) {
				t.Errorf("hold %+v is not under the file alert %d", h, s.fileAlertNo(t))
			}
			if d := h.Since.Sub(s.clk.Now()); d < -day || d > 0 {
				t.Errorf("hold since %s, want the Auditor's clock %s", h.Since, s.clk.Now())
			}
			s.wantStoredWithoutReceipt(t, s.comment(caseA, "held by its file"))
			// A further night with the same fault is the same incident.
			s.night(t)
			if got := s.holds(t); len(got) != 1 || got[0].Alert != h.Alert {
				t.Errorf("holds after another night: %+v, want the one hold", got)
			}
		})
	}
}

func TestHold_ABadFileOfTwoCasesHoldsBothUnderOneIncident_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newStoreSite(t)
	s.c.At = s.clk.Now()
	s.c.Case(caseB, audittest.Registered)
	for _, b := range s.c.Blocks[count(t, s.admin, "blocks"):] {
		insertMainBlock(t, s.main, b)
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
	s.damage(t, audittest.PhotoABC, "missing")
	s.night(t)
	s.wantHeld(t, caseA, caseB)
	if h := s.holds(t); h[0].Alert != h[1].Alert {
		t.Errorf("holds %+v: want one incident", h)
	}
}

func TestHold_AStoreThatCannotBeReadHoldsNoCase_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newStoreSite(t)
	s.clk.advance(day)
	if _, err := s.aud.CheckFiles(context.Background(), filepath.Join(t.TempDir(), "not-mounted")); err == nil {
		t.Fatal("no error for a store that is not there")
	}
	s.fileAlertNo(t)
	s.wantHeld(t)
}

// A file that no record names has no case: an alert only.
func TestHold_ABadFileOfNoCaseHoldsNothing_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s := newStoreSite(t)
	s.files.put(t, shaLetterB, "not that text")
	s.night(t)
	s.fileAlertNo(t)
	s.wantHeld(t)
}

func TestRelease_ABadFileMustBeReadAgainAndFoundGood_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newStoreSite(t)
	s.damage(t, audittest.PhotoABC, "changed")
	s.night(t)
	alert := s.onlyHold(t).Alert
	// The records themselves match, and the record of the incident is written.
	s.clean(t)
	s.check(t)
	s.writeRecord(t, alert)
	ctx := context.Background()
	refused := func(when string) {
		t.Helper()
		if _, err := s.aud.Prepare(ctx, alert, "hold.released", audittest.AU.ID); err == nil {
			t.Fatalf("a release was prepared %s", when)
		}
	}
	refused("while the file is changed")
	s.night(t)
	refused("after the changed file was read again")

	s.files.put(t, audittest.PhotoABC, "abc")
	got := s.night(t)
	if got[audittest.PhotoABC].Result != "ok" {
		t.Fatalf("the repaired file of the held case was not read again: %+v", got)
	}
	s.check(t)
	content := s.prepare(t, alert, "hold.released")

	// The file goes bad again between the two signatures.
	s.signed(t, content, audittest.AU)
	s.damage(t, audittest.PhotoABC, "missing")
	s.night(t)
	if err := s.sign(content, audittest.LM); err == nil {
		t.Fatal("the Lab Manager's signature was taken while the file is missing")
	}
	s.files.put(t, audittest.PhotoABC, "abc")
	s.night(t)
	s.check(t)
	s.signed(t, content, audittest.LM)
	s.deliverSystem(t)
	s.wantHeld(t)
}

// A case held for a changed row whose file then goes bad stays held until both are right.
func TestRelease_ARowAndAFileMustBothBeRight_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newStoreSite(t)
	restore := s.backup(t)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	alert := s.holds(t)[0].Alert
	s.damage(t, audittest.PhotoABC, "changed")
	s.night(t)
	s.wantHeld(t, caseA)
	restore()
	s.check(t)
	s.writeRecord(t, alert)
	if _, err := s.aud.Prepare(context.Background(), alert, "hold.released", audittest.AU.ID); err == nil {
		t.Fatal("a release was prepared while the file of the case is changed")
	}
}

// FR-ALR-04: "what changed" is part of what the two officers sign.
func TestPrepare_TheContentSaysWhatChanged_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	for _, action := range []string{"incident.restored", "hold.released"} {
		content := s.prepare(t, alert, action)
		// The field, the value the Auditor's blocks give and the value that was found.
		for _, want := range []string{"seal_no", "S-1001", "S-9999"} {
			if !holdsValue(t, content, want) {
				t.Errorf("%s does not hold %q: %s", action, want, content)
			}
		}
	}
}
