package api_test

// M2 review C5 (FR-ADM-04): the officer is told of a change to his or her account, at the next sign-in.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type accountChange struct {
	At          string `json:"account_changed_at"`
	Role        string `json:"account_changed_role"`
	Active      string `json:"account_changed_active"`
	ProposedBy  string `json:"account_changed_proposed_by"`
	ConfirmedBy string `json:"account_changed_confirmed_by"`
}

// told reads /api/me of who: nil when it says nothing of a change.
func (w *world) told(who string) *accountChange {
	w.t.Helper()
	var me accountChange
	w.get(who, "/api/me", "me", &me)
	if me.At == "" {
		return nil
	}
	return &me
}

// signInAgain ends the officer's session in the tests and returns what the new sitting is told.
func (w *world) signInAgain(who string) *accountChange {
	w.t.Helper()
	w.advance(time.Minute)
	delete(w.logins, who)
	return w.told(who)
}

func TestMe_TellsTheOfficerOfAChangeAtTheNextSignIn_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	w.signInAgain(uIO2)
	if c := w.signInAgain(uIO2); c != nil {
		t.Fatalf("told of nothing new: %+v", c)
	}
	w.advance(time.Hour)
	w.changeUser(uIO2, auth.Analyst, true)
	changed := w.now.UTC().Format("2006-01-02T15:04:05Z")
	want := accountChange{At: changed, Role: "analyst", Active: "true",
		ProposedBy: w.officers[uSA].name, ConfirmedBy: w.officers[uLM].name}
	got := w.signInAgain(uIO2)
	if got == nil || *got != want {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	// The same sitting goes on being told; the next one is not.
	if w.told(uIO2) == nil {
		t.Fatal("not told when the page is loaded again")
	}
	if c := w.signInAgain(uIO2); c != nil {
		t.Fatalf("told again: %+v", c)
	}
}
