// Tests for cms-signer, the signing program on the officer's computer
// (ADR-017; SDS 3.1, 3.7, 5.2, 11; FR-SIG-04, FR-SIG-05, FR-AUTH-05).
//
// The tests act as the two users of the program:
//   - the CMS web page, which calls /v1 from another origin, and
//   - the officer, who uses the program's own window.
//
// Only the outside boundaries are faked: the clock, and the DSC token (with
// real keys and certificates). e2e_test.go uses the real token layer.
//
// Page API (JSON; every []byte is base64). Every call carries the Origin of
// the CMS page. Calls other than pair also carry Authorization: Bearer.
//
//	POST /v1/pair  {challenge}      -> {id}
//	GET  /v1/pair/{id}              -> {state, session, chain, signature}
//	POST /v1/sign  {contents:[...]} -> {id}
//	GET  /v1/sign/{id}              -> {state, signatures:[...], chain}
//	POST /v1/files                  -> {id}
//	GET  /v1/files/{id}             -> {state, name, size, sha256}
//	GET  /v1/files/{id}/content     -> the bytes of the file
//	POST /v1/end
//
// state is "waiting", "cancelled" or "done".
//
// Window: Config.Open receives http://<Addr>/...?key=<secret>. GET of that
// address shows the pending request; with &dir=<folder> it also lists the
// folder for picking. The officer's clicks are form posts to the same address,
// with Origin http://<Addr> and the fields do (confirm, cancel or pick),
// request (the id), pin (only where the page has a field named pin) and path
// (pick: the full path of one file).
package signer_test

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/token"
)

const (
	cmsOrigin = "https://cms.lab.example"
	addr      = "127.0.0.1:47615"
	ownOrigin = "http://" + addr
	pin       = "PIN-839201-zq"
	badPIN    = "PIN-000000-xx"
	holder    = "Inspector P. Rao"
)

// ---- fake token (outside boundary), with real keys ----

type fakeToken struct {
	mu       sync.Mutex
	key      *ecdsa.PrivateKey
	chain    []*x509.Certificate
	present  bool
	unlocked bool
	unlocks  int
	locks    int
	signed   [][]byte // every message given to Sign that was signed
	failSign int      // if > 0, the failSign-th successful-or-not call to Sign fails
	signCall int
}

func newFakeToken(t *testing.T) *fakeToken {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: holder},
		NotBefore:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, crypto.PublicKey(&key.PublicKey), key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeToken{key: key, chain: []*x509.Certificate{cert}, present: true}
}

func (f *fakeToken) Present() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.present, nil
}

func (f *fakeToken) Unlock(p []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unlocks++
	f.unlocked = false
	if !f.present {
		return token.ErrNoToken
	}
	if string(p) != pin {
		return token.ErrWrongPIN
	}
	f.unlocked = true
	return nil
}

func (f *fakeToken) Lock() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locks++
	f.unlocked = false
	return nil
}

func (f *fakeToken) Chain() ([]*x509.Certificate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.present {
		return nil, token.ErrNoToken
	}
	return f.chain, nil
}

func (f *fakeToken) Sign(msg []byte) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.present {
		return nil, token.ErrNoToken
	}
	if !f.unlocked {
		return nil, token.ErrLocked
	}
	f.signCall++
	if f.failSign == f.signCall {
		return nil, errors.New("the token failed")
	}
	d := sha256.Sum256(msg)
	sig, err := ecdsa.SignASN1(rand.Reader, f.key, d[:])
	if err != nil {
		return nil, err
	}
	f.signed = append(f.signed, bytes.Clone(msg))
	return sig, nil
}

func (f *fakeToken) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fakeToken) signatures() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.signed...)
}

func (f *fakeToken) isUnlocked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.unlocked
}

// ---- the program under test ----

type rig struct {
	t      *testing.T
	p      *signer.Program
	tok    *fakeToken
	mu     sync.Mutex
	now    time.Time
	opened []string
	bearer string
}

func (r *rig) clock() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.now
}

// pass moves the clock forward second-hand style: the time changes, then main's
// tick runs.
func (r *rig) pass(d time.Duration) {
	r.t.Helper()
	r.mu.Lock()
	r.now = r.now.Add(d)
	now := r.now
	r.mu.Unlock()
	if err := r.p.Tick(now); err != nil {
		r.t.Fatalf("Tick: %v", err)
	}
}

func newProgram(t *testing.T, tk signer.Token, r *rig) *signer.Program {
	t.Helper()
	p, err := signer.New(signer.Config{
		Token: tk, Origin: cmsOrigin, Addr: addr, Now: r.clock,
		Open: func(u string) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.opened = append(r.opened, u)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return p
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, tok: newFakeToken(t), now: time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC)}
	r.p = newProgram(t, r.tok, r)
	return r
}

