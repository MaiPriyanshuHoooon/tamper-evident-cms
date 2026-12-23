package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// A delta list (RFC 5280, 5.2.4) names only what changed since a full list. Taken as the newest list, it would
// make every DSC that the full list withdraws good again.
func TestRevocationLists_APartialListIsRefusedEverywhere_FR_SIG_03(t *testing.T) {
	ctx := context.Background()
	lists, ca := newLists(t), newCA(t, "Test CA")
	base, err := asn1.Marshal(big.NewInt(1))
	if err != nil {
		t.Fatal(err)
	}
	delta, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(2),
		ThisUpdate: testNow.Add(-time.Hour), NextUpdate: testNow.Add(24 * time.Hour),
		ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 27}, Critical: true, Value: base}},
	}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lists.Store(ctx, delta); err == nil {
		t.Error("stored from a folder")
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	if _, err := auth.JudgeList(ctx, lists, delta, ca.cert.Raw, roots, testNow); err == nil {
		t.Error("accepted for import")
	}
	if _, err := auth.ListsFrom(delta); err == nil {
		t.Error("taken by the offline verifier")
	}
	full := ca.crl(t, testNow.Add(-time.Hour), 2)
	if _, err := auth.JudgeList(ctx, lists, full, ca.cert.Raw, roots, testNow); err != nil {
		t.Errorf("a full list: %v", err)
	}
}
