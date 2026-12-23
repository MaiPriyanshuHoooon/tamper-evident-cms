package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

var (
	idpID         = asn1.ObjectIdentifier{2, 5, 29, 28}
	certIssuerID  = asn1.ObjectIdentifier{2, 5, 29, 29}
	unknownExtOID = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 99999, 1}
)

// idp is an Issuing Distribution Point (RFC 5280, 5.2.5): a distribution point of the address given (none when
// ""), then the other fields.
func idp(t *testing.T, address string, fields ...asn1.RawValue) pkix.Extension {
	t.Helper()
	seq := []asn1.RawValue{}
	if address != "" {
		uri, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 6, Bytes: []byte(address)})
		if err != nil {
			t.Fatal(err)
		}
		full, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: uri})
		if err != nil {
			t.Fatal(err)
		}
		seq = append(seq, asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: full})
	}
	der, err := asn1.Marshal(append(seq, fields...))
	if err != nil {
		t.Fatal(err)
	}
	return pkix.Extension{Id: idpID, Critical: true, Value: der}
}

// flag is a field of the extension that is true.
func flag(tag int) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: tag, Bytes: []byte{0xff}}
}

func (ca testCA) list(t *testing.T, thisUpdate time.Time, number int64, ext ...pkix.Extension) []byte {
	t.Helper()
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(number),
		ThisUpdate: thisUpdate, NextUpdate: thisUpdate.Add(7 * 24 * time.Hour), ExtraExtensions: ext}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// A list that covers only some certificates must never count as the full list: every certificate that it leaves
// out would be good again.
func TestRevocationLists_AListThatCoversOnlySomeCertificatesIsRefused_FR_SIG_03(t *testing.T) {
	ctx := context.Background()
	ca := newCA(t, "Test CA")
	roots := ca.pool()
	at := testNow.Add(-time.Hour)
	for what, der := range map[string][]byte{
		"only users":                  ca.list(t, at, 2, idp(t, "", flag(1))),
		"only authorities":            ca.list(t, at, 2, idp(t, "", flag(2))),
		"only some reasons":           ca.list(t, at, 2, idp(t, "", asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 3, Bytes: []byte{7, 0x80}})),
		"indirect":                    ca.list(t, at, 2, idp(t, "", flag(4))),
		"only attribute certificates": ca.list(t, at, 2, idp(t, "", flag(5))),
		"users of one point":          ca.list(t, at, 2, idp(t, "http://ca.test/1.crl", flag(1))),
		"an unknown critical field":   ca.list(t, at, 2, pkix.Extension{Id: unknownExtOID, Critical: true, Value: []byte{5, 0}}),
		"an entry of another issuer":  ca.entryList(t, at, 2, pkix.Extension{Id: certIssuerID, Critical: true, Value: []byte{0x30, 0}}),
	} {
		lists := newLists(t)
		if _, err := lists.Store(ctx, der); err == nil {
			t.Errorf("%s: stored", what)
		}
		if _, err := auth.JudgeList(ctx, lists, der, ca.cert.Raw, roots, testNow); !errors.Is(err, auth.ErrListLimited) {
			t.Errorf("%s: import: %v, want ErrListLimited", what, err)
		}
		if _, err := auth.ListsFrom(der); err == nil {
			t.Errorf("%s: taken by the offline verifier", what)
		}
	}
	// An extension that is not critical and limits nothing does not matter.
	fine := ca.list(t, at, 2, pkix.Extension{Id: unknownExtOID, Value: []byte{5, 0}})
	if _, err := newLists(t).Store(ctx, fine); err != nil {
		t.Errorf("an unknown extension that is not critical: %v", err)
	}
}

func (ca testCA) entryList(t *testing.T, thisUpdate time.Time, number int64, ext pkix.Extension) []byte {
	t.Helper()
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(number),
		ThisUpdate: thisUpdate, NextUpdate: thisUpdate.Add(7 * 24 * time.Hour),
		RevokedCertificateEntries: []x509.RevocationListEntry{{SerialNumber: big.NewInt(5), RevocationTime: thisUpdate,
			ExtraExtensions: []pkix.Extension{ext}}},
	}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// A list that names a distribution point may be one part of a split list: it is taken only as the first list of
