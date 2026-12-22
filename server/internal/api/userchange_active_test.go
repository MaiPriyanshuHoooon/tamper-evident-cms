package api_test

// D-49: the signed confirmation of a user change always says whether the account is open or being closed.

import (
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestUserChange_TheConfirmationOfAClosingSaysSoAndNothingElseIsAccepted_D_49(t *testing.T) {
	w := newWorld(t)
	p := w.prepareUser(uSA, propose(uAN2, "Analyst Das", w.officers[uAN2].role, nil, false))
	w.userSaved(uSA, p)
	c := w.prepareUser(uLM, confirm(p.ID))
	d := dataOf(t, c.Content)
	if active, ok := d["active"]; !ok || active != false {
		t.Fatalf("content %s: want active false", c.Content)
	}
	d["active"] = true
	n := w.blocks()
	s := w.signed("", "user.confirmed", d, uLM)
	if _, err := users.Save(w.ctx, w.app, s, w.now, w.roots, w.lists); !errors.Is(err, users.ErrRefused) {
		t.Errorf("a confirmation that shows the account open: err %v, want users.ErrRefused", err)
	}
	if w.blocks() != n {
		t.Error("a block was saved")
	}
	w.userSaved(uLM, c)
}
