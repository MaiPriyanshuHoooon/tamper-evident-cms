package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// A saved block names the list of its officer's authority and none of the root. A list of the root loaded later,
// dated before the saving, locks nothing on the main server; a new signature is refused by it (REVIEW.md D-62).
func TestForSavedBlocks_AnAuthorityCancelledByAListLoadedLater_FR_SIG_02(t *testing.T) {
	ctx := context.Background()
	lists := newLists(t)
	root := newCA(t, "Test Root")
	ca := under(t, root, "Test Issuing CA")
	o := ca.issue(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour))
	h, err := lists.Store(ctx, ca.crl(t, testNow.Add(-2*time.Hour), 1))
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("block content bytes")
	s := ledger.Signature{By: "officer-1",
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(ca.cert.Raw),
			base64.StdEncoding.EncodeToString(root.cert.Raw)},
		CRLs: []string{hex.EncodeToString(h[:])},
		Sig:  base64.StdEncoding.EncodeToString(o.sign(t, msg))}
	if _, err := lists.Store(ctx, root.crl(t, testNow.Add(-time.Hour), 1,
		x509.RevocationListEntry{SerialNumber: ca.cert.SerialNumber, RevocationTime: testNow.Add(-90 * time.Minute)})); err != nil {
		t.Fatal(err)
	}
	if err := auth.CheckSignature(ctx, lists.ForSavedBlocks(), s, msg, root.pool(), fp(o.cert), testNow); err != nil {
		t.Errorf("saved block: %v", err)
	}
	if err := auth.CheckSignature(ctx, lists, s, msg, root.pool(), fp(o.cert), testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Errorf("new signature: %v, want ErrRevoked", err)
	}
}

// A list loaded later that had already run out when the block was saved says nothing about the list then used.
func TestForSavedBlocks_AnEndedListLoadedLater_FR_SIG_02(t *testing.T) {
	ctx := context.Background()
	lists := newLists(t)
	ca := newCA(t, "Test Root")
	o := ca.issue(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour))
	h, err := lists.Store(ctx, ca.crl(t, testNow.Add(-2*time.Hour), 1))
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("block content bytes")
	s := ledger.Signature{By: "officer-1",
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(ca.cert.Raw)},
		CRLs:  []string{hex.EncodeToString(h[:])},
		Sig:   base64.StdEncoding.EncodeToString(o.sign(t, msg))}
	ended, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(2),
		ThisUpdate: testNow.Add(-time.Hour), NextUpdate: testNow.Add(-30 * time.Minute)}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lists.Store(ctx, ended); err != nil {
		t.Fatal(err)
	}
	if err := auth.CheckSignature(ctx, lists.ForSavedBlocks(), s, msg, ca.pool(), fp(o.cert), testNow); err != nil {
		t.Errorf("saved block: %v", err)
	}
	if err := auth.CheckSignature(ctx, lists, s, msg, ca.pool(), fp(o.cert), testNow); !errors.Is(err, auth.ErrNoCurrentList) {
		t.Errorf("new signature: %v, want ErrNoCurrentList", err)
	}
}
