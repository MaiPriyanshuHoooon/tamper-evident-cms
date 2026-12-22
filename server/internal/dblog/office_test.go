package dblog_test

// The ordinary work of the running system, by the real code, on a PostgreSQL
// that logs: the web API (installation, account set-up, sign-in, uploads,
// drafts, registration, the steps of a case, a correction, opening a case), the
// user changes, the block feed and the nightly backup. None of it may raise an
// alert (FR-ALR-02, D-50).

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
	"encoding/base32"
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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	webOrigin = "https://cms.test"
	passWord  = "Sup3r-Secret-Pw!"
)

// A case is numbered in the year of its registration, in IST.
var (
	ist     = time.FixedZone("IST", 5*3600+1800)
	caseRef = "311/" + time.Now().In(ist).Format("2006")
)

type staff struct {
	id, name string
	role     auth.Role
	key      *ecdsa.PrivateKey
	der      []byte
}

type webSession struct {
	cookie *http.Cookie
	csrf   string
}

type office struct {
	t        *testing.T
	s        *site
	app      *sql.DB // as cms-server signs in
	h        http.Handler
	roots    *x509.CertPool
	caDER    []byte
	list     []byte
	lists    *auth.RevocationLists
	staff    map[string]*staff
	sessions map[string]webSession
}

func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

func ecKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newOffice is the main server as installed: a test CA, one DSC for each
// officer, the revocation list on both servers, and the web API as cms_app.
func newOffice(t *testing.T, c *cluster) *office {
	t.Helper()
	ctx := context.Background()
	s := nowSite(t, c.logs)
	o := &office{t: t, s: s, app: c.open(t, c.socket("cms_app", "cms")), roots: x509.NewCertPool(),
		staff: map[string]*staff{}, sessions: map[string]webSession{}}
	caKey := ecKey(t)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Office Root"},
		NotBefore: now().Add(-24 * time.Hour), NotAfter: now().Add(1000 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	var err error
	if o.caDER, err = x509.CreateCertificate(rand.Reader, tpl, tpl, caKey.Public(), caKey); err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(o.caDER)
	if err != nil {
		t.Fatal(err)
	}
	o.roots.AddCert(ca)
	if o.list, err = x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1),
		ThisUpdate: now().Add(-time.Hour), NextUpdate: now().Add(30 * 24 * time.Hour)}, ca, caKey); err != nil {
		t.Fatal(err)
	}
	for i, m := range []staff{
		{id: "u-sa", name: "Super Admin Sen", role: auth.SuperAdmin},
		{id: "u-lm", name: "Manager Meera", role: auth.LabManager},
		{id: "u-au", name: "Auditor Anand", role: auth.Auditor},
		{id: "u-io", name: "Inspector Sharma", role: auth.IO},
		{id: "u-tl", name: "Lead Thomas", role: auth.TeamLead},
		{id: "u-an", name: "Analyst Rao", role: auth.Analyst},
	} {
		m := m
		m.key = ecKey(t)
		leaf := &x509.Certificate{SerialNumber: big.NewInt(int64(100 + i)), Subject: pkix.Name{CommonName: m.name},
			NotBefore: tpl.NotBefore, NotAfter: tpl.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
		if m.der, err = x509.CreateCertificate(rand.Reader, leaf, ca, m.key.Public(), caKey); err != nil {
			t.Fatal(err)
		}
		o.staff[m.id] = &m
	}
	o.lists = &auth.RevocationLists{DB: o.app}
	if _, err := o.lists.Store(ctx, o.list); err != nil {
		t.Fatal(err)
	}
	// The Auditor trusts the same root, so that the block feed works.
	audittest.StoreList(t, s.admin, o.list)
	a := auditor.New(s.svc, s.key, s.clk.Now, o.roots)
	a.LogRules = s.aud.LogRules
	s.aud = a

	keyFile := filepath.Join(t.TempDir(), "lock.key")
	raw := make([]byte, 32)
	rand.Read(raw)
	writeFile(t, keyFile, raw)
	lockKey, err := secrets.LoadKey(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	cfg := api.Config{DB: o.app, Roots: o.roots, Origin: webOrigin, Now: now, Secrets: auth.Secrets{Key: [32]byte{7}},
		Files: &storage.Store{Dir: t.TempDir(), DB: o.app}, MaxUpload: 1 << 20, LockKey: lockKey, AuditorKey: s.key.Public()}
	if o.h, err = api.New(slices.Concat(api.Routes(cfg), api.SetupRoutes(cfg)), auth.Sessions{DB: o.app}); err != nil {
		t.Fatal(err)
	}
	return o
}

func (o *office) chain(who string) [][]byte { return [][]byte{o.staff[who].der, o.caDER} }

func (o *office) sign(who string, msg []byte) []byte {
	o.t.Helper()
	d := sha256.Sum256(msg)
	sig, err := ecdsa.SignASN1(rand.Reader, o.staff[who].key, d[:])
	if err != nil {
		o.t.Fatal(err)
	}
	return sig
}

// send is one request of a page; who "" has no session. It wants status 200 or
// 204 and reads a JSON answer into out.
func (o *office) send(who, method, path, contentType string, body []byte, out any) *http.Response {
	o.t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	r := httptest.NewRequest(method, path, reader)
	r.RemoteAddr = "10.0.0.5:40000"
	r.Header.Set("Origin", webOrigin)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if who != "" {
		l := o.session(who)
		r.AddCookie(l.cookie)
		r.Header.Set("X-CSRF-Token", l.csrf)
	}
	rec := httptest.NewRecorder()
	o.h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
		o.t.Fatalf("%s %s by %q: %d %s", method, path, who, rec.Code, rec.Body)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			o.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return rec.Result()
}

func (o *office) json(who, method, path string, body, out any) *http.Response {
	o.t.Helper()
	var raw []byte
	contentType := ""
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			o.t.Fatal(err)
		}
		contentType = "application/json"
	}
	return o.send(who, method, path, contentType, raw, out)
}

