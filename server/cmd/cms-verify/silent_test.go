package main

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

// A comment carries no DSC signature, and the package holds user blocks of signers only. A comment by an officer
// who signed nothing in the case is no fault of the package.
func TestVerify_ACommentByAnOfficerWhoSignedNothingPasses_FR_VER_01(t *testing.T) {
	silent := audittest.TL
	silent.ID, silent.Cert = "u-tl-silent", 77
	x := fixtureOf(t, courttest.New(t, func(c *audittest.Chain) {
		c.AddUser(silent)
		c.Push(c.Session(silent, courttest.CaseA, "comment.added", map[string]any{"text": "seen"}))
	}))
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "a comment by an officer who signed nothing")
}
