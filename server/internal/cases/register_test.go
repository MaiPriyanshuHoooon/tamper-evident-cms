package cases_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F3.10, FR-CASE-03, SDS 10.3 case.registered; MVP step 1; FR-LED-04 for the case tables).
//
// cases.Register(ctx, conn, s, savedAt, roots, lists) saves ONE case.registered block that holds
// the case, its documents and all its items. API assumed by these tests:
//
//	func Register(ctx, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) (ledger.Block, error)
//	func Project(blocks []ledger.Block) (Tables, error)   // pure; Tables has slices Cases, Files, Items
//	(the tables are rebuilt by workflow.Rebuild, which runs BeginRebuild and RebuildRegistrations)
//	var ErrRefused error  // every refusal of Register and Rebuild wraps it; a refusal of the
//	                      // data shape (ParseDetails, ParseDocuments, ParseItems, marks) wraps ErrInvalid as well
//
// Content: action "case.registered", role "io", Case matches ^[0-9]{1,6}/[0-9]{4}$ (D-13), Data has
// exactly the keys case, documents, items. One DSC signature, By == Actor, no session. The actor is an
// active user with role io; the signature passes auth.CheckSignature against the actor's registered
// certificate at savedAt; the case reference is new; every document fingerprint and every
// condition photograph is a stored file. Then, in the block's transaction, the cases row
// (io = actor, status registered, priority_approved NULL), the case_files rows and the items rows
// (status registered, analyst NULL, condition_arrived NULL, condition_resealed NULL) are written
// with last_block = the new block number. A refusal leaves no block and no row.

// ---------- small test PKI (copied from the users tests: one root, officer certificates, one list) ----------

type officerKey struct {
	cert *x509.Certificate
	key  crypto.Signer
}

type testPKI struct {
	root    *x509.Certificate
	rootKey crypto.Signer
	pool    *x509.CertPool
	crl     []byte
	crlHex  string
	mu      sync.Mutex
	officer map[byte]officerKey
}

var (
	pkiOnce sync.Once
	pkiVal  *testPKI
)

func pki() *testPKI {
	pkiOnce.Do(func() {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			panic(err)
		}
		tpl := &x509.Certificate{
			SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Cases Test Root"},
			NotBefore: now.Add(-10 * 365 * 24 * time.Hour), NotAfter: now.Add(10 * 365 * 24 * time.Hour),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
		if err != nil {
			panic(err)
		}
		root, _ := x509.ParseCertificate(der)
		crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
			Number: big.NewInt(1), ThisUpdate: now.Add(-time.Hour), NextUpdate: now.Add(7 * 24 * time.Hour),
		}, root, key)
		if err != nil {
			panic(err)
		}
		h := sha256.Sum256(crl)
		p := x509.NewCertPool()
		p.AddCert(root)
		pkiVal = &testPKI{root: root, rootKey: key, pool: p, crl: crl, crlHex: hex.EncodeToString(h[:]), officer: map[byte]officerKey{}}
	})
	return pkiVal
}