// its authority, or after a list of the same point.
func TestRevocationLists_AListOfOnePointMayBeAPart_FR_SIG_03(t *testing.T) {
	ctx := context.Background()
	ca := newCA(t, "Test CA")
	roots := ca.pool()
	day := func(n int) time.Time { return testNow.Add(time.Duration(n-10) * time.Hour) }
	one, two := idp(t, "http://ca.test/1.crl"), idp(t, "http://ca.test/2.crl")
	judge := func(l *auth.RevocationLists, der []byte) error {
		_, err := auth.JudgeList(ctx, l, der, ca.cert.Raw, roots, testNow)
		return err
	}

	lists := newLists(t)
	first := ca.list(t, day(1), 1, one)
	if err := judge(lists, first); err != nil {
		t.Fatalf("the first list of an authority: %v", err)
	}
	mustStore(t, lists, first)
	next := ca.list(t, day(2), 2, one)
	if err := judge(lists, next); err != nil {
		t.Fatalf("a list of the same point: %v", err)
	}
	mustStore(t, lists, next)
	other := ca.list(t, day(3), 3, two)
	if err := judge(lists, other); !errors.Is(err, auth.ErrListPart) {
		t.Errorf("another point, import: %v, want ErrListPart", err)
	}
	if _, err := lists.Store(ctx, other); !errors.Is(err, auth.ErrListPart) {
		t.Errorf("another point, store: %v, want ErrListPart", err)
	}
	whole := ca.list(t, day(4), 4)
	if err := judge(lists, whole); err != nil {
		t.Fatalf("a list without a point: %v", err)
	}
	mustStore(t, lists, whole)
	late := ca.list(t, day(5), 5, one)
	if err := judge(lists, late); !errors.Is(err, auth.ErrListPart) {
		t.Errorf("a part after a whole list: %v, want ErrListPart", err)
	}
	mustStore(t, lists, first) // held already: the folder reads it again after a restart

	// The same by the offline verifier: the newer part does not take the place of the whole list.
	offline, err := auth.ListsFrom(late, whole)
	if err != nil {
		t.Fatal(err)
	}
	if _, got, err := offline.Newest(ctx, ca.cert); err != nil || got.Number.Int64() != 4 {
		t.Errorf("the offline verifier takes the part: %v, %v", got, err)
	}
}

func mustStore(t *testing.T, lists *auth.RevocationLists, der []byte) {
	t.Helper()
	if _, err := lists.Store(context.Background(), der); err != nil {
		t.Fatalf("store: %v", err)
	}
}

// Lists stored by an earlier version of the program are judged by the same rules when they are read.
func TestRevocationLists_AStoredListThatIsNotTakenDoesNotCount_FR_SIG_03(t *testing.T) {
	ctx := context.Background()
	ca := newCA(t, "Test CA")
	lists := newLists(t)
	day := func(n int) time.Time { return testNow.Add(time.Duration(n-30*24) * time.Hour) }
	for _, der := range [][]byte{
		ca.list(t, day(1), 1),
		ca.list(t, testNow.Add(-2*time.Hour), 2, idp(t, "http://ca.test/1.crl")),
		ca.list(t, testNow.Add(-time.Hour), 3, idp(t, "", flag(1))),
	} {
		sum := sha256.Sum256(der)
		crl, err := x509.ParseRevocationList(der)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lists.DB.Exec(`INSERT INTO revocation_lists (sha256, alg, issuer, issued_on, body)
			VALUES ($1, 'SHA-256', $2, $3, $4)`, sum[:], crl.Issuer.String(), crl.ThisUpdate, der); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := lists.Loaded(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for what, l := range map[string]*auth.RevocationLists{"read from the database": lists, "loaded once": loaded} {
		if _, got, err := l.Newest(ctx, ca.cert); err != nil || got.Number.Int64() != 1 {
			t.Errorf("%s: newest is %v, %v; want list 1", what, got.Number, err)
		}
	}
	latest, err := lists.Latest(ctx)
	if err != nil || len(latest) != 1 || latest[0].CRL.Number.Int64() != 1 {
		t.Errorf("latest: %+v, %v", latest, err)
	}
	if old, err := lists.OldIssuers(ctx, testNow); err != nil || len(old) != 1 {
		t.Errorf("the age warning: %v, %v", old, err)
	}
}
