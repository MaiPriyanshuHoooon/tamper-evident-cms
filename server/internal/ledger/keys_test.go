package ledger_test

// F6.21, ADR-049: which key of the Auditor counts for which record.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestKeys_EachRecordHasTheKeyOfItsNumber_F6_21(t *testing.T) {
	a, b, c := newKey(t), newKey(t), newKey(t)
	at := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	planned := ledger.KeyChange{N: 10, Time: at, Reason: ledger.KeyPlanned, Old: &a.PublicKey, New: &b.PublicKey}
	lost := ledger.KeyChange{N: 30, Time: at.Add(time.Hour), Reason: ledger.KeyLost, From: 20, Waiting: []int64{5, 15},
		Old: &b.PublicKey, New: &c.PublicKey}
	keys, err := ledger.KeysFrom(&a.PublicKey, []ledger.KeyChange{planned, lost}, true)
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int64]*ecdsa.PrivateKey{1: a, 5: c, 9: a, 10: b, 15: c, 19: b, 20: c, 30: c, 1000: c} {
		if !keys.At(n).Equal(&want.PublicKey) {
			t.Errorf("record %d has another key", n)
		}
	}
	if !keys.Last().Equal(&c.PublicKey) {
		t.Error("the newest key is not the last")
	}
}

func TestKeys_ALostKeyIsNotFollowedByOneWhoTrustsOnlyIt_F6_21(t *testing.T) {
	a, b, other := newKey(t), newKey(t), newKey(t)
	for _, reason := range []string{ledger.KeyLost, ledger.KeyStolen} {
		change := []ledger.KeyChange{{N: 10, Reason: reason, From: 8, Old: &a.PublicKey, New: &b.PublicKey}}
		if _, err := ledger.KeysFrom(&a.PublicKey, change, false); !errors.Is(err, ledger.ErrNewKeyNeeded) {
			t.Errorf("%s, from the old key: %v, want ErrNewKeyNeeded", reason, err)
		}
		keys, err := ledger.KeysFrom(&b.PublicKey, change, false)
		if err != nil || !keys.At(1).Equal(&a.PublicKey) || !keys.At(8).Equal(&b.PublicKey) {
			t.Errorf("%s, from the new key: %v", reason, err)
		}
	}
	if _, err := ledger.KeysFrom(&other.PublicKey, []ledger.KeyChange{{N: 10, Reason: ledger.KeyPlanned,
		Old: &a.PublicKey, New: &b.PublicKey}}, true); !errors.Is(err, ledger.ErrUnknownKey) {
		t.Errorf("a key that is in no change: %v", err)
	}
}

func TestKeyChangeData_APlannedChangeNeedsTheOldKeysSignature_F6_21(t *testing.T) {
	a, b, forger := newKey(t), newKey(t), newKey(t)
	for name, signer := range map[string]*ecdsa.PrivateKey{"old": a, "forger": forger, "none": nil} {
		data, message, err := ledger.KeyChangeData(&a.PublicKey, &b.PublicKey, ledger.KeyPlanned, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if signer != nil {
			data["old_sig"] = ledger.SignKeyText(t, signer, message)
		}
		content, err := ledger.Content{Action: ledger.ActionKeyChanged, Actor: "u-au", Role: "auditor", Data: data,
			ID: "000102030405060708090a0b0c0d0e0f", Time: time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		_, err = ledger.ReadKeyContent(content)
		if (err == nil) != (name == "old") {
			t.Errorf("signed by %s: %v", name, err)
		}
	}
}