func (r *rig) opens() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.opened)
}

func (r *rig) windowURL() *url.URL {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.opened) == 0 {
		r.t.Fatal("the program did not open its window")
	}
	u, err := url.Parse(r.opened[len(r.opened)-1])
	if err != nil {
		r.t.Fatalf("window address: %v", err)
	}
	return u
}

func (r *rig) secret() string { return r.windowURL().Query().Get("key") }

// raw sends one request to the program.
func (r *rig) raw(method, target, host string, hdr map[string]string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	req.Host = host
	req.RemoteAddr = "127.0.0.1:50000"
	for k, v := range hdr {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	r.p.Handler().ServeHTTP(w, req)
	return w
}

// ---- the CMS web page ----

// page makes a call as the CMS page does. No answer may hold the PIN or the
// window secret.
func (r *rig) page(method, path string, body any) *httptest.ResponseRecorder {
	r.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			r.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	hdr := map[string]string{"Origin": cmsOrigin, "Content-Type": "application/json"}
	if r.bearer != "" {
		hdr["Authorization"] = "Bearer " + r.bearer
	}
	w := r.raw(method, "http://"+addr+path, addr, hdr, rd)
	all := w.Body.String() + fmt.Sprint(w.Header())
	for _, p := range []string{pin, badPIN} {
		if strings.Contains(all, p) {
			r.t.Fatalf("%s %s: the answer holds the PIN", method, path)
		}
	}
	r.mu.Lock()
	opened := append([]string(nil), r.opened...)
	r.mu.Unlock()
	for _, o := range opened {
		u, _ := url.Parse(o)
		if k := u.Query().Get("key"); k != "" && strings.Contains(all, k) {
			r.t.Fatalf("%s %s: the answer holds the window secret", method, path)
		}
	}
	return w
}

type answer struct {
	ID         string   `json:"id"`
	State      string   `json:"state"`
	Session    string   `json:"session"`
	Chain      [][]byte `json:"chain"`
	Signature  []byte   `json:"signature"`
	Signatures [][]byte `json:"signatures"`
	Name       string   `json:"name"`
	Size       int64    `json:"size"`
	SHA256     string   `json:"sha256"`
}

func ok(w *httptest.ResponseRecorder) bool      { return w.Code >= 200 && w.Code < 300 }
func refused(w *httptest.ResponseRecorder) bool { return w.Code >= 400 && w.Code < 500 }

func (r *rig) read(w *httptest.ResponseRecorder, what string) answer {
	r.t.Helper()
	if !ok(w) {
		r.t.Fatalf("%s: status %d: %s", what, w.Code, w.Body)
	}
	var a answer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		r.t.Fatalf("%s: %v: %s", what, err, w.Body)
	}
	return a
}

func (r *rig) poll(kind, id string) answer {
	r.t.Helper()
	return r.read(r.page("GET", "/v1/"+kind+"/"+id, nil), "poll "+kind)
}

// notDone checks that a request never gave a result: it waits, is cancelled or
// is gone.
func (r *rig) notDone(kind, id string) {
	r.t.Helper()
	w := r.page("GET", "/v1/"+kind+"/"+id, nil)
	if !ok(w) {
		return
	}
	a := r.read(w, "poll "+kind)
	if a.State == "done" || a.Session != "" || len(a.Signature) != 0 || len(a.Signatures) != 0 || a.SHA256 != "" {
		r.t.Fatalf("poll %s: got a result: %s", kind, w.Body)
	}
}

func challenge() []byte {
	var b [32]byte
	rand.Read(b[:])
	return []byte(fmt.Sprintf("cms-sign-in:v2:sign-in:%s:%x", cmsOrigin, b))
}

func (r *rig) askPair(c []byte) string {
	r.t.Helper()
	a := r.read(r.page("POST", "/v1/pair", map[string]any{"challenge": c}), "POST /v1/pair")
	if a.ID == "" {
		r.t.Fatal("POST /v1/pair: no id")
	}
	return a.ID
}

// ---- the officer at the program's window ----

func (r *rig) view(dir string) *httptest.ResponseRecorder {
	r.t.Helper()
	u := r.windowURL()
	if dir != "" {
		q := u.Query()
		q.Set("dir", dir)
		u.RawQuery = q.Encode()
	}
	return r.raw("GET", u.String(), addr, nil, nil)
}

func (r *rig) window() string {
	r.t.Helper()
	w := r.view("")
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		r.t.Fatalf("window: status %d, type %q", w.Code, w.Header().Get("Content-Type"))
	}
	return w.Body.String()
}

