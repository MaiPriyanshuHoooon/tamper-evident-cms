package api_test

// The world of the F5.7 tests: a real database signed in as cms_app, a test CA
// with one DSC for each officer, the real ledger, the real storage folder and
// the real lock key. Only the clock is the test's. Case records are made with
// the same packages the server uses (cases, workflow), never with plain INSERTs.
//
// THE INTERFACE THESE TESTS ASSUME (new fields of api.Config):
//
//	Files      *storage.Store   // the write-once store of evidence files
//	MaxUpload  int64            // the largest file in bytes; 0 is the built-in limit
//	LockKey    secrets.Key      // seals and opens device lock PINs
//	AuditorKey *ecdsa.PublicKey // checks the Auditor's receipts
//
// A refusal of the new endpoints answers with a plain-text body in plain words
// (api.ts appends it to its own message) and a stable code in the header
// "Cms-Error". The codes are the ones named in these tests.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/partial"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// The officers. u-io registers case A and u-io2 case B; u-an examines case A
// and u-an2 case B.
const (
	uSA, uLM, uAU, uTL = "u-sa", "u-lm", "u-au", "u-tl"
	uIO, uIO2          = "u-io", "u-io2"
	uAN, uAN2          = "u-an", "u-an2"
)

const (
	caseA, caseB, noCase = "311/2026", "412/2026", "999/2026"
	offenceA             = "Cheating by personation"
	offenceB             = "Sextortion by video call"
	custodian            = "Custodian Meera Nair" // received_by at acceptance
	devicePIN            = "PIN-73914-XQ7"
	// FIPS 180-2 A.1 and B.1: SHA-256("abc") and SHA-256("abcdbcdec...nopq").
	shaABC     = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	textABCD   = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"
	shaABCD    = "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1"
	textReport = "The quick brown fox jumps over the lazy dog"
	// `printf %s 'The quick brown fox jumps over the lazy dog' | sha256sum`
	shaReport = "d7a8fbb307d7809469ca9abcb0082e4f8d5651e46d3cdb762d02d0bf37c9e592"
)

const caseC, caseD = "501/2026", "502/2026" // waiting for receipt by u-an; waiting for return to u-io

type officerID struct {
	id, name string
	role     auth.Role
	key      *ecdsa.PrivateKey
	der      []byte
}

type world struct {
	t          *testing.T
	ctx        context.Context
	url        string
	super, app *sql.DB
	now        time.Time // the clock of the server
	dir        string    // the storage folder
	store      *storage.Store
	parts      *partial.Store
	lockKey    secrets.Key
	auditor    *ecdsa.PrivateKey
	lists      *auth.RevocationLists
	roots      *x509.CertPool
	caKey      *ecdsa.PrivateKey
	ca         *x509.Certificate
	crl        []byte
	officers   map[string]*officerID
	logins     map[string]*login
	h          http.Handler
	whole      *testing.T    // the test that made the world
	audited    *auditedWorld // see oneAuditor
	auditedH   http.Handler
}