// session is the session of an officer, made as sign-in makes it.
func (o *office) session(who string) webSession {
	o.t.Helper()
	if l, ok := o.sessions[who]; ok {
		return l
	}
	token, sess, err := auth.Sessions{DB: o.app}.Create(context.Background(), who, "10.0.0.5", time.Now())
	if err != nil {
		o.t.Fatal(err)
	}
	o.sessions[who] = webSession{&http.Cookie{Name: api.CookieName, Value: token}, sess.CSRF}
	return o.sessions[who]
}

type prepared struct {
	ID      string `json:"id"`
	Content []byte `json:"content"`
}

// install makes the first three users through the installation pages.
func (o *office) install() {
	o.t.Helper()
	step := func(who string, form map[string]any) {
		var p prepared
		o.json("", "POST", "/api/setup/installation/prepare", form, &p)
		o.json("", "POST", "/api/setup/installation/commit",
			map[string]any{"id": p.ID, "chain": o.chain(who), "signature": o.sign(who, p.Content)}, nil)
	}
	proposals := map[string]string{}
	for _, v := range [][2]string{{"u-sa", "u-sa"}, {"u-lm", "u-lm"}, {"u-sa", "u-au"}} {
		actor, subject := o.staff[v[0]], o.staff[v[1]]
		step(actor.id, map[string]any{"action": "user.proposed", "actor": actor.id, "role": string(actor.role),
			"record": map[string]any{"user_id": subject.id, "name": subject.name, "role": string(subject.role),
				"chain": o.chain(subject.id)}})
		var state struct {
			Proposals []struct {
				ID     string `json:"id"`
				UserID string `json:"user_id"`
			} `json:"proposals"`
		}
		o.json("", "GET", "/api/setup/installation", nil, &state)
		for _, p := range state.Proposals {
			proposals[p.UserID] = p.ID
		}
	}
	for _, v := range [][2]string{{"u-lm", "u-au"}, {"u-au", "u-sa"}, {"u-au", "u-lm"}} {
		actor := o.staff[v[0]]
		step(actor.id, map[string]any{"action": "user.confirmed", "actor": actor.id, "role": string(actor.role),
			"proposal": proposals[v[1]]})
	}
}

