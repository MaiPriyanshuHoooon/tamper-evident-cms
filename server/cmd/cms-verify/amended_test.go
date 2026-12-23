package main

// F10.2 (FR-WF-16, FR-VER-01): the package of an amended case passes, and the earlier released report cannot be
// taken out of it.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestVerify_AnAmendedPackageKeepsTheEarlierReport_FR_WF_16_FR_VER_01(t *testing.T) {
	s := courttest.New(t)
	s.Reopen(t, courttest.CaseA)
	s.ReleaseAmended(t, courttest.CaseA)
	x := fixtureOf(t, s)
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "an amended case")
	x.fails(t, "the earlier report taken out", func(f courttest.Files) { delete(f, "files/"+audittest.RepSHA1) },
		audittest.RepSHA1)
}