func newKeyPair(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func lockKeyFile(t *testing.T) secrets.Key {
	t.Helper()
	p := filepath.Join(t.TempDir(), "lock.key")
	b := make([]byte, 32)
	rand.Read(b)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	k, err := secrets.LoadKey(p)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return newWorldAt(t, time.Now().UTC().Truncate(time.Second))
}

// newWorldAt is newWorld with the clock of the server, and so the certificates and the list, starting at start.
func newWorldAt(t *testing.T, start time.Time) *world {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	w := &world{t: t, whole: t, ctx: context.Background(), url: u, super: super, app: app,
		now: start, dir: t.TempDir(), lockKey: lockKeyFile(t),
		auditor: newKeyPair(t), lists: &auth.RevocationLists{DB: app}, caKey: newKeyPair(t),
		officers: map[string]*officerID{}, logins: map[string]*login{}}
	w.store = &storage.Store{Dir: w.dir, DB: app}
	w.parts = &partial.Store{Dir: t.TempDir()}

	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "API Test Root"},
		NotBefore: w.now.Add(-24 * time.Hour), NotAfter: w.now.Add(1000 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, w.caKey.Public(), w.caKey)
	if err != nil {
		t.Fatal(err)
	}
	if w.ca, err = x509.ParseCertificate(der); err != nil {
		t.Fatal(err)
	}
	w.roots = x509.NewCertPool()
	w.roots.AddCert(w.ca)
	w.crl, err = x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1),
		ThisUpdate: w.now.Add(-time.Hour), NextUpdate: w.now.Add(30 * 24 * time.Hour)}, w.ca, w.caKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.lists.Store(w.ctx, w.crl); err != nil {
		t.Fatal(err)
	}

	for i, o := range []officerID{
		{id: uSA, name: "Super Admin Sen", role: auth.SuperAdmin},
		{id: uLM, name: "Manager Meera", role: auth.LabManager},
		{id: uAU, name: "Auditor Anand", role: auth.Auditor},
		{id: uIO, name: "Inspector Sharma", role: auth.IO},
		{id: uIO2, name: "Inspector Iyer", role: auth.IO},
		{id: uTL, name: "Lead Thomas", role: auth.TeamLead},
		{id: uAN, name: "Analyst Rao", role: auth.Analyst},
		{id: uAN2, name: "Analyst Das", role: auth.Analyst},
	} {
		o := o
		o.key = newKeyPair(t)
		leaf := &x509.Certificate{SerialNumber: big.NewInt(int64(100 + i)), Subject: pkix.Name{CommonName: o.name},
			NotBefore: tpl.NotBefore, NotAfter: tpl.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
		if o.der, err = x509.CreateCertificate(rand.Reader, leaf, w.ca, o.key.Public(), w.caKey); err != nil {
			t.Fatal(err)
		}
		w.officers[o.id] = &o
	}
	// The installation blocks, then each other user by the two-person change.
	p1 := w.userBlock("user.proposed", uSA, w.userRecord(uSA))
	p2 := w.userBlock("user.proposed", uLM, w.userRecord(uLM))
	p3 := w.userBlock("user.proposed", uSA, w.userRecord(uAU))
	w.userBlock("user.confirmed", uLM, map[string]any{"proposal": p3})
	w.userBlock("user.confirmed", uAU, map[string]any{"proposal": p1})
	w.userBlock("user.confirmed", uAU, map[string]any{"proposal": p2})
	for _, id := range []string{uIO, uIO2, uTL, uAN, uAN2} {
		p := w.userBlock("user.proposed", uSA, w.userRecord(id))
		w.userBlock("user.confirmed", uLM, map[string]any{"proposal": p})
	}
	for text, want := range map[string]string{"abc": shaABC, textABCD: shaABCD, textReport: shaReport} {
		f, err := w.store.Put(w.ctx, strings.NewReader(text), "application/pdf", 1<<20, w.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := hex.EncodeToString(f.SHA256[:]); got != want {
			t.Fatalf("stored %s, want %s", got, want)
		}
	}
	w.serve(w.config())
	return w
}

// config is the configuration of the server under test. Uploads are limited to 1 MiB here.
func (w *world) config() api.Config {
	return api.Config{DB: w.app, Roots: w.roots, Origin: origin, Now: func() time.Time { return w.now },
		Files: w.store, Parts: w.parts, MaxUpload: 1 << 20, LockKey: w.lockKey, AuditorKey: &w.auditor.PublicKey}
}

func (w *world) serve(cfg api.Config) {
	w.t.Helper()
	h, err := api.New(api.Routes(cfg), auth.Sessions{DB: cfg.DB})
	if err != nil {
		w.t.Fatal(err)
	}
	w.h = h
}

func (w *world) advance(d time.Duration) { w.now = w.now.Add(d) }

// ---- signing

func (w *world) signature(by string, msg []byte) []byte {
	w.t.Helper()
	d := sha256.Sum256(msg)
	sig, err := ecdsa.SignASN1(rand.Reader, w.officers[by].key, d[:])
	if err != nil {
		w.t.Fatal(err)
	}
	return sig
}

func (w *world) chain(by string) [][]byte { return [][]byte{w.officers[by].der, w.ca.Raw} }

func (w *world) content(who, caseRef, action string, data map[string]any) []byte {
	w.t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		w.t.Fatal(err)
	}
	c, err := ledger.Content{Action: action, Actor: who, Case: caseRef, Data: data, ID: id,
		Role: string(w.officers[who].role), Time: w.now}.Bytes()
	if err != nil {
		w.t.Fatal(err)
	}
	return c
}

