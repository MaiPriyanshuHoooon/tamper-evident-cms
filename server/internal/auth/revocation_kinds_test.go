package auth_test

// M8 F8.9 (Q31, D-79): an authority may split its cancellations into a list of user certificates only and a list
// of authority certificates only (RFC 5280, 5.2.5). Each counts for its own kind and never for the other.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	onlyUsers       = 1
	onlyAuthorities = 2
)

// part is a list limited to one kind of certificate, of the distribution point given (none when ""). It cancels
// the certificates given, an hour before testNow.
func (ca testCA) part(t *testing.T, kind int, point string, at time.Time, number int64, revoked ...*x509.Certificate) []byte {
	t.Helper()
	var entries []x509.RevocationListEntry
	for _, c := range revoked {
		entries = append(entries, x509.RevocationListEntry{SerialNumber: c.SerialNumber, RevocationTime: testNow.Add(-90 * time.Minute)})
	}
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(number), ThisUpdate: at,
		NextUpdate: at.Add(7 * 24 * time.Hour), RevokedCertificateEntries: entries,
		ExtraExtensions: []pkix.Extension{idp(t, point, flag(kind))}}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// officerUnder is an officer of an issuing authority under a root, with what is needed to check him or her.
type officerUnder struct {
	root, ca testCA
	o        officer
	roots    *x509.CertPool
}

func newOfficerUnder(t *testing.T) officerUnder {
	t.Helper()
	root := newCA(t, "Test Root")
	ca := under(t, root, "Test Issuing CA")
	return officerUnder{root, ca, ca.issue(t, "ec", testNow.Add(-24*time.Hour), testNow.Add(24*time.Hour)), root.pool()}
}

// checks signs in and signs with the officer on these lists. named is the list that the signature names.
func (u officerUnder) checks(t *testing.T, lists *auth.RevocationLists, named []byte) (signature, signIn error) {
	t.Helper()
	ctx := context.Background()
	msg := []byte("block content bytes")
	h := fp256(named)
	s := ledger.Signature{By: "officer-1",
		Certs: []string{base64.StdEncoding.EncodeToString(u.o.cert.Raw), base64.StdEncoding.EncodeToString(u.ca.cert.Raw),
			base64.StdEncoding.EncodeToString(u.root.cert.Raw)},
		CRLs: []string{hex.EncodeToString(h[:])},
		Sig:  base64.StdEncoding.EncodeToString(u.o.sign(t, msg))}
	signature = auth.CheckSignature(ctx, lists, s, msg, u.roots, fp(u.o.cert), testNow)
	_, signIn = lists.CurrentList(ctx, []*x509.Certificate{u.o.cert, u.ca.cert}, u.roots, fp(u.o.cert), testNow)
	return signature, signIn
}

func stored(t *testing.T, ders ...[]byte) *auth.RevocationLists {
	t.Helper()
	lists := newLists(t)
	for _, der := range ders {
		mustStore(t, lists, der)
	}
	return lists
}

func TestRevocationLists_AListOfOneKindCountsForThatKindOnly_F8_9(t *testing.T) {
	u := newOfficerUnder(t)
	at := testNow.Add(-time.Hour)
	users := u.ca.part(t, onlyUsers, "http://ca.test/users.crl", at, 1)
	// The authority list of the same authority names the officer: that says nothing about an officer.
	wrongly := u.ca.part(t, onlyAuthorities, "http://ca.test/ca.crl", at.Add(time.Minute), 1, u.o.cert)
	lists := stored(t, users, wrongly)
	if s, in := u.checks(t, lists, users); s != nil || in != nil {
		t.Fatalf("a good officer: signature %v, sign-in %v", s, in)
	}
	// Only the list of authorities is held: nothing says that the officer is good.
	s, in := u.checks(t, stored(t, wrongly), wrongly)
	if s == nil || in == nil {
		t.Errorf("only the list of authorities: signature %v, sign-in %v", s, in)
	}
	if errors.Is(s, auth.ErrRevoked) {
		t.Errorf("an officer was cancelled by the list of authorities: %v", s)
	}
	// A signature that names the list of authorities, with a current list of users held, is refused.
	if s, _ := u.checks(t, lists, wrongly); !errors.Is(s, auth.ErrSigner) {
		t.Errorf("a signature that names the wrong list: %v, want ErrSigner", s)
	}
	// The newest counts per kind: a newer list of authorities does not take the place of the list of users.
	cancels := u.ca.part(t, onlyUsers, "http://ca.test/users.crl", at.Add(2*time.Minute), 2, u.o.cert)
	newer := u.ca.part(t, onlyAuthorities, "http://ca.test/ca.crl", at.Add(3*time.Minute), 2)
	lists = stored(t, cancels, newer)
	loaded, err := lists.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	offline, err := auth.ListsFrom(cancels, newer)
	if err != nil {
		t.Fatal(err)
	}
	for what, l := range map[string]*auth.RevocationLists{"database": lists, "loaded": loaded, "offline": offline} {
		if _, got, err := l.Newest(context.Background(), u.ca.cert); err != nil || string(got.Raw) != string(cancels) {
			t.Errorf("%s: the newest list for officers: %v", what, err)
		}
		if _, got, err := l.NewestForAuthorities(context.Background(), u.ca.cert); err != nil || string(got.Raw) != string(newer) {
			t.Errorf("%s: the newest list for authorities: %v", what, err)
		}
	}
	if s, in := u.checks(t, lists, cancels); !errors.Is(s, auth.ErrRevoked) || in == nil {
		t.Errorf("a cancelled officer: signature %v, sign-in %v", s, in)
	}
	latest, err := lists.Latest(context.Background())
	if err != nil || len(latest) != 2 {
		t.Errorf("both lists of the authority are in use: %d, %v", len(latest), err)
	}
}

