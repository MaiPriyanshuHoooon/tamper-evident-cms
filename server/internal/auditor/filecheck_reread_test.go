package auditor_test

// The nightly file check (FR-AUD-07, NFR-AVL-02): what it reads again after a fault.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// A file that was put back is confirmed the next night, and when it is lost again that is told again. The same is
// done for the second store.
func TestCheckFiles_AFaultyFileIsReadAgainEveryNight_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	for range 3 { // every file read once, on three nights, so that none is due soon
		s.run(t)
		s.clk.advance(day)
	}
	name := audittest.PhotoABC
	lose := func() {
		t.Helper()
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	nightUntil := func(result string, nights int) {
		t.Helper()
		for range nights {
			f, ok := s.run(t)[name]
			s.clk.advance(day)
			if ok && f.Result == result {
				return
			}
		}
		t.Fatalf("not read as %s within %d nights", result, nights)
	}
	lose()
	nightUntil("missing", 30)
	s.put(t, name, "abc")
	nightUntil("ok", 1)
	lose()
	nightUntil("missing", 30)
	s.wantAlerts(t, name+" "+caseA+" missing", name+" "+caseA+" missing")
}
