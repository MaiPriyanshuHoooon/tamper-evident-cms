package users_test

// Second security audit of M4 (docs/08-reviews/M4-workflow.md T1, T2, T11; D-43): the user blocks.
//
//	A user block has the same time rule as every other action: signed at most 11 minutes before and at most
//	60 seconds after the saving. SDS 12 makes no exception for the installation blocks, which are each signed
//	and saved one by one.

import (
	"crypto/sha256"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

var skewed = map[string]time.Duration{
	"a month before":              -30 * 24 * time.Hour,
	"11 minutes and a second ago": -11*time.Minute - time.Second,
	"61 seconds ahead":            61 * time.Second,
	"a day ahead":                 24 * time.Hour,
}

// at signs a user block whose signed time is d from the saving (t0).
func at(t *testing.T, action string, a actor, data map[string]any, d time.Duration) (ledger.Signed, string) {
	t.Helper()
	return mkContent(t, a, ledger.Content{Action: action, Actor: a.ID, Data: data, Role: string(a.Role), Time: t0.Add(d)})
}

// timeRefused saves s and expects a refusal for its signed time, with nothing saved.
func (e env) timeRefused(t *testing.T, s ledger.Signed) {
	t.Helper()
	blocks, before := blockCount(t, e.app), snapshot(t, e.app)
	_, err := e.save(s)
	if !errors.Is(err, users.ErrRefused) || !errors.Is(err, ledger.ErrClockSkew) {
		t.Errorf("err = %v, want users.ErrRefused and ledger.ErrClockSkew", err)
	}
	if blockCount(t, e.app) != blocks || !reflect.DeepEqual(snapshot(t, e.app), before) {
		t.Error("a refused block must save nothing")
	}
}

func TestSave_ProposalAndConfirmationSignedAtTheWrongTimeAreRefused_FR_ADM_04(t *testing.T) {
	for name, d := range skewed {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.install()
			s, _ := at(t, "user.proposed", sa, analyst.data(), d)
			e.timeRefused(t, s)
			p := e.mustPropose(sa, analyst)
			s, _ = at(t, "user.confirmed", lm, confirmData(p), d)
			e.timeRefused(t, s)
			e.mustConfirm(lm, p)
		})
	}
}

func TestSave_InstallationBlocksFollowTheTimeRule_FR_ADM_04(t *testing.T) {
	for name, d := range skewed {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			s, _ := at(t, "user.proposed", sa, selfRec(sa, "Super Admin").data(), d)
			e.timeRefused(t, s)
		})
	}
}

func TestSave_SignedTimeAtTheLimitsPasses_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	for d, r := range map[time.Duration]rec{-11 * time.Minute: analyst, 60 * time.Second: analyst2} {
		s, id := at(t, "user.proposed", sa, r.data(), d)
		if _, err := e.save(s); err != nil {
			t.Fatalf("proposal signed %v from saving: %v", d, err)
		}
		s, _ = at(t, "user.confirmed", lm, confirmData(id), d)
		if _, err := e.save(s); err != nil {
			t.Fatalf("confirmation signed %v from saving: %v", d, err)
		}
	}
	want := snapshot(t, e.app)
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); err != nil || !reflect.DeepEqual(snapshot(t, e.app), want) {
		t.Fatalf("rebuild: %v", err)
	}
}

// Only the Auditor keeps a block that names a list it does not hold (marked late).
func TestSave_ARevocationListNotStoredIsRefused_FR_SIG_01(t *testing.T) {
	e := newEnv(t)
	e.install()
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	h := sha256.Sum256([]byte("a newer list that was never stored"))
	s.Signatures[0].CRLs = []string{hexOf(h)}
	blocks := blockCount(t, e.app)
	if _, err := e.save(s); !errors.Is(err, users.ErrRefused) || blockCount(t, e.app) != blocks {
		t.Fatalf("err = %v, want users.ErrRefused and no block", err)
	}
}
