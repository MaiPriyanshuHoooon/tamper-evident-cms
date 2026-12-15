package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// crl makes a revocation list signed by this CA. number orders lists; revoked
// lists the serials withdrawn and the time each was withdrawn.
func (ca testCA) crl(t *testing.T, thisUpdate time.Time, number int64, revoked ...x509.RevocationListEntry) []byte {
	t.Helper()
	tpl := &x509.RevocationList{
		Number:                    big.NewInt(number),
		ThisUpdate:                thisUpdate,
		NextUpdate:                thisUpdate.Add(7 * 24 * time.Hour),
		RevokedCertificateEntries: revoked,
	}
	der, err := x509.CreateRevocationList(rand.Reader, tpl, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func revokedAt(o officer, at time.Time) x509.RevocationListEntry {
	return x509.RevocationListEntry{SerialNumber: o.cert.SerialNumber, RevocationTime: at}
}

func newLists(t *testing.T) *auth.RevocationLists {
	t.Helper()
	_, conn := dbtest.New(t)
	if err := db.Migrate(context.Background(), conn, db.Migrations); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return &auth.RevocationLists{DB: conn}
}

func TestRevocationLists_StoreKeepsListAndReturnsItsSHA256_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ca := newCA(t, "Test CA")
	der := ca.crl(t, testNow.Add(-time.Hour), 1)
	want := sha256.Sum256(der) // independent: SHA-256 of the DER bytes as stored
	got, err := lists.Store(context.Background(), der)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("hash = %x, want %x", got, want)
	}
	crl, err := lists.Get(context.Background(), got)
	if err != nil {
		t.Fatal(err)
	}
	if string(crl.Raw) != string(der) {
		t.Fatal("stored list differs from the one given")
	}
}

func TestRevocationLists_StoreRecordsAlgIssuerAndIssuedOnUTC_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	conn := lists.DB
	ca := newCA(t, "Test CA")
	issued := testNow.Add(-time.Hour).In(time.FixedZone("IST", 19800))
	der := ca.crl(t, issued, 1)
	h, err := lists.Store(context.Background(), der)
	if err != nil {
		t.Fatal(err)
	}
	var alg, issuer string
	var on time.Time
	var body []byte
	err = conn.QueryRow(`SELECT alg, issuer, issued_on, body FROM revocation_lists WHERE sha256 = $1`, h[:]).Scan(&alg, &issuer, &on, &body)
	if err != nil {
		t.Fatal(err)
	}
	if alg != "SHA-256" {
		t.Errorf("alg = %q", alg)
	}
	if issuer != ca.cert.Subject.String() {
		t.Errorf("issuer = %q, want %q", issuer, ca.cert.Subject.String())
	}
	if !on.Equal(testNow.Add(-time.Hour)) {
		t.Errorf("issued_on = %v, want %v", on, testNow.Add(-time.Hour))
	}
	if string(body) != string(der) {
		t.Error("body is not the list as given")
	}
}

func TestRevocationLists_StoreSameListTwiceIsNotAnError_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ca := newCA(t, "Test CA")
	der := ca.crl(t, testNow.Add(-time.Hour), 1)
	h1, err := lists.Store(context.Background(), der)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := lists.Store(context.Background(), der)
	if err != nil {
		t.Fatalf("second store: %v", err)
	}
	if h1 != h2 {
		t.Fatal("same list gave two hashes")
	}
}

func TestRevocationLists_StoreRefusesBytesThatAreNotAList_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ca := newCA(t, "Test CA")
	for name, b := range map[string][]byte{
		"nil":         nil,
		"garbage":     []byte("not a revocation list"),
		"certificate": ca.cert.Raw,
	} {
		if _, err := lists.Store(context.Background(), b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRevocationLists_NewestReturnsLatestIssuedOn_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ctx := context.Background()
	ca := newCA(t, "Test CA")
	older := ca.crl(t, testNow.Add(-48*time.Hour), 1)
	newer := ca.crl(t, testNow.Add(-2*time.Hour), 2)
	// store the newest first so that insertion order cannot decide the answer
	hNew, _ := lists.Store(ctx, newer)
	if _, err := lists.Store(ctx, older); err != nil {
		t.Fatal(err)
	}
	h, crl, err := lists.Newest(ctx, ca.cert)
	if err != nil {
		t.Fatal(err)
	}
	if h != hNew {
		t.Fatalf("newest hash = %x, want %x", h, hNew)
	}
	if crl.Number.Int64() != 2 {
		t.Fatalf("newest list number = %v, want 2", crl.Number)
	}
}

func TestRevocationLists_NewestIsPerIssuer_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ctx := context.Background()
	a, b := newCA(t, "CA A"), newCA(t, "CA B")
	hA, _ := lists.Store(ctx, a.crl(t, testNow.Add(-48*time.Hour), 1))
	if _, err := lists.Store(ctx, b.crl(t, testNow.Add(-time.Hour), 1)); err != nil {
		t.Fatal(err)
	}
	h, _, err := lists.Newest(ctx, a.cert)
	if err != nil {
		t.Fatal(err)
	}
	if h != hA {
		t.Fatal("returned another issuer's list")
	}
}

