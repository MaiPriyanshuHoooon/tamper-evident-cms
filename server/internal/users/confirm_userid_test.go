package users_test

// M2 audit S9: a confirmation names the user ID too, so that the person who confirms sees whose record it is. A
// block from before, without it, stays valid (the other tests of this package use that form).

import (
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestSave_ConfirmationMayNameTheUserIDAndMustNameTheRightOne_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	proposal := e.mustPropose(sa, analyst)
	shown := map[string]any{"proposal": proposal, "user_id": analyst2.ID, "name": analyst.Name, "role": string(analyst.Role),
		"cert_sha256": hexOf(certOf(analyst.Cert))}
	s, _ := mk(t, "user.confirmed", lm, shown)
	if _, err := e.save(s); !errors.Is(err, users.ErrRefused) {
		t.Errorf("another user ID: err %v, want users.ErrRefused", err)
	}
	shown["user_id"] = analyst.ID
	s, _ = mk(t, "user.confirmed", lm, shown)
	if _, err := e.save(s); err != nil {
		t.Fatalf("a confirmation that names the user ID: %v", err)
	}
}