// signed is content signed by each of the signers in order; the first is the actor.
func (w *world) signed(caseRef, action string, data map[string]any, signers ...string) ledger.Signed {
	w.t.Helper()
	c := w.content(signers[0], caseRef, action, data)
	s := ledger.Signed{Content: c}
	crl := sha256.Sum256(w.crl)
	for _, by := range signers {
		var certs []string
		for _, der := range w.chain(by) {
			certs = append(certs, base64.StdEncoding.EncodeToString(der))
		}
		s.Signatures = append(s.Signatures, ledger.Signature{By: by, Certs: certs,
			CRLs: []string{hex.EncodeToString(crl[:])}, Sig: base64.StdEncoding.EncodeToString(w.signature(by, c))})
	}
	return s
}

func (w *world) userRecord(id string) map[string]any {
	o := w.officers[id]
	sum := sha256.Sum256(o.der)
	return map[string]any{"user_id": id, "name": o.name, "role": string(o.role),
		"cert_sha256": hex.EncodeToString(sum[:]), "active": true}
}

// userBlock saves one user action and returns its one-time ID.
func (w *world) userBlock(action, who string, data map[string]any) string {
	w.t.Helper()
	s := w.signed("", action, data, who)
	if _, err := users.Save(w.ctx, w.app, s, w.now, w.roots, w.lists); err != nil {
		w.t.Fatalf("%s by %s: %v", action, who, err)
	}
	_, id, err := ledger.ReadContent(s.Content)
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}

// ---- case records, made the way the server makes them

