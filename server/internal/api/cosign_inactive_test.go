package api_test

// F5.9: a further signer who was signed in before the account was closed cannot complete the action, and nothing
// is saved.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestCosign_ASignerSignedInBeforeTheAccountWasClosedCannotComplete_FR_WF_09(t *testing.T) {
	for _, c := range []struct {
		name  string
		which int // index in cosignCases
		id    string
		role  auth.Role
	}{
		{"the named Lab Manager", 1, uLM, auth.LabManager},
		{"the new IO", 0, uIO2, auth.IO},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			cc := cosignCases()[c.which]
			p := w.start(cc.signers[0], cc.action, caseA, cc.setup(w))
			w.as(c.id)
			w.changeUser(c.id, c.role, false)
			n := w.blocks()
			w.refusedNoBlock(w.commit(c.id, w.sig(c.id, p)), n, "the last signature")
		})
	}
}
