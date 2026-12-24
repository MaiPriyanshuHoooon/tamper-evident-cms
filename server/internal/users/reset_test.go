package users_test

// F2.9: a forgotten password or a lost authenticator is replaced in two steps by two persons (FR-ADM-04,
// FR-AUTH-01). The reset is a field of user.proposed: "reset" is password, authenticator or both, with "reason".
// The record in it is the one in force; a confirmation that shows the proposal shows the two fields too.

import (
	"errors"
	"maps"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func resetData(r rec, what, reason string) map[string]any {
	d := r.data()
	d["reset"], d["reason"] = what, reason
	return d
}

func (e env) proposeData(a actor, data map[string]any) (string, error) {
	e.t.Helper()
	s, id := mk(e.t, "user.proposed", a, data)
	_, err := e.save(s)
	return id, err
}

func (e env) refused(what string, a actor, data map[string]any) {
	e.t.Helper()
	before := blockCount(e.t, e.app)
	if _, err := e.proposeData(a, data); !errors.Is(err, users.ErrRefused) && !errors.Is(err, auth.ErrSigner) {
		e.t.Errorf("%s: %v, want a refusal", what, err)
	}
	if blockCount(e.t, e.app) != before {
		e.t.Errorf("%s: a block was saved", what)
	}
}

func (e env) mustReset(p, c actor, r rec, what string) ledger.Block {
	e.t.Helper()
	id, err := e.proposeData(p, resetData(r, what, "Forgotten"))
	if err != nil {
		e.t.Fatalf("propose a reset of %s: %v", r.ID, err)
	}
	return e.mustConfirm(c, id)
}

var (
	saRec = rec{"u-sa", "Super Admin", auth.SuperAdmin, 1, true}
	lmRec = rec{"u-lm", "Lab Manager", auth.LabManager, 2, true}
	auRec = rec{"u-au", "Auditor", auth.Auditor, 3, true}
)

func TestReset_ProposedByOneAndConfirmedByAnother_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	for _, what := range []string{"password", "authenticator", "both"} {
		b := e.mustReset(sa, lm, analyst, what)
		r, _ := find(snapshot(t, e.app), analyst.ID)
		if r.Name != analyst.Name || r.Role != string(analyst.Role) || !r.Active || r.LastBlock != b.N {
			t.Errorf("after a reset of %s: %+v", what, r)
		}
	}
	// The same pairs as for other changes of the account.
	e.mustReset(sa, au, lmRec, "both")
	e.mustReset(lm, au, saRec, "password")
	e.mustReset(sa, lm, auRec, "authenticator")
}

func TestReset_OnlyTheRightTwoPersons_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	for name, c := range map[string]struct {
		by   actor
		data map[string]any
	}{
		"Lab Manager proposes for an analyst":      {lm, resetData(analyst, "password", "x")},
		"Auditor proposes":                         {au, resetData(analyst, "password", "x")},
		"the analyst proposes":                     {actor{analyst.ID, analyst.Role, analyst.Cert}, resetData(analyst, "password", "x")},
		"Super Admin proposes the own reset":       {sa, resetData(saRec, "password", "x")},
		"Lab Manager proposes the own reset":       {lm, resetData(lmRec, "password", "x")},
		"the Auditor proposes the Super Admin's":   {au, resetData(saRec, "password", "x")},
		"a new user":                               {sa, resetData(analyst2, "password", "x")},
		"a reset with a new role":                  {sa, resetData(rec{analyst.ID, analyst.Name, auth.TeamLead, analyst.Cert, true}, "password", "x")},
		"a reset with a new name":                  {sa, resetData(rec{analyst.ID, "Another", analyst.Role, analyst.Cert, true}, "password", "x")},
		"a reset with a new certificate":           {sa, resetData(rec{analyst.ID, analyst.Name, analyst.Role, 11, true}, "password", "x")},
		"a reset that closes the account":          {sa, resetData(rec{analyst.ID, analyst.Name, analyst.Role, analyst.Cert, false}, "password", "x")},
		"a reset of nothing":                       {sa, resetData(analyst, "pin", "x")},
		"a reset without a reason":                 {sa, without(resetData(analyst, "password", "x"), "reason")},
		"a reason without a reset":                 {sa, without(resetData(analyst, "password", "x"), "reset")},
		"an empty reason":                          {sa, resetData(analyst, "password", "")},
		"a reason that cannot be read on a screen": {sa, resetData(analyst, "password", "a\u202eb")},
	} {
		e.refused(name, c.by, c.data)
	}

	// The second step: not the proposer, not the person concerned, not another role.
	p, err := e.proposeData(sa, resetData(lmRec, "password", "Forgotten"))
	if err != nil {
		t.Fatal(err)
	}
	for name, by := range map[string]actor{"the proposer": sa, "the Lab Manager concerned": lm} {
		if _, err := e.confirm(by, p); !errors.Is(err, users.ErrRefused) {
			t.Errorf("%s confirms: %v", name, err)
		}
	}
	p, err = e.proposeData(sa, resetData(analyst, "password", "Forgotten"))
	if err != nil {
		t.Fatal(err)
	}
	for name, by := range map[string]actor{"the proposer": sa, "the Auditor": au} {
		if _, err := e.confirm(by, p); !errors.Is(err, users.ErrRefused) {
			t.Errorf("%s confirms an analyst's reset: %v", name, err)
		}
	}
}