func photo(sha string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": sha} }

func conditionOf(sha string) map[string]any {
	return map[string]any{"power": "off", "isolation": "shielded_bag", "battery": int64(40),
		"sim_present": true, "card_present": false, "photographs": []any{photo(sha)}}
}

// istDate is a date in IST, some days from the server's clock.
func (w *world) istDate(days int) string {
	return w.now.In(time.FixedZone("IST", 5*3600+1800)).AddDate(0, 0, days).Format("2006-01-02")
}

type caseOpts struct {
	offence, priority, due, photo string
	lock                          bool // item M-1 holds a lock PIN
}

// registration is the data of case.registered: two devices, M-1 and M-2.
func (w *world) registration(o caseOpts) map[string]any {
	if o.offence == "" {
		o.offence = offenceA
	}
	if o.priority == "" {
		o.priority = "urgent"
	}
	if o.photo == "" {
		o.photo = shaABC
	}
	if o.due == "" {
		o.due = w.istDate(20)
	}
	item := func(mark, typ, seal string) map[string]any {
		return map[string]any{"mark": mark, "type": typ, "seal_no": seal,
			"seized_at": w.now.Add(-48 * time.Hour).Format(time.RFC3339), "seized_place": "Residence", "seized_by": "SI R. Kumar",
			"make": "Acme", "model": "X1-" + mark, "serial_no": "SN-" + mark, "colour": "grey",
			"type_fields": map[string]any{}, "condition_seized": conditionOf(o.photo), "lock_held": false}
	}
	m1 := item("M-1", "mobile", "S-1001")
	m1["imei"] = "490154203237518"
	m1["lock_held"] = o.lock
	return map[string]any{
		"case": map[string]any{
			"registered_on": w.istDate(0), "unit": "Cyber Crime Unit", "offence": o.offence,
			"exam_required":  "Extract chats and call records",
			"fir":            map[string]any{"no": "123/2026", "date": w.istDate(-3)},
			"police_station": "Central PS", "sections": []any{"BNS 318"}, "court": "CJM Court",
			"pending_before_2024_07_01": false, "due_date": o.due, "due_reason": "Court hearing",
			"priority_requested": o.priority, "priority_reason": "Suspect is in custody",
		},
		"documents": []any{map[string]any{"kind": "request_letter", "name": "Request letter.pdf", "sha256": o.photo, "alg": "SHA-256"}},
		"items":     []any{m1, item("M-2", "storage_media", "S-1002")},
	}
}

// register registers a case and, if it holds a lock, seals devicePIN for item M-1.
func (w *world) register(ref, io string, o caseOpts) ledger.Block {
	w.t.Helper()
	b, err := cases.Register(w.ctx, w.app, w.signed(ref, "case.registered", w.registration(o), io), w.now, w.roots, w.lists)
	if err != nil {
		w.t.Fatalf("register %s: %v", ref, err)
	}
	if o.lock {
		if err := secrets.Seal(w.ctx, w.app, w.lockKey, ref, "M-1", b.N, []byte(devicePIN)); err != nil {
			w.t.Fatalf("seal: %v", err)
		}
	}
	return b
}

func (w *world) apply(ref, action string, data map[string]any, signers ...string) ledger.Block {
	w.t.Helper()
	b, err := workflow.Apply(w.ctx, w.app, w.signed(ref, action, data, signers...), w.now, w.roots, w.lists)
	if err != nil {
		w.t.Fatalf("%s on %s by %v: %v", action, ref, signers, err)
	}
	return b
}

func acceptance(priority, photoSHA string) map[string]any {
	arrive := func(m string) any {
		return map[string]any{"mark": m, "condition_arrived": conditionOf(photoSHA)}
	}
	return map[string]any{
		"checks":         map[string]any{"seals_intact": true, "documents_present": true, "condition_as_described": true},
		"handed_over_by": map[string]any{"name": "SI Ravi Kumar"},
		"received_by":    map[string]any{"name": custodian},
		"priority":       priority,
		"items":          []any{arrive("M-1"), arrive("M-2")},
	}
}

func (w *world) accept(ref, priority string) ledger.Block {
	w.t.Helper()
	return w.apply(ref, "case.accepted", acceptance(priority, shaABC), uLM)
}

// assignment gives M-1 to m1 and M-2 to m2; an empty analyst leaves the item out.
func assignment(m1, m2 string) map[string]any {
	marks, as := []any{}, []any{}
	for mark, a := range map[string]string{"M-1": m1, "M-2": m2} {
		if a != "" {
			marks = append(marks, mark)
			as = append(as, map[string]any{"mark": mark, "analyst": a})
		}
	}
	return map[string]any{"items": marks, "assignments": as}
}

func (w *world) assign(ref, m1, m2 string) {
	w.t.Helper()
	w.apply(ref, "items.assigned", assignment(m1, m2), uTL)
}

var sealOf = map[string]string{"M-1": "S-1001", "M-2": "S-1002"}

func receiptOf(mark string) map[string]any {
	return map[string]any{"items": []any{mark}, "handed_over_by": map[string]any{"name": custodian},
		"receipts": []any{map[string]any{"mark": mark,
			"seal": map[string]any{"intact": true, "seen": sealOf[mark], "registered": sealOf[mark]}}}}
}

func (w *world) receive(ref, mark, analyst string) {
	w.t.Helper()
	w.apply(ref, "items.received", receiptOf(mark), analyst)
}

// examine takes a device from assigned to a signed report.
func (w *world) examine(ref, mark, analyst string) {
	w.t.Helper()
	w.receive(ref, mark, analyst)
	w.apply(ref, "item.imaged", map[string]any{"items": []any{mark}, "imaged": photo(shaABC), "verified": photo(shaABC)}, analyst)
	w.apply(ref, "report.signed", map[string]any{"items": []any{mark}, "reports": []any{map[string]any{
		"mark": mark, "report": photo(shaReport), "log": photo(shaABCD), "tool": "Cellebrite", "tool_version": "7.6"}}}, analyst)
}

func releaseList() map[string]any {
	return map[string]any{"items": []any{
		map[string]any{"mark": "M-1", "report": photo(shaReport)},
		map[string]any{"mark": "M-2", "report": photo(shaReport)},
	}}
}

// toFinalReview registers, accepts, assigns both items to u-an, and has them reported and approved.
func (w *world) toFinalReview(ref, io string) {
	w.t.Helper()
	w.register(ref, io, caseOpts{})
	w.accept(ref, "urgent")
	w.assign(ref, uAN, uAN)
	w.examine(ref, "M-1", uAN)
	w.examine(ref, "M-2", uAN)
	w.apply(ref, "review.approved", releaseList(), uTL)
}

func (w *world) release(ref string) ledger.Block {
	w.t.Helper()
	return w.apply(ref, "report.released", releaseList(), uLM)
}

func (w *world) reseal(ref, mark, seal, analyst string) {
	w.t.Helper()
	w.apply(ref, "items.resealed", map[string]any{"items": []any{mark}, "reseals": []any{map[string]any{
		"mark": mark, "new_seal_no": seal, "seal_impression": photo(shaABCD),
		"condition_resealed": conditionOf(shaABC)}}}, analyst)
}

// sessionBlock saves a session action of who, from a sign-in made for it.
func (w *world) sessionBlock(ref, action, who string, data map[string]any) ledger.Block {
	w.t.Helper()
	_, sess, err := auth.Sessions{DB: w.app}.Create(w.ctx, who, addrA, w.now)
	if err != nil {
		w.t.Fatal(err)
	}
	b, err := workflow.Apply(w.ctx, w.app, ledger.Signed{Content: w.content(who, ref, action, data), Session: sess.SignInNo},
		w.now, w.roots, w.lists)
	if err != nil {
		w.t.Fatalf("%s on %s: %v", action, ref, err)
	}
	return b
}

// hold puts the case on hold, as the Auditor will (M6). The workflow only reads the block.
func (w *world) hold(ref string) {
	w.t.Helper()
	_, err := ledger.AppendChecked(w.ctx, w.app, w.signed(ref, "hold.placed", map[string]any{"alert_no": "A-0001"}, uAU), w.now,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil })
	if err != nil {
		w.t.Fatalf("hold: %v", err)
	}
}