func (p *testPKI) officerCert(n byte) officerKey {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o, ok := p.officer[n]; ok {
		return o
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(int64(n) + 100), Subject: pkix.Name{CommonName: "Officer"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(365 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, p.root, key.Public(), p.rootKey)
	if err != nil {
		panic(err)
	}
	c, _ := x509.ParseCertificate(der)
	o := officerKey{c, key}
	p.officer[n] = o
	return o
}

func sign(t testing.TB, n byte, by string, msg []byte) ledger.Signature {
	t.Helper()
	p := pki()
	o := p.officerCert(n)
	d := sha256.Sum256(msg)
	raw, err := o.key.Sign(rand.Reader, d[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signature{
		By:    by,
		Certs: []string{base64.StdEncoding.EncodeToString(o.cert.Raw), base64.StdEncoding.EncodeToString(p.root.Raw)},
		CRLs:  []string{p.crlHex},
		Sig:   base64.StdEncoding.EncodeToString(raw),
	}
}

func certHex(n byte) string {
	c := sha256.Sum256(pki().officerCert(n).cert.Raw)
	return hex.EncodeToString(c[:])
}

// ---------- the users: the installation sequence of the users tests, then IO users ----------

type actor struct {
	ID   string
	Role auth.Role
	Cert byte
}

var (
	sa  = actor{"u-sa", auth.SuperAdmin, 1}
	lm  = actor{"u-lm", auth.LabManager, 2}
	au  = actor{"u-au", auth.Auditor, 3}
	io1 = actor{"u-io", auth.IO, 30}
	io2 = actor{"u-io2", auth.IO, 31}
	io3 = actor{"u-io3", auth.IO, 32} // added, then made inactive
)

type env struct {
	t     *testing.T
	super *sql.DB
	app   *sql.DB
	lists *auth.RevocationLists
	store *storage.Store
	ctx   context.Context
}

func userSigned(t testing.TB, action string, a actor, data map[string]any) (ledger.Signed, string) {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	content, err := ledger.Content{Action: action, Actor: a.ID, Data: data, ID: id, Role: string(a.Role), Time: now}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{sign(t, a.Cert, a.ID, content)}}, id
}

func (e env) userBlock(action string, a actor, data map[string]any) string {
	e.t.Helper()
	s, id := userSigned(e.t, action, a, data)
	if _, err := users.Save(e.ctx, e.app, s, now, pki().pool, e.lists); err != nil {
		e.t.Fatalf("%s by %s: %v", action, a.ID, err)
	}
	return id
}

func userRec(a actor, name string, active bool) map[string]any {
	return map[string]any{"user_id": a.ID, "name": name, "role": string(a.Role), "cert_sha256": certHex(a.Cert), "active": active}
}

func (e env) addUser(a actor, active bool) {
	e.t.Helper()
	p := e.userBlock("user.proposed", sa, userRec(a, "Name "+a.ID, active))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p})
}

func newEnv(t *testing.T) env {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	if _, err := (&auth.RevocationLists{DB: super}).Store(context.Background(), pki().crl); err != nil {
		t.Fatal(err)
	}
	e := env{t: t, super: super, app: app, lists: &auth.RevocationLists{DB: app}, ctx: context.Background(),
		store: &storage.Store{Dir: t.TempDir(), DB: app}}
	p1 := e.userBlock("user.proposed", sa, userRec(sa, "Super Admin", true))
	p2 := e.userBlock("user.proposed", lm, userRec(lm, "Lab Manager", true))
	p3 := e.userBlock("user.proposed", sa, userRec(au, "Auditor", true))
	e.userBlock("user.confirmed", lm, map[string]any{"proposal": p3})
	e.userBlock("user.confirmed", au, map[string]any{"proposal": p1})
	e.userBlock("user.confirmed", au, map[string]any{"proposal": p2})
	e.addUser(io1, true)
	e.addUser(io2, true)
	e.addUser(io3, true)
	e.addUser(io3, false) // a new record for io3 with active false: now inactive
	return e
}

// ---------- the files: three independent SHA-256 vectors ----------

const (
	// FIPS 180-2 A.1 and B.1 (see documents_test.go) and the well-known digest of the fox sentence
	// (RFC 6234 section 8.5 test driver is not used; this value is printed by `printf %s '<text>' | sha256sum`).
	foxText = "The quick brown fox jumps over the lazy dog"
	foxHex  = "d7a8fbb307d7809469ca9abcb0082e4f8d5651e46d3cdb762d02d0bf37c9e592"
	absent  = "1111111111111111111111111111111111111111111111111111111111111111" // no such file is stored
)

func (e env) storeFiles() {
	e.t.Helper()
	for text, want := range map[string]string{"abc": abcHex, "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq": abcdbcHex, foxText: foxHex} {
		f, err := e.store.Put(e.ctx, strings.NewReader(text), "application/pdf", 1<<20, now)
		if err != nil {
			e.t.Fatal(err)
		}
		if got := hex.EncodeToString(f.SHA256[:]); got != want {
			e.t.Fatalf("stored %s, want %s", got, want)
		}
	}
}

// ---------- the registration data of MVP step 1 ----------

func regCond(photo string) obj {
	return obj{"power": "off", "isolation": "shielded_bag", "battery": int64(40),
		"sim_present": true, "card_present": false, "photographs": []any{ph(photo)}}
}

func regItem(mark, typ, photo string) obj {
	it := itemObj(mark, typ)
	it["condition_seized"] = regCond(photo)
	return it
}

// regData is case 311/2026 with 3 items and 3 documents (one is the Part A of the digital_files item).
func regData() map[string]any {
	d := valid()
	d["fir"] = obj{"no": "311/2026", "date": "2026-12-01"}
	d["pending_before_2024_07_01"] = false
	d["due_date"] = "2026-12-30"
	d["due_reason"] = "Court hearing on 30 December 2026"
	mobile := regItem("M-1", "mobile", abcHex)
	mobile["imei"] = validIMEI
	media := regItem("M-2", "storage_media", foxHex)
	files := regItem("M-3", "digital_files", abcHex)
	return map[string]any{
		"case": d,
		"documents": []any{
			doc("request_letter", "Request letter.pdf", abcHex, nil),
			doc("seizure_list", "Seizure list.pdf", foxHex, nil),
			doc("source_part_a", "Part A M-3.pdf", abcdbcHex, "M-3"),
		},
		"items": []any{mobile, media, files},
	}
}

func regContent(a actor, caseRef string, data map[string]any) ledger.Content {
	id, _ := ledger.NewID()
	return ledger.Content{Action: "case.registered", Actor: a.ID, Case: caseRef, Data: data, ID: id, Role: string(a.Role), Time: now}
}

func signedBy(t testing.TB, c ledger.Content, certNo byte, by string) ledger.Signed {
	t.Helper()
	content, err := c.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{sign(t, certNo, by, content)}}
}

