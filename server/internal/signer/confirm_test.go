package signer

// M6 audit A1: the officer is not asked to sign a confirmation that does not show what it confirms (D-46). The
// server's pages always send the name, role and certificate.

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestReadContents_AConfirmationThatShowsNothingIsRefused_M6_A1(t *testing.T) {
	content := func(data map[string]any) []byte {
		id, err := ledger.NewID()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := ledger.Content{Action: "user.confirmed", Actor: "u-lm", Role: "lab_manager", ID: id,
			Time: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Data: data}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	proposal := "0123456789abcdef0123456789abcdef"
	if _, err := readContents([][]byte{content(map[string]any{"proposal": proposal})}); err == nil {
		t.Error("a confirmation that names the proposal alone was taken")
	}
	if _, err := readContents([][]byte{content(map[string]any{"proposal": proposal, "name": "A", "role": "analyst",
		"cert_sha256": "ab", "active": true})}); err != nil {
		t.Errorf("the confirmation that the pages send: %v", err)
	}
}