// signed is a signed action for the packages that the web API does not reach.
func (o *office) signed(who, action string, data map[string]any) (ledger.Signed, string) {
	o.t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		o.t.Fatal(err)
	}
	content, err := ledger.Content{Action: action, Actor: who, Data: data, ID: id, Role: string(o.staff[who].role),
		Time: now()}.Bytes()
	if err != nil {
		o.t.Fatal(err)
	}
	sum := sha256.Sum256(o.list)
	s := ledger.Signature{By: who, CRLs: []string{hex.EncodeToString(sum[:])},
		Sig: base64.StdEncoding.EncodeToString(o.sign(who, content))}
	for _, der := range o.chain(who) {
		s.Certs = append(s.Certs, base64.StdEncoding.EncodeToString(der))
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{s}}, id
}

// userChange is a proposal by the Super Admin and its confirmation.
func (o *office) userChange(who, name string) {
	o.t.Helper()
	m := o.staff[who]
	sum := sha256.Sum256(m.der)
	save := func(by, action string, data map[string]any) string {
		s, id := o.signed(by, action, data)
		if _, err := users.Save(context.Background(), o.app, s, now(), o.roots, o.lists); err != nil {
			o.t.Fatalf("%s by %s: %v", action, by, err)
		}
		return id
	}
	p := save("u-sa", "user.proposed", map[string]any{"user_id": who, "name": name, "role": string(m.role),
		"cert_sha256": hex.EncodeToString(sum[:]), "active": true})
	save("u-lm", "user.confirmed", map[string]any{"proposal": p})
}

// setUpAccount sets a password and authenticator through the pages, then signs
// in and out.
func (o *office) setUpAccount(who string) {
	o.t.Helper()
	challenge := func(path string) (id string, raw []byte) {
		var c struct {
			ID        string `json:"id"`
			Challenge []byte `json:"challenge"`
		}
		o.json("", "POST", path, nil, &c)
		return c.ID, c.Challenge
	}
	id, raw := challenge("/api/setup/challenge")
	var begun struct {
		SetupID string `json:"setup_id"`
		Secret  string `json:"secret"`
	}
	o.json("", "POST", "/api/setup/account", map[string]any{"id": id, "user_id": who, "password": passWord,
		"chain": o.chain(who), "signature": o.sign(who, raw)}, &begun)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(begun.Secret)
	if err != nil {
		o.t.Fatal(err)
	}
	o.json("", "POST", "/api/setup/account/confirm",
		map[string]any{"setup_id": begun.SetupID, "otp": auth.TOTPCode(secret, time.Now())}, nil)

	id, raw = challenge("/api/sign-in/challenge")
	res := o.json("", "POST", "/api/sign-in", map[string]any{"id": id, "user_id": who, "password": passWord,
		"otp": auth.TOTPCode(secret, time.Now().Add(30*time.Second)), "chain": o.chain(who), "signature": o.sign(who, raw)}, nil)
	cookies := res.Cookies()
	if len(cookies) != 1 {
		o.t.Fatalf("sign-in: %d cookies", len(cookies))
	}
	o.sessions[who] = webSession{cookie: cookies[0]}
	var me map[string]string
	o.json(who, "GET", "/api/me", nil, &me)
	o.sessions[who] = webSession{cookies[0], me["csrf_token"]}
	o.json(who, "POST", "/api/sign-out", nil, nil)
	delete(o.sessions, who)
}