func regSigned(t testing.TB, a actor, caseRef string, data map[string]any) ledger.Signed {
	t.Helper()
	return signedBy(t, regContent(a, caseRef, data), a.Cert, a.ID)
}

func (e env) register(s ledger.Signed) (ledger.Block, error) {
	return cases.Register(e.ctx, e.app, s, now, pki().pool, e.lists)
}

func (e env) mustRegister(a actor, caseRef string, data map[string]any) ledger.Block {
	e.t.Helper()
	b, err := e.register(regSigned(e.t, a, caseRef, data))
	if err != nil {
		e.t.Fatalf("register %s: %v", caseRef, err)
	}
	return b
}

func (e env) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.app.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// state is what a refused registration must not change.
func (e env) state() [4]int {
	return [4]int{e.count("ledger_blocks"), e.count("cases"), e.count("case_files"), e.count("items")}
}

func (e env) refused(name string, s ledger.Signed) {
	e.t.Helper()
	before := e.state()
	_, err := e.register(s)
	if err == nil {
		e.t.Errorf("%s: accepted", name)
		return
	}
	if !errors.Is(err, cases.ErrRefused) {
		e.t.Errorf("%s: error does not wrap cases.ErrRefused: %v", name, err)
	}
	if after := e.state(); after != before {
		e.t.Errorf("%s: blocks, cases, case_files, items = %v, was %v", name, after, before)
	}
}

// ---------- Register: the MVP step 1 exit test ----------

