package auditor_test

// M2 review C5 (FR-ADM-04): the Auditor is told of every change to a user, on the notices page.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestNotices_ListTheChangesOfUsers_FR_ADM_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	before := len(s.c.Blocks)
	s.c.AddUser(audittest.Actor{ID: "u-bose", Role: auth.Analyst, Cert: 90})
	for _, b := range s.c.Blocks[before:] {
		if err := s.send(t, b); err != nil {
			t.Fatal(err)
		}
	}
	p := newPortal(t, s)
	var got map[string]any
	p.get(p.signIn(audittest.AU), "/api/notices", &got)
	changes, _ := got["user_changes"].([]any)
	if len(changes) == 0 {
		t.Fatalf("no user change is listed: %v", got)
	}
	newest := changes[0].(map[string]any)
	for field, want := range map[string]any{"block": float64(len(s.c.Blocks)), "user_id": "u-bose", "name": "u-bose", "role": "analyst",
		"active": true, "proposed_by": audittest.SA.ID, "confirmed_by": audittest.LM.ID} {
		if newest[field] != want {
			t.Errorf("%s is %v, want %v", field, newest[field], want)
		}
	}
}