// ---- HTTP

// as is the signed-in session of an officer, made on first use.
func (w *world) as(who string) *login {
	w.t.Helper()
	if l := w.logins[who]; l != nil {
		return l
	}
	tok, sess, err := auth.Sessions{DB: w.app}.Create(w.ctx, who, addrA, w.now)
	if err != nil {
		w.t.Fatal(err)
	}
	w.logins[who] = &login{tok, sess}
	return w.logins[who]
}

// request is a request of the system's own pages: the cookie, the CSRF token and the Origin.
func request(l *login, method, path, contentType string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, path, body)
	r.RemoteAddr = addrA + ":40000"
	r.Header.Set("Origin", origin)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if l != nil {
		r.AddCookie(&http.Cookie{Name: api.CookieName, Value: l.token})
		if isWrite(method) {
			r.Header.Set("X-CSRF-Token", l.sess.CSRF)
		}
	}
	return r
}

func (w *world) serveReq(r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	return rec
}

// call sends one request of who. body is nil, []byte (sent as it is) or a value sent as JSON.
func (w *world) call(who, method, path string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	var l *login
	if who != "" {
		l = w.as(who)
	}
	var reader io.Reader
	typ := ""
	switch b := body.(type) {
	case nil:
	case []byte:
		reader, typ = bytes.NewReader(b), "application/json"
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			w.t.Fatal(err)
		}
		reader, typ = bytes.NewReader(raw), "application/json"
	}
	return w.serveReq(request(l, method, path, typ, reader))
}

