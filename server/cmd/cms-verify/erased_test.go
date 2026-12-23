package main

// F11.2 (FR-RET-02, FR-VER-01): the package of an erased case holds no report. It passes, and says that the files
// were erased. Without the signed erasure block the same package fails.

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestVerify_AnErasedCasePassesAndSaysThatItsFilesWereErased_FR_RET_02_FR_VER_01(t *testing.T) {
	s := courttest.New(t)
	s.OrderErasure(t, courttest.CaseA)
	s.OrderErasure(t, courttest.CaseB)
	s.RemoveErased(t)
	x := fixtureOf(t, s)
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "an erased case")
	if !strings.Contains(strings.ToLower(out), "erased") {
		t.Errorf("the check does not say that the files were erased:\n%s", out)
	}
	x.fails(t, "the erasure block taken out", func(f courttest.Files) { delete(f, "blocks/"+x.last) }, "")
}