// text is what the page says, with HTML escaping undone.
func text(page string) string { return html.UnescapeString(page) }

func asksPIN(page string) bool {
	return strings.Contains(page, `name="pin"`)
}

func (r *rig) post(f url.Values) *httptest.ResponseRecorder {
	r.t.Helper()
	return r.raw("POST", r.windowURL().String(), addr, map[string]string{
		"Origin": ownOrigin, "Content-Type": "application/x-www-form-urlencoded",
	}, strings.NewReader(f.Encode()))
}

// click posts a form and returns the page the officer then sees.
func (r *rig) click(do, id string, extra ...string) string {
	r.t.Helper()
	f := url.Values{"do": {do}, "request": {id}}
	for i := 0; i+1 < len(extra); i += 2 {
		f.Set(extra[i], extra[i+1])
	}
	w := r.post(f)
	if w.Code == http.StatusSeeOther || w.Code == http.StatusFound {
		loc, err := r.windowURL().Parse(w.Header().Get("Location"))
		if err != nil {
			r.t.Fatal(err)
		}
		w = r.raw("GET", loc.String(), addr, nil, nil)
	}
	return w.Body.String()
}

func (r *rig) confirm(id string) string        { return r.click("confirm", id) }
func (r *rig) confirmPIN(id, p string) string  { return r.click("confirm", id, "pin", p) }
func (r *rig) cancel(id string) string         { return r.click("cancel", id) }
func (r *rig) pickFile(id, path string) string { return r.click("pick", id, "path", path) }

// signIn pairs the page with the program, as at sign-in.
func (r *rig) signIn() answer {
	r.t.Helper()
	r.bearer = ""
	id := r.askPair(challenge())
	r.confirmPIN(id, pin)
	a := r.poll("pair", id)
	if a.State != "done" || a.Session == "" {
		r.t.Fatalf("pairing: state %q, session %d characters", a.State, len(a.Session))
	}
	r.bearer = a.Session
	return a
}

func signedIn(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.signIn()
	return r
}

func (r *rig) postSign(contents ...[]byte) *httptest.ResponseRecorder {
	r.t.Helper()
	return r.page("POST", "/v1/sign", map[string]any{"contents": contents})
}

func (r *rig) askSign(contents ...[]byte) string {
	r.t.Helper()
	a := r.read(r.postSign(contents...), "POST /v1/sign")
	if a.ID == "" {
		r.t.Fatal("POST /v1/sign: no id")
	}
	return a.ID
}

// signed checks that the request is done and that signature i verifies over
// exactly contents[i].
func (r *rig) signed(id string, contents ...[]byte) answer {
	r.t.Helper()
	a := r.poll("sign", id)
	if a.State != "done" || len(a.Signatures) != len(contents) {
		r.t.Fatalf("sign: state %q with %d signatures, want done with %d", a.State, len(a.Signatures), len(contents))
	}
	if len(a.Chain) == 0 || !bytes.Equal(a.Chain[0], r.tok.chain[0].Raw) {
		r.t.Fatal("sign: the chain is not the token's")
	}
	for i, c := range contents {
		if err := auth.VerifySignature(r.tok.chain[0], c, a.Signatures[i]); err != nil {
			r.t.Fatalf("signature %d does not verify over the content shown: %v", i, err)
		}
	}
	return a
}

// pick picks a file in the window and returns the page's view of it.
func (r *rig) pick(path string) (string, answer) {
	r.t.Helper()
	a := r.read(r.page("POST", "/v1/files", nil), "POST /v1/files")
	r.pickFile(a.ID, path)
	f := r.poll("files", a.ID)
	if f.State != "done" {
		r.t.Fatalf("pick %s: state %q", path, f.State)
	}
	return a.ID, f
}

func writeFile(t *testing.T, name, data string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func sum(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

// ---- contents ----

var nextID int

// content is canonical ledger content (SDS 3.1), as the server makes it.
func content(t *testing.T, action, actor, caseRef string, data map[string]any) []byte {
	t.Helper()
	nextID++
	b, err := ledger.Content{
		Action: action, Actor: actor, Case: caseRef, Data: data, Role: "analyst",
		ID:   fmt.Sprintf("%032x", nextID),
		Time: time.Date(2026, 12, 9, 4, 18, 11, 0, time.UTC),
	}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func comment(t *testing.T) []byte {
	t.Helper()
	return content(t, "item.not_examined", "prao", "318/2026", map[string]any{"reason": "damaged"})
}

func hashObj(sha string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": sha} }

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