func TestRegister_OneSignatureOneBlockForCaseAndItems_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	before := e.count("ledger_blocks")
	b := e.mustRegister(io1, "311/2026", regData())

	if got := e.count("ledger_blocks"); got != before+1 {
		t.Fatalf("%d blocks, want %d: one block for the case and all its items", got, before+1)
	}
	if b.N != int64(before+1) || b.CaseRef != "311/2026" || b.CaseSeq != 1 {
		t.Fatalf("block = n %d case %q seq %d", b.N, b.CaseRef, b.CaseSeq)
	}

	var io, status, station, court, firNo, reason string
	var approved sql.NullString
	var pending bool
	var due time.Time
	var last int64
	var sections string
	err := e.app.QueryRow(`SELECT io, status, police_station, court, fir_no, due_reason, priority_approved,
		pending_before_2024_07_01, due_date, last_block, array_to_string(sections, ',') FROM cases WHERE case_ref = '311/2026'`).
		Scan(&io, &status, &station, &court, &firNo, &reason, &approved, &pending, &due, &last, &sections)
	if err != nil {
		t.Fatal(err)
	}
	if io != "u-io" || status != "registered" || station != "Central PS" || court != "CJM Court, Lucknow" || firNo != "311/2026" ||
		reason != "Court hearing on 30 December 2026" || approved.Valid || pending || last != b.N || sections != "BNS 318,BNS 319" ||
		!due.Equal(day(2026, 12, 30)) {
		t.Errorf("case row: io %q status %q station %q court %q fir %q reason %q approved %v pending %v due %v last %d sections %s",
			io, status, station, court, firNo, reason, approved, pending, due, last, sections)
	}

	if n := e.count("items"); n != 3 {
		t.Fatalf("%d items, want 3", n)
	}
	rows, err := e.app.Query(`SELECT mark, type, status, analyst, imei, condition_arrived IS NULL, condition_resealed IS NULL, last_block, condition_seized->>'power'
		FROM items WHERE case_ref = '311/2026' ORDER BY mark`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := []struct{ mark, typ, imei string }{{"M-1", "mobile", validIMEI}, {"M-2", "storage_media", ""}, {"M-3", "digital_files", ""}}
	for i := 0; rows.Next(); i++ {
		var mark, typ, st, power string
		var analyst, imei sql.NullString
		var arrivedNull, resealedNull bool
		var lb int64
		if err := rows.Scan(&mark, &typ, &st, &analyst, &imei, &arrivedNull, &resealedNull, &lb, &power); err != nil {
			t.Fatal(err)
		}
		if i >= len(want) || mark != want[i].mark || typ != want[i].typ || st != "registered" || analyst.Valid ||
			imei.String != want[i].imei || !arrivedNull || !resealedNull || lb != b.N || power != "off" {
			t.Errorf("item %d = %s %s %s analyst %v imei %q arrivedNull %v resealedNull %v last %d power %s", i, mark, typ, st, analyst, imei.String, arrivedNull, resealedNull, lb, power)
		}
	}

	files := map[string]string{}
	frows, err := e.app.Query(`SELECT encode(sha256, 'hex'), alg, kind, coalesce(mark, '') FROM case_files WHERE case_ref = '311/2026'`)
	if err != nil {
		t.Fatal(err)
	}
	defer frows.Close()
	for frows.Next() {
		var h, alg, kind, mark string
		if err := frows.Scan(&h, &alg, &kind, &mark); err != nil {
			t.Fatal(err)
		}
		if alg != "SHA-256" {
			t.Errorf("file alg %q", alg)
		}
		files[h] = kind + "/" + mark
	}
	wantFiles := map[string]string{abcHex: "request_letter/", foxHex: "seizure_list/", abcdbcHex: "source_part_a/M-3"}
	if !reflect.DeepEqual(files, wantFiles) {
		t.Errorf("case_files = %v, want %v", files, wantFiles)
	}

	q, err := cases.Queue(e.ctx, e.app, []string{"registered"})
	if err != nil {
		t.Fatal(err)
	}
	if len(q) != 1 || q[0].CaseRef != "311/2026" || q[0].DueDate == nil || !q[0].DueDate.Equal(day(2026, 12, 30)) || q[0].DueReason != "Court hearing on 30 December 2026" {
		t.Errorf("queue = %+v", q)
	}
}

func TestRegister_PartAPresentForDigitalFiles_FR_CRT_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	data := regData()
	e.mustRegister(io1, "311/2026", data)
	items, err := cases.ParseItems(rawJSON(t, data["items"]), now)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := cases.ParseDocuments(rawJSON(t, data["documents"]))
	if err != nil {
		t.Fatal(err)
	}
	if m := cases.MissingPartA(items, docs); len(m) != 0 {
		t.Errorf("MissingPartA = %v, want none", m)
	}
}

func TestRegister_TwoIOsRegisterTheirOwnCases_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	e.mustRegister(io2, "7/2026", regData())
	var n int
	if err := e.app.QueryRow(`SELECT count(*) FROM cases WHERE (case_ref, io) IN (('311/2026', 'u-io'), ('7/2026', 'u-io2'))`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("io of each case: %d rows, %v", n, err)
	}
	if e.count("items") != 6 {
		t.Errorf("%d items, want 6", e.count("items"))
	}
}

// ---------- Register: refusals leave no block and no row ----------

func TestRegister_RefusesWrongActionOrRoleOrActor_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()

	c := regContent(io1, "311/2026", regData())
	c.Action = "case.updated"
	e.refused("wrong action", signedBy(t, c, io1.Cert, io1.ID))

	c = regContent(io1, "311/2026", regData())
	c.Role = "analyst"
	e.refused("content role is not io", signedBy(t, c, io1.Cert, io1.ID))

	c = regContent(sa, "311/2026", regData())
	c.Role = "io"
	e.refused("actor is a super admin", signedBy(t, c, sa.Cert, sa.ID))

	ghost := actor{"u-ghost", auth.IO, 40}
	e.refused("actor is not a user", regSigned(t, ghost, "311/2026", regData()))

	e.refused("actor is inactive", regSigned(t, io3, "311/2026", regData()))

	e.refused("By is not the actor", signedBy(t, regContent(io1, "311/2026", regData()), io1.Cert, "u-io2"))

	e.refused("signed with another user's certificate", signedBy(t, regContent(io1, "311/2026", regData()), io2.Cert, io1.ID))
}

