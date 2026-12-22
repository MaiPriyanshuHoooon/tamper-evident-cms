package users_test

// D-46: a confirmation may repeat the name, role and certificate fingerprint of the proposal, so that the
// officer who confirms is shown them. All three or none; a difference is refused. (The plain form, with the
// proposal alone, stays valid: the other tests of this package use it.)

import (
	"errors"
	"maps"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestSave_ConfirmationThatDiffersFromTheProposalIsRefused_FR_ADM_04_D_46(t *testing.T) {
	e := newEnv(t)
	e.install()
	proposal := e.mustPropose(sa, analyst)
	shown := map[string]any{"proposal": proposal, "name": analyst.Name, "role": string(analyst.Role),
		"cert_sha256": hexOf(certOf(analyst.Cert))}
	before := blockCount(t, e.super)
	refused := func(name string, data map[string]any) {
		t.Helper()
		s, _ := mk(t, "user.confirmed", lm, data)
		if _, err := e.save(s); !errors.Is(err, users.ErrRefused) {
			t.Errorf("%s: err %v, want users.ErrRefused", name, err)
		}
	}
	for field, other := range map[string]any{"name": "Somebody Else", "role": "team_lead",
		"cert_sha256": hexOf(certOf(analyst2.Cert))} {
		d := maps.Clone(shown)
		d[field] = other
		refused("another "+field, d)
		d = maps.Clone(shown)
		delete(d, field)
		refused("without "+field, d)
		d = maps.Clone(shown)
		d[field] = ""
		refused("empty "+field, d)
	}
	if got := blockCount(t, e.super); got != before {
		t.Fatalf("%d blocks were saved by refused confirmations", got-before)
	}
	s, _ := mk(t, "user.confirmed", lm, shown)
	if _, err := e.save(s); err != nil {
		t.Fatalf("a confirmation that repeats the proposal: %v", err)
	}
	// The same ledger is still read as before.
	history, err := users.Project(allBlocks(t, e.super))
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	found := false
	for _, u := range history {
		found = found || (u.UserID == analyst.ID && u.Active && u.Name == analyst.Name)
	}
	if !found {
		t.Errorf("projected users %+v", history)
	}
}