// json wants status 200 and a JSON answer, which it reads into out.
func (w *world) json(rec *httptest.ResponseRecorder, out any, what string) {
	w.t.Helper()
	if rec.Code != http.StatusOK {
		w.t.Fatalf("%s: status %d %q (%s), want 200", what, rec.Code, rec.Body, rec.Header().Get("Cms-Error"))
	}
	// api.ts treats any other content type as "not found".
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		w.t.Fatalf("%s: Content-Type %q, want application/json", what, ct)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		w.t.Fatalf("%s: %v", what, err)
	}
}

func (w *world) get(who, path, what string, out any) {
	w.t.Helper()
	w.json(w.call(who, "GET", path, nil), out, what)
}

var internals = regexp.MustCompile(`(?i)pgx|sqlstate|\bsql\b|postgres|goroutine|panic|/tmp/|\.go:|(workflow|ledger|cases|auth|storage|secrets|api):`)

// wantError wants a refusal with this status and stable code, in plain words only.
func (w *world) wantError(rec *httptest.ResponseRecorder, status int, code, what string) {
	w.t.Helper()
	body := rec.Body.String()
	if rec.Code != status || rec.Header().Get("Cms-Error") != code {
		w.t.Fatalf("%s: status %d, code %q, body %q; want %d %q", what, rec.Code, rec.Header().Get("Cms-Error"), body, status, code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		w.t.Errorf("%s: Content-Type %q, want text/plain", what, ct)
	}
	if strings.TrimSpace(body) == "" || internals.MatchString(body) {
		w.t.Errorf("%s: body %q, want plain words and nothing internal", what, body)
	}
}

func (w *world) count(query string, args ...any) (n int) {
	w.t.Helper()
	if err := w.super.QueryRow(query, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", query, err)
	}
	return n
}

func (w *world) blocks() int { return w.count(`SELECT count(*) FROM ledger_blocks`) }

// audit returns the queued audit events, oldest first.
func (w *world) audit() []map[string]string {
	w.t.Helper()
	rows, err := w.app.Query(`SELECT event FROM audit_queue ORDER BY id`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]string
	for rows.Next() {
		var b []byte
		m := map[string]string{}
		if err := rows.Scan(&b); err != nil {
			w.t.Fatal(err)
		}
		if err := json.Unmarshal(b, &m); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

// multipartBody is what api.ts uploadFile sends, with the file's media type.
func multipartBody(t *testing.T, name, mediaType string, data []byte, fields map[string]string) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	h.Set("Content-Type", mediaType)
	for k, v := range fields {
		if err := m.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	p, err := m.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	p.Write(data)
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	return m.FormDataContentType(), buf.Bytes()
}

func draftOf(w *world, ref string) map[string]any {
	d := w.registration(caseOpts{})
	d["case_ref"] = ref
	return d
}

// newDraft creates a draft of io over HTTP and returns its ID.
func (w *world) newDraft(io string, body any) string {
	w.t.Helper()
	var out struct{ ID string }
	w.json(w.call(io, "POST", "/api/drafts", body), &out, "new draft of "+io)
	if out.ID == "" {
		w.t.Fatal("new draft: no id")
	}
	return out.ID
}

func q(caseRef string) string { return "?case=" + url.QueryEscape(caseRef) }