func TestRevocationLists_AnAuthorityIsJudgedByAListOfAuthoritiesOnly_F8_9(t *testing.T) {
	ctx := context.Background()
	u := newOfficerUnder(t)
	at := testNow.Add(-time.Hour)
	users := u.ca.part(t, onlyUsers, "", at, 1)

	// The root's list of users names the issuing authority: it is not used for it, and it is the only list of
	// the root, so the authority cannot be judged.
	wrong := u.root.part(t, onlyUsers, "", at, 1, u.ca.cert)
	lists := stored(t, users, wrong)
	s, in := u.checks(t, lists, users)
	if !errors.Is(s, auth.ErrNoCurrentList) || errors.Is(s, auth.ErrRevoked) || in == nil {
		t.Errorf("only the root's list of users: signature %v, sign-in %v", s, in)
	}
	imported := u.ca.part(t, onlyUsers, "", at.Add(time.Minute), 9)
	if _, err := auth.JudgeList(ctx, lists, imported, u.ca.cert.Raw, u.roots, testNow); !errors.Is(err, auth.ErrListIssuer) {
		t.Errorf("import: %v, want ErrListIssuer", err)
	}

	// With the root's list of authorities as well, everything works.
	mustStore(t, lists, u.root.part(t, onlyAuthorities, "", at, 1))
	if s, in := u.checks(t, lists, users); s != nil || in != nil {
		t.Errorf("both lists of the root: signature %v, sign-in %v", s, in)
	}
	mustStore(t, lists, u.root.part(t, onlyAuthorities, "", at.Add(time.Minute), 2, u.ca.cert))
	if s, in := u.checks(t, lists, users); !errors.Is(s, auth.ErrRevoked) || in == nil {
		t.Errorf("a cancelled authority: signature %v, sign-in %v", s, in)
	}
}

func TestRevocationLists_ImportAndSplitListsGoByKind_F8_9(t *testing.T) {
	ctx := context.Background()
	ca := newCA(t, "Test CA")
	roots := ca.pool()
	day := func(n int) time.Time { return testNow.Add(time.Duration(n-10) * time.Hour) }
	lists := newLists(t)
	judge := func(der []byte) error {
		_, err := auth.JudgeList(ctx, lists, der, ca.cert.Raw, roots, testNow)
		return err
	}
	users := ca.part(t, onlyUsers, "http://ca.test/u1.crl", day(5), 50)
	if err := judge(users); err != nil {
		t.Fatalf("a list of users: %v", err)
	}
	mustStore(t, lists, users)
	// Older and with a lower number than the list of users: the other kind has its own.
	authorities := ca.part(t, onlyAuthorities, "http://ca.test/c1.crl", day(3), 3)
	if err := judge(authorities); err != nil {
		t.Fatalf("a list of authorities: %v", err)
	}
	mustStore(t, lists, authorities)
	if err := judge(ca.part(t, onlyUsers, "http://ca.test/u1.crl", day(4), 51)); !errors.Is(err, auth.ErrListOld) {
		t.Errorf("an older list of users: %v, want ErrListOld", err)
	}
	other := ca.part(t, onlyUsers, "http://ca.test/u2.crl", day(6), 52)
	if err := judge(other); !errors.Is(err, auth.ErrListPart) {
		t.Errorf("another point of the same kind, import: %v, want ErrListPart", err)
	}
	if _, err := lists.Store(ctx, other); !errors.Is(err, auth.ErrListPart) {
		t.Errorf("another point of the same kind, store: %v, want ErrListPart", err)
	}
	// A list of everything takes the place of both, so it must be newer than both.
	if err := judge(ca.list(t, day(4), 60)); !errors.Is(err, auth.ErrListOld) {
		t.Errorf("a full list older than the list of users: %v, want ErrListOld", err)
	}
	full := ca.list(t, day(7), 60)
	if err := judge(full); err != nil {
		t.Fatalf("a newer full list: %v", err)
	}
	// A list limited to both kinds at once says nothing that can be used.
	both, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(70), ThisUpdate: day(8),
		NextUpdate: day(8).Add(time.Hour * 24), ExtraExtensions: []pkix.Extension{idp(t, "", flag(1), flag(2))}}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseList(both); !errors.Is(err, auth.ErrListLimited) {
		t.Errorf("both limits: %v, want ErrListLimited", err)
	}
	// A limit together with a reason limit is still refused.
	reasons := asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 3, Bytes: []byte{7, 0x80}}
	some, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(71), ThisUpdate: day(8),
		NextUpdate: day(8).Add(time.Hour * 24), ExtraExtensions: []pkix.Extension{idp(t, "", flag(1), reasons)}}, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseList(some); !errors.Is(err, auth.ErrListLimited) {
		t.Errorf("users and some reasons: %v, want ErrListLimited", err)
	}
}

func fp256(b []byte) [32]byte { return sha256.Sum256(b) }