func without(m map[string]any, key string) map[string]any {
	m = maps.Clone(m)
	delete(m, key)
	return m
}

func TestReset_ADeactivatedUserIsRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	p, err := e.proposeData(sa, resetData(analyst, "both", "Lost phone"))
	if err != nil {
		t.Fatal(err)
	}
	off := analyst
	off.Active = false
	e.change(sa, lm, off)
	e.refused("reset of a closed account", sa, resetData(off, "both", "x"))
	if _, err := e.confirm(lm, p); !errors.Is(err, users.ErrRefused) {
		t.Errorf("a reset proposed before the account was closed: %v", err)
	}
}

func TestReset_NotDuringInstallation_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.refused("installation", sa, resetData(saRec, "password", "x"))
}

func TestReset_ConfirmedOnceAndTwoOpenProposals_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	one, err := e.proposeData(sa, resetData(analyst, "password", "Forgotten"))
	if err != nil {
		t.Fatal(err)
	}
	two, err := e.proposeData(sa, resetData(analyst, "authenticator", "Lost phone"))
	if err != nil {
		t.Fatal(err)
	}
	e.mustConfirm(lm, one)
	for name, p := range map[string]string{"again": one, "the other open one": two} {
		if _, err := e.confirm(lm, p); !errors.Is(err, users.ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReset_TheConfirmationShowsWhatIsReset_D_46(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	p, err := e.proposeData(sa, resetData(analyst, "password", "Forgotten"))
	if err != nil {
		t.Fatal(err)
	}
	shown := func(what, reason string) map[string]any {
		d := resetData(analyst, what, reason)
		delete(d, "user_id")
		d["proposal"] = p
		return d
	}
	for name, data := range map[string]map[string]any{
		"another factor": shown("both", "Forgotten"),
		"another reason": shown("password", "Other"),
		"nothing of it":  without(without(shown("password", "Forgotten"), "reset"), "reason"),
	} {
		s, _ := mk(t, "user.confirmed", lm, data)
		if _, err := e.save(s); !errors.Is(err, users.ErrRefused) {
			t.Errorf("shows %s: %v", name, err)
		}
	}
	s, _ := mk(t, "user.confirmed", lm, shown("password", "Forgotten"))
	if _, err := e.save(s); err != nil {
		t.Fatal(err)
	}
}

// A lost DSC is another case (change of certificate). Both together are two changes, in either order.
func TestReset_WithALostDSCTheTwoChangesFollowEachOther_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	renewed := analyst
	renewed.Cert = 11
	e.change(sa, lm, renewed)
	e.mustReset(sa, lm, renewed, "both")
	again := analyst
	again.Cert = 12
	e.change(sa, lm, again)
}

func TestReset_TheLedgerStaysReadableAndRebuildable_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	e.mustReset(sa, lm, analyst, "both")
	before := snapshot(t, e.app)
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, e.app)
	if len(after) != len(before) {
		t.Fatalf("rebuilt %d rows, want %d", len(after), len(before))
	}
	for i := range after {
		a, b := after[i], before[i]
		if a.UserID != b.UserID || a.LastBlock != b.LastBlock || a.Role != b.Role || a.Active != b.Active {
			t.Errorf("rebuilt %+v, want %+v", a, b)
		}
	}
	changes, err := users.Changes(allBlocks(t, e.app))
	if err != nil {
		t.Fatal(err)
	}
	last := changes[len(changes)-1]
	if last.UserID != analyst.ID || last.Reset != "both" || last.Reason != "Forgotten" || last.ProposedBy != sa.ID || last.ConfirmedBy != lm.ID {
		t.Errorf("the change told is %+v", last)
	}
	if first := changes[0]; first.Reset != "" || first.Reason != "" {
		t.Errorf("an old change is told as %+v", first)
	}
}

// A hold of the whole ledger lets only a new certificate of the Lab Manager or the Auditor through.
func TestReset_IsNoReplacementOfACertificate_SDS_3_6(t *testing.T) {
	e := newEnv(t)
	e.install()
	for _, r := range []rec{lmRec, auRec} {
		s, _ := mk(t, "user.proposed", sa, resetData(r, "both", "Forgotten"))
		ok, err := users.ReplacesOversightCert(allBlocks(t, e.app), s.Content)
		if ok || err != nil {
			t.Errorf("a reset of %s during a hold: %v %v", r.ID, ok, err)
		}
	}
}