func TestRegister_RefusesJunkSignatureAndSession_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()

	s := regSigned(t, io1, "311/2026", regData())
	s.Signatures[0].Sig = base64.StdEncoding.EncodeToString(make([]byte, 64))
	e.refused("junk signature", s)

	s = regSigned(t, io1, "311/2026", regData())
	s.Signatures = nil
	s.Session = 7
	e.refused("session instead of signature", s)

	// signature over other bytes than the content
	s = regSigned(t, io1, "311/2026", regData())
	other := regSigned(t, io1, "311/2026", regData())
	s.Signatures = other.Signatures
	e.refused("signature of another content", s)
}

func TestRegister_RefusesSecondRegistrationOfSameCaseRef_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	e.refused("same case_ref by the same IO", regSigned(t, io1, "311/2026", regData()))
	e.refused("same case_ref by another IO", regSigned(t, io2, "311/2026", regData()))
}

func TestRegister_RefusesBadCaseRef_D_13(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	for _, ref := range []string{"311-2026", "abc", "1/26", "1234567/2026", "/2026", "311/2026/1", ""} {
		e.refused("case ref "+ref, regSigned(t, io1, ref, regData()))
	}
}

func TestRegister_RefusesUnknownFingerprints_FR_CASE_02(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()

	d := regData()
	d["documents"] = []any{doc("request_letter", "Request letter.pdf", absent, nil)}
	e.refused("unknown document fingerprint", regSigned(t, io1, "311/2026", d))

	d = regData()
	d["items"] = []any{regItem("M-1", "mobile", absent)}
	d["documents"] = []any{}
	e.refused("unknown photograph", regSigned(t, io1, "311/2026", d))
}

func TestRegister_RefusesDocumentOfUnknownMark_FR_CASE_02(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	d := regData()
	d["documents"] = []any{doc("other", "x.pdf", abcHex, "NO-SUCH-MARK")}
	before := e.state()
	_, err := e.register(regSigned(t, io1, "311/2026", d))
	if !errors.Is(err, cases.ErrRefused) || !errors.Is(err, cases.ErrInvalid) {
		t.Errorf("error %v must wrap ErrRefused and ErrInvalid", err)
	}
	if e.state() != before {
		t.Error("state changed")
	}
}

func TestRegister_RefusesWrongDataShape_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()

	d := regData()
	d["extra"] = "x"
	e.refused("extra key", regSigned(t, io1, "311/2026", d))

	d = regData()
	delete(d, "documents")
	e.refused("missing documents key", regSigned(t, io1, "311/2026", d))

	d = regData()
	d["items"] = []any{}
	e.refused("no items", regSigned(t, io1, "311/2026", d))

	d = regData()
	c := valid()
	drop(c, "fir", "gd", "order")
	d["case"] = c
	e.refused("no FIR, GD or order", regSigned(t, io1, "311/2026", d))

	d = regData()
	d["case"] = with("registered_on", "2027-01-01") // after today (IST)
	e.refused("registered in the future", regSigned(t, io1, "311/2026", d))
}

// ---------- Project ----------

