package auth_test

// An authority that takes a new key keeps its name. Its two lists are two lists: each is warned about and shown on
// its own (FR-SIG-03).

import (
	"context"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestRevocationLists_TwoKeysOfOneNameAreTwoAuthorities_FR_SIG_03(t *testing.T) {
	ctx := context.Background()
	lists := newLists(t)
	old, renewed := newCA(t, "One Name"), newCA(t, "One Name")
	for _, der := range [][]byte{
		old.crl(t, testNow.Add(-auth.OldAfter-time.Hour), 7),
		renewed.crl(t, testNow.Add(-time.Hour), 1),
	} {
		if _, err := lists.Store(ctx, der); err != nil {
			t.Fatal(err)
		}
	}
	old_, err := lists.OldIssuers(ctx, testNow)
	if err != nil || len(old_) != 1 || old_[0] != "CN=One Name" {
		t.Errorf("old issuers %q, %v; want the one whose newest list is old", old_, err)
	}
	held, err := lists.Latest(ctx)
	if err != nil || len(held) != 2 {
		t.Fatalf("%d lists shown, %v; want one for each key", len(held), err)
	}
	// A newer list of the old key takes its own place only.
	if _, err := lists.Store(ctx, old.crl(t, testNow.Add(-time.Minute), 8)); err != nil {
		t.Fatal(err)
	}
	if old_, err = lists.OldIssuers(ctx, testNow); err != nil || len(old_) != 0 {
		t.Errorf("old issuers %q, %v; want none", old_, err)
	}
	if held, err = lists.Latest(ctx); err != nil || len(held) != 2 {
		t.Errorf("%d lists shown, %v; want 2", len(held), err)
	}
}
