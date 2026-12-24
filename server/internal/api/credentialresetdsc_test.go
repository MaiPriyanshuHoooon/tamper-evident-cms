package api_test

// A lost DSC and a forgotten password together are two changes: the new certificate, and the reset (F2.9,
// FR-ADM-04). Afterwards the officer sets up with the new token, and the old one is of no use.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestCredentialReset_ALostDSCAndALostPasswordNeedBothChanges_FR_ADM_04(t *testing.T) {
	t.Parallel()
	for _, resetFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "certificate first", true: "reset first"}[resetFirst], func(t *testing.T) {
			t.Parallel()
			e := newResetEnv(t)
			renewed := e.ca.officer(t, e.an.id, e.an.name, auth.Analyst)
			if resetFirst {
				e.reset(e.an, e.sa, e.lm, "both")
				e.changeUser(renewed, true)
			} else {
				e.changeUser(renewed, true)
				e.reset(renewed, e.sa, e.lm, "both")
			}
			e.refusedResetSetup("the lost token", e.an, e.an, setupOtherPw, "")
			e.newKey(renewed, e.setUpWith(renewed, renewed, setupOtherPw, ""))
			e.wantSignIn("with the new password and the new token", renewed, setupOtherPw, true)
			e.wantSignIn("with the lost token", e.an, setupOtherPw, false)
		})
	}
}