func readBlocks(t *testing.T, conn *sql.DB) []ledger.Block {
	t.Helper()
	rows, err := conn.Query(`SELECT n, coalesce(case_ref, ''), coalesce(case_seq, 0), action_id, alg, code, envelope FROM ledger_blocks ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		if err := rows.Scan(&b.N, &b.CaseRef, &b.CaseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			t.Fatal(err)
		}
		copy(b.Code[:], code)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestProject_BuildsRowsFromCaseBlocksOnly_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	e.mustRegister(io2, "7/2026", regData())
	got, err := cases.Project(readBlocks(t, e.app)) // the ledger also holds user blocks: they are ignored
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cases) != 2 || len(got.Items) != 6 || len(got.Files) != 6 {
		t.Errorf("projected %d cases, %d items, %d files; want 2, 6, 6", len(got.Cases), len(got.Items), len(got.Files))
	}
	empty, err := cases.Project(nil)
	if err != nil || len(empty.Cases) != 0 || len(empty.Items) != 0 || len(empty.Files) != 0 {
		t.Errorf("Project(nil) = %+v, %v", empty, err)
	}
}

// ---------- Rebuild: FR-LED-04, drop and rebuild gives identical tables ----------

func tableJSON(t *testing.T, conn *sql.DB, q string) []string {
	t.Helper()
	rows, err := conn.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func snapshot(t *testing.T, conn *sql.DB) [3][]string {
	t.Helper()
	return [3][]string{
		tableJSON(t, conn, `SELECT row_to_json(c)::text FROM cases c ORDER BY case_ref`),
		tableJSON(t, conn, `SELECT row_to_json(f)::text FROM case_files f ORDER BY case_ref, sha256`),
		tableJSON(t, conn, `SELECT row_to_json(i)::text FROM items i ORDER BY case_ref, mark`),
	}
}

// dropRows empties the three tables as the superuser (case_files is add-only for the application, so its trigger is paused).
func dropRows(t *testing.T, super *sql.DB) {
	t.Helper()
	for _, q := range []string{
		`DELETE FROM items`,
		`ALTER TABLE case_files DISABLE TRIGGER USER`,
		`DELETE FROM case_files`,
		`ALTER TABLE case_files ENABLE TRIGGER USER`,
		`DELETE FROM cases`,
	} {
		if _, err := super.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func TestRebuild_DropAndRebuildGivesIdenticalTables_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	e.mustRegister(io2, "7/2026", regData())
	d := regData()
	d["items"] = []any{regItem("A1", "mobile", abcHex)}
	d["documents"] = []any{}
	e.mustRegister(io1, "99999/2026", d)

	want := snapshot(t, e.super)
	if len(want[0]) != 3 || len(want[1]) != 6 || len(want[2]) != 7 {
		t.Fatalf("setup: %d cases, %d files, %d items", len(want[0]), len(want[1]), len(want[2]))
	}
	dropRows(t, e.super)
	if got := snapshot(t, e.super); len(got[0])+len(got[1])+len(got[2]) != 0 {
		t.Fatal("tables not emptied")
	}
	if err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, e.super); !reflect.DeepEqual(got, want) {
		t.Errorf("rebuilt tables differ\n got  %v\n want %v", got, want)
	}
}

func TestRebuild_RefusesNonEmptyTables_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	want := snapshot(t, e.super)
	if err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists); err == nil || !errors.Is(err, cases.ErrRefused) {
		t.Fatalf("rebuild over filled tables: %v", err)
	}
	if got := snapshot(t, e.super); !reflect.DeepEqual(got, want) {
		t.Error("tables changed by a refused rebuild")
	}
}

func TestRebuild_RefusesForgedCaseBlockAndWritesNothing_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	dropRows(t, e.super)

	// A forged block: right shape, junk signature, saved by an accepting check (as a tampered database would hold it).
	s := regSigned(t, io1, "5/2026", regData())
	s.Signatures[0].Sig = base64.StdEncoding.EncodeToString(make([]byte, 64))
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	if _, err := ledger.AppendChecked(e.ctx, e.app, s, now, accept); err != nil {
		t.Fatal(err)
	}

	err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists)
	if err == nil || !errors.Is(err, cases.ErrRefused) {
		t.Fatalf("rebuild with a forged block: %v", err)
	}
	if got := snapshot(t, e.super); len(got[0])+len(got[1])+len(got[2]) != 0 {
		t.Errorf("rebuild wrote rows before refusing: %v", got)
	}
}

func TestRebuild_RefusesCaseBlockSignedByWrongCertificate_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	// Signature is valid for the content, but made with io2's certificate under io1's name.
	s := signedBy(t, regContent(io1, "5/2026", regData()), io2.Cert, io1.ID)
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	if _, err := ledger.AppendChecked(e.ctx, e.app, s, now, accept); err != nil {
		t.Fatal(err)
	}
	if err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists); err == nil || !errors.Is(err, cases.ErrRefused) {
		t.Fatalf("rebuild: %v", err)
	}
	if e.count("cases")+e.count("items")+e.count("case_files") != 0 {
		t.Error("rows written")
	}
}