func TestRevocationLists_NewestNeverReturnsListNotSignedByIssuer_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ctx := context.Background()
	ca := newCA(t, "Test CA")
	rogue := newCA(t, "Test CA") // same name, different key
	hGood, _ := lists.Store(ctx, ca.crl(t, testNow.Add(-48*time.Hour), 1))
	// newer, same issuer name, signed by the wrong key
	if _, err := lists.Store(ctx, rogue.crl(t, testNow.Add(-time.Hour), 2)); err != nil {
		t.Fatal(err)
	}
	h, _, err := lists.Newest(ctx, ca.cert)
	if err != nil {
		t.Fatal(err)
	}
	if h != hGood {
		t.Fatal("a list not signed by the issuer was returned as newest")
	}
}

func TestRevocationLists_NewestWithOnlyForgedListIsNoList_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ctx := context.Background()
	ca := newCA(t, "Test CA")
	rogue := newCA(t, "Test CA")
	if _, err := lists.Store(ctx, rogue.crl(t, testNow.Add(-time.Hour), 1)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lists.Newest(ctx, ca.cert); !errors.Is(err, auth.ErrNoRevocationList) {
		t.Fatalf("err = %v, want ErrNoRevocationList", err)
	}
}

func TestRevocationLists_NewestWithNoListIsErrNoRevocationList_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	ca := newCA(t, "Test CA")
	if _, _, err := lists.Newest(context.Background(), ca.cert); !errors.Is(err, auth.ErrNoRevocationList) {
		t.Fatalf("err = %v, want ErrNoRevocationList", err)
	}
}

func TestRevocationLists_GetUnknownHashFails_FR_SIG_01(t *testing.T) {
	lists := newLists(t)
	if _, err := lists.Get(context.Background(), sha256.Sum256([]byte("nothing"))); err == nil {
		t.Fatal("unknown hash returned a list")
	}
}

func TestRevocation_CleanListPasses_FR_SIG_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	crl, _ := x509.ParseRevocationList(ca.crl(t, testNow.Add(-time.Hour), 1))
	if err := auth.CheckNotRevoked(o.cert, ca.cert, crl, testNow); err != nil {
		t.Fatal(err)
	}
}

func TestRevocation_RevokedBeforeTimeRefused_FR_SIG_02(t *testing.T) {
	ca := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	crl, _ := x509.ParseRevocationList(ca.crl(t, testNow.Add(-time.Hour), 1, revokedAt(o, testNow.Add(-2*time.Hour))))
	if err := auth.CheckNotRevoked(o.cert, ca.cert, crl, testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("err = %v, want ErrRevoked", err)
	}
	// revoked exactly at the time checked also refuses (RevocationTime <= at)
	crl, _ = x509.ParseRevocationList(ca.crl(t, testNow.Add(-time.Hour), 2, revokedAt(o, testNow)))
	if err := auth.CheckNotRevoked(o.cert, ca.cert, crl, testNow); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("at the same instant: err = %v, want ErrRevoked", err)
	}
}

func TestRevocation_RevokedAfterTimeStillPasses_FR_SIG_02(t *testing.T) {
	ca := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	crl, _ := x509.ParseRevocationList(ca.crl(t, testNow.Add(time.Hour), 1, revokedAt(o, testNow.Add(30*time.Minute))))
	if err := auth.CheckNotRevoked(o.cert, ca.cert, crl, testNow); err != nil {
		t.Fatalf("revocation dated after the check time refused: %v", err)
	}
}

func TestRevocation_OtherSerialRevokedDoesNotRefuse_FR_SIG_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	o, other := ca.good(t, "ec"), ca.good(t, "ec")
	crl, _ := x509.ParseRevocationList(ca.crl(t, testNow.Add(-time.Hour), 1, revokedAt(other, testNow.Add(-2*time.Hour))))
	if err := auth.CheckNotRevoked(o.cert, ca.cert, crl, testNow); err != nil {
		t.Fatal(err)
	}
}

func TestRevocation_ListNotSignedByIssuerRefused_FR_SIG_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	rogue := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	crl, _ := x509.ParseRevocationList(rogue.crl(t, testNow.Add(-time.Hour), 1)) // would hide a revocation
	if err := auth.CheckNotRevoked(o.cert, ca.cert, crl, testNow); !errors.Is(err, auth.ErrBadRevocationList) {
		t.Fatalf("err = %v, want ErrBadRevocationList", err)
	}
}

func TestRevocation_NilListRefused_FR_SIG_01(t *testing.T) {
	ca := newCA(t, "Test CA")
	o := ca.good(t, "ec")
	if err := auth.CheckNotRevoked(o.cert, ca.cert, nil, testNow); err == nil {
		t.Fatal("nil list accepted")
	}
}