// upload stores one file and returns its fingerprint.
func (o *office) upload(who, content string) string {
	o.t.Helper()
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="a.pdf"`)
	h.Set("Content-Type", "application/pdf")
	p, err := m.CreatePart(h)
	if err != nil {
		o.t.Fatal(err)
	}
	p.Write([]byte(content))
	if err := m.Close(); err != nil {
		o.t.Fatal(err)
	}
	o.send(who, "POST", "/api/files", m.FormDataContentType(), buf.Bytes(), nil)
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// act prepares, signs and commits one action of a case, and returns its block.
func (o *office) act(who, action string, data any) int64 {
	o.t.Helper()
	p := o.prepare(who, action, data)
	var out struct {
		Blocks []struct{ Block int64 }
	}
	o.json(who, "POST", "/api/actions/commit", map[string]any{"actions": []any{
		map[string]any{"id": p.ID, "chain": o.chain(who), "signature": o.sign(who, p.Content)}}}, &out)
	return out.Blocks[0].Block
}

func (o *office) prepare(who, action string, data any) (p prepared) {
	o.t.Helper()
	o.json(who, "POST", "/api/actions/prepare", map[string]any{"action": action, "case_ref": caseRef, "data": data}, &p)
	return p
}

func registration(photo string) map[string]any {
	date := func(days int) string { return time.Now().In(ist).AddDate(0, 0, days).Format("2006-01-02") }
	return map[string]any{
		"case": map[string]any{
			"registered_on": date(0), "unit": "Cyber Crime Unit", "offence": "Cheating by personation",
			"exam_required": "Extract chats", "fir": map[string]any{"no": "123/2026", "date": date(-3)},
			"police_station": "Central PS", "sections": []any{"BNS 318"}, "court": "CJM Court",
			"pending_before_2024_07_01": false, "due_date": date(20), "due_reason": "Court hearing",
			"priority_requested": "urgent", "priority_reason": "Suspect is in custody",
		},
		"documents": []any{map[string]any{"kind": "request_letter", "name": "Request letter.pdf", "sha256": photo, "alg": "SHA-256"}},
		"items": []any{map[string]any{"mark": "M-1", "type": "mobile", "seal_no": "S-1001",
			"seized_at": now().Add(-48 * time.Hour).Format(time.RFC3339), "seized_place": "Residence", "seized_by": "SI Kumar",
			"make": "Acme", "model": "X1", "serial_no": "SN-1", "imei": "490154203237518", "colour": "grey",
			"type_fields": map[string]any{}, "condition_seized": audittest.Condition(photo), "lock_held": true}},
	}
}

// work is one working day. It leaves the case 311/2026 with its item received
// and its registration corrected.
func (o *office) work() {
	o.t.Helper()
	ctx := context.Background()
	o.install()
	for _, who := range []string{"u-io", "u-tl", "u-an"} {
		o.userChange(who, o.staff[who].name)
	}
	o.userChange("u-an", "Analyst Rao Iyer") // a change of a record that exists
	o.setUpAccount("u-io")

	photo := o.upload("u-io", "abc")
	data := registration(photo)
	draft := map[string]any{"case_ref": caseRef, "case": data["case"], "documents": data["documents"], "items": data["items"]}
	var d struct{ ID string }
	o.json("u-io", "POST", "/api/drafts", draft, &d)
	o.json("u-io", "PUT", "/api/drafts/"+d.ID, draft, nil)
	o.json("u-io", "PUT", "/api/drafts/"+d.ID+"/items/M-1/lock", map[string]any{"kind": "pin", "value": "4711"}, nil)
	registered := o.act("u-io", "case.registered", data)

	o.act("u-lm", "case.accepted", map[string]any{
		"checks":         map[string]any{"seals_intact": true, "documents_present": true, "condition_as_described": true},
		"handed_over_by": map[string]any{"name": "SI Ravi Kumar"}, "received_by": map[string]any{"name": "Meera Nair"},
		"priority": "urgent", "items": []any{map[string]any{"mark": "M-1", "condition_arrived": audittest.Condition(photo)}}})
	o.act("u-tl", "items.assigned", map[string]any{"items": []any{"M-1"},
		"assignments": []any{map[string]any{"mark": "M-1", "analyst": "u-an"}}})
	o.act("u-an", "items.received", map[string]any{"items": []any{"M-1"}, "handed_over_by": map[string]any{"name": "Meera Nair"},
		"receipts": []any{map[string]any{"mark": "M-1", "seal": map[string]any{"intact": true, "seen": "S-1001", "registered": "S-1001"}}}})
	reveal := o.prepare("u-an", "secret.revealed", map[string]any{"items": []any{"M-1"}})
	o.json("u-an", "POST", "/api/actions/"+reveal.ID+"/reveal",
		map[string]any{"chain": o.chain("u-an"), "signature": o.sign("u-an", reveal.Content)}, nil)
	o.act("u-io", "record.corrected", map[string]any{"block": registered, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "offence", "value": "Cheating"}, map[string]any{"mark": "M-1", "field": "colour", "value": "black"}}})

	// Opening the case: the check with its temporary tables, before and after
	// the Auditor's receipts.
	o.json("u-lm", "GET", "/api/cases/timeline?case="+url.QueryEscape(caseRef), nil, nil)
	o.json("u-lm", "GET", "/api/dashboard", nil, nil)
	o.json("u-sa", "GET", "/api/users", nil, nil)
	sender, err := feed.New(o.app, o.s.ts.URL, feed.ClientTLS(o.s.main.TLS, o.s.server.FP), o.s.key.Public(), time.Now)
	if err != nil {
		o.t.Fatal(err)
	}
	if n, err := sender.Send(ctx); err != nil || n == 0 {
		o.t.Fatalf("the block feed sent %d blocks: %v", n, err)
	}
	o.json("u-lm", "GET", "/api/cases/timeline?case="+url.QueryEscape(caseRef), nil, nil)
}

// written fails unless the log held the writes of the work: quiet because they
// were judged, not because none arrived.
func (o *office) written() {
	o.t.Helper()
	for _, start := range []string{"INSERT INTO ledger_blocks", "INSERT INTO cases", "INSERT INTO case_files",
		"INSERT INTO items", "INSERT INTO users", "INSERT INTO item_secrets", "UPDATE cases", "UPDATE items",
		"INSERT INTO sessions", "DELETE FROM sessions", "INSERT INTO audit_queue", "INSERT INTO drafts",
		"DELETE FROM drafts", "INSERT INTO pending_actions", "DELETE FROM pending_actions", "INSERT INTO files",
		"INSERT INTO file_uploads", "INSERT INTO user_secrets", "INSERT INTO receipts", "CREATE TEMPORARY TABLE cases"} {
		var n int
		if err := o.s.admin.QueryRow(`SELECT count(*) FROM db_log WHERE account = 'cms_app'
			AND regexp_replace(command, '\s+', ' ', 'g') ILIKE $1`, "%"+start+"%").Scan(&n); err != nil || n == 0 {
			o.t.Errorf("the log has no %q: %d (%v)", start, n, err)
		}
	}
}

func TestLiveAlert_OrdinaryWorkOfTheServerIsQuiet_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	o := newOffice(t, c)
	o.work()
	c.stop(t)
	o.s.forward()
	o.s.overdue()
	o.s.wantAlerts(0, "after a day of ordinary work")
	o.written()
}

// D-50: the person who has the password of cms_app, names the tool as the server
// is named, and changes a record and changes it back. The comparison sees
// nothing; the log must.
func TestLiveAlert_ChangedAndChangedBackWithARenamedTool_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	o := newOffice(t, c)
	o.work()
	record := func() (v string) {
		t.Helper()
		if err := o.app.QueryRow(`SELECT c::text FROM cases c WHERE case_ref = $1`, caseRef).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	before := record()
	o.s.send(c)
	o.s.wantAlerts(0, "before")

	c.run(t, byHand(program(c.socket("cms_app", "cms"), "cms-server")),
		`UPDATE cases SET offence = 'Theft' WHERE case_ref = '`+caseRef+`'`,
		`UPDATE cases SET offence = 'Cheating' WHERE case_ref = '`+caseRef+`'`)
	if after := record(); after != before {
		t.Fatalf("the record was not changed back:\n%s\n%s", before, after)
	}
	o.s.send(c)
	o.s.overdue()
	a := o.s.oneAlert("cms_app", "[local]")
	if !strings.Contains(commands(a.Lines), "UPDATE cases") {
		t.Errorf("the alert does not hold the change: %q", commands(a.Lines))
	}
}

// The nightly backup, as in the installation guide §13, with the real pg_dump:
// it must finish, and without an alert.
func TestLiveAlert_NightlyBackupIsQuiet_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := nowSite(t, c.logs)
	if err := asPG(t, "pg_dump", c.socket("cms_backup", "cms"), "-Fc", "--exclude-table=public.sessions",
		"--exclude-table=public.once_only", // newCluster's own table, not part of the system
		"-f", filepath.Join(c.dir, "backup")); err != nil {
		t.Fatalf("the backup did not finish: %v", err)
	}
	c.stop(t)
	s.forward()
	s.overdue()
	s.wantAlerts(0, "after the backup")
	var n int
	if err := s.admin.QueryRow(`SELECT count(*) FROM db_log WHERE account = 'cms_backup' AND command ILIKE 'COPY %'`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("the log has no COPY of the backup: %d (%v)", n, err)
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
