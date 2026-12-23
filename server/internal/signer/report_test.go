package signer_test

// F6.15, step 10: the IO gets the released report only through the signing program (FR-AUD-12, FR-SIG-04;
// SDS 5.2 step 4, 11; ui-spec sp-download.png). The program asks the Auditor itself; the CMS page only carries
// the report files to it, and what comes from the page is believed only if it is what the release block names.
//
// THE INTERFACE UNDER TEST
//
//	signer.Config.Auditor *signer.AuditorLink     optional; without it no report is checked or saved
//	type AuditorLink struct {
//		URL         string            // https://host:port, the Auditor's address for signing programs
//		Fingerprint [32]byte          // SHA-256 of that server's TLS certificate, the only one accepted
//		Key         *ecdsa.PublicKey  // checks the receipts and the signed count
//		Folder      string            // full path; checked reports are saved here
//	}
//	The token's certificate is the TLS client certificate; Token.Sign signs the handshake (crypto.MessageSigner).
//
//	POST /v1/reports {"case"}        (bearer) -> {id}; opens the window, which names the case and has Sign-like
//	                                 buttons: do=confirm (with the pin field if the token is locked) or cancel
//	GET  /v1/reports/{id}            -> {state, reason, files:[{mark, sha256}]}
//	                                 state: waiting, cancelled, ready (the Auditor agreed: send the files),
//	                                 done (all saved), refused.  reason: no_auditor, bad_answer, held,
//	                                 not_yours, not_released, mismatch
//	POST /v1/reports/{id}/file?mark= the bytes of one report. 2xx, or 422 when they are not the released report
//
// The Auditor server is real (package auditor, over TLS); only the network between them is bent by the test.
// The texts and digests of the two reports are those of workflow/report_test.go (GNU coreutils sha256sum).

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

const (
	dlCase     = "318/2026"
	dlPending  = "400/2026" // approved by the Team Lead, not released
	dlReportM1 = "Examination report for item M-1: acquisition verified, no anomalies recorded."
	dlReportM2 = "Examination report for item M-2: file set reviewed, no anomalies recorded."
)

// auditorServer is a real Auditor behind TLS. The hooks stand for the network and for whoever sits in it.
type auditorServer struct {
	t     *testing.T
	chain *audittest.Chain
	aud   *auditor.Auditor
	key   *ecdsa.PrivateKey // the Auditor's signing key: only to forge answers
	cert  audittest.Cert
	ts    *httptest.Server

	mu    sync.Mutex
	down  bool
	alter func(r *http.Request, rec *httptest.ResponseRecorder)
	calls []string
}

func newAuditorServer(t *testing.T) *auditorServer {
	t.Helper()
	u, admin := audittest.NewDB(t)
	path, private := audittest.KeyFile(t)
	key, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &auditorServer{t: t, chain: audittest.NewChain(t), key: private, cert: audittest.NewCert(t, "auditor")}
	a.chain.Case(dlCase, audittest.Released)
	a.chain.Case(dlPending, audittest.FinalReview)
	a.chain.AddUser(audittest.IO2)
	audittest.StoreList(t, admin, a.chain.PKI.CRL)
	clock := &audittest.Clock{T: audittest.Time}
	a.aud = auditor.New(dbtest.As(t, u, "cms_auditor"), key, clock.Now, a.chain.PKI.Pool)
	for _, b := range a.chain.Blocks {
		if _, err := a.aud.Receive(t.Context(), b.Envelope, clock.T); err != nil {
			t.Fatalf("Receive block %d: %v", b.N, err)
		}
	}
	real := a.aud.Officers()
	a.ts = audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		down, alter := a.down, a.alter
		a.calls = append(a.calls, r.Method+" "+r.URL.Path)
		a.mu.Unlock()
		if down {
			panic(http.ErrAbortHandler) // the connection is cut
		}
		rec := httptest.NewRecorder()
		real.ServeHTTP(rec, r)
		if alter != nil {
			alter(r, rec)
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
	}), auditor.OfficerTLS(a.cert.TLS))
	return a
}

func (a *auditorServer) set(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f()
}

func (a *auditorServer) asked() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.calls)
}

func (a *auditorServer) link(folder string) *signer.AuditorLink {
	return &signer.AuditorLink{URL: a.ts.URL, Fingerprint: a.cert.FP, Key: &a.key.PublicKey, Folder: folder}
}

// officer is the signing program of the holder of certificate n, signed in.
func (a *auditorServer) officer(t *testing.T, n byte, link *signer.AuditorLink) *rig {
	t.Helper()
	cert, key := a.chain.PKI.Officer(n)
	tok := &fakeToken{key: key, chain: []*x509.Certificate{cert}, present: true}
	r := &rig{t: t, tok: tok, now: audittest.Time}
	p, err := signer.New(signer.Config{Token: tok, Origin: cmsOrigin, Addr: addr, Now: r.clock, Auditor: link,
		Open: func(u string) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.opened = append(r.opened, u)
			return nil
		}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	r.p = p
	r.signIn()
	return r
}

type dlFile struct {
	Mark   string `json:"mark"`
	SHA256 string `json:"sha256"`
}

type download struct {
	State  string   `json:"state"`
	Reason string   `json:"reason"`
	Files  []dlFile `json:"files"`
}

func (r *rig) askReport(ref string) string {
	r.t.Helper()
	a := r.read(r.page("POST", "/v1/reports", map[string]any{"case": ref}), "POST /v1/reports")
	if a.ID == "" {
		r.t.Fatal("POST /v1/reports: no id")
	}
	return a.ID
}

func (r *rig) report(id string) (d download) {
	r.t.Helper()
	w := r.page("GET", "/v1/reports/"+id, nil)
	if !ok(w) {
		r.t.Fatalf("GET /v1/reports: %d %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
		r.t.Fatalf("%v: %s", err, w.Body)
	}
	return d
}

// open asks for the report of a case and confirms in the window.
func (r *rig) open(ref string) (string, download) {
	r.t.Helper()
	id := r.askReport(ref)
	r.confirm(id)
	return id, r.report(id)
}

func (r *rig) sendBody(id, mark string, body io.Reader) *httptest.ResponseRecorder {
	r.t.Helper()
	return r.raw("POST", "http://"+addr+"/v1/reports/"+id+"/file?mark="+url.QueryEscape(mark), addr,
		map[string]string{"Origin": cmsOrigin, "Authorization": "Bearer " + r.bearer, "Content-Type": "application/octet-stream"}, body)
}

func (r *rig) send(id, mark, data string) *httptest.ResponseRecorder {
	r.t.Helper()
	return r.sendBody(id, mark, strings.NewReader(data))
}

// filesIn lists every file under the folder.
func filesIn(t *testing.T, dir string) (out []string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func nothingIn(t *testing.T, dir, what string) {
	t.Helper()
	if got := filesIn(t, dir); len(got) != 0 {
		t.Errorf("%s: left on the disk: %v", what, got)
	}
}

func contents(t *testing.T, dir string) (out []string) {
	t.Helper()
	for _, p := range filesIn(t, dir) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(b))
	}
	slices.Sort(out)
	return out
}

func shown(r *rig) string { return strings.ToLower(text(r.window())) }

func wants(t *testing.T, page string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(page, strings.ToLower(w)) {
			t.Errorf("the window does not show %q", w)
		}
	}
}

func TestSigner_AMatchingReportIsSavedAndShown_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))

	id := r.askReport(dlCase)
	if d := r.report(id); d.State != "waiting" || len(d.Files) != 0 || len(a.asked()) != 0 {
		t.Fatalf("before the officer's click: %+v, asked %v", d, a.asked())
	}
	wants(t, shown(r), "report download", dlCase)
	if w := r.send(id, "M-1", dlReportM1); ok(w) {
		t.Fatal("a file was taken before the Auditor was asked")
	}
	r.confirm(id)
	d := r.report(id)
	want := []dlFile{{"M-1", audittest.RepSHA1}, {"M-2", audittest.RepSHA2}}
	if d.State != "ready" || !slices.Equal(d.Files, want) {
		t.Fatalf("after the click: %+v", d)
	}
	if w := r.send(id, "M-1", dlReportM1); !ok(w) {
		t.Fatalf("report M-1: %d %s", w.Code, w.Body)
	}
	if d := r.report(id); d.State != "ready" {
		t.Fatalf("with one report of two: %+v", d)
	}
	for _, p := range filesIn(t, folder) {
		if strings.HasSuffix(p, ".pdf") || strings.HasSuffix(p, ".bin") || strings.HasSuffix(p, ".txt") {
			t.Errorf("%s has its final name before the whole report is checked", p)
		}
	}
	if w := r.send(id, "M-2", dlReportM2); !ok(w) {
		t.Fatalf("report M-2: %d %s", w.Code, w.Body)
	}
	if d := r.report(id); d.State != "done" || d.Reason != "" {
		t.Fatalf("after both: %+v", d)
	}
	if got := contents(t, folder); !slices.Equal(got, []string{dlReportM1, dlReportM2}) {
		t.Fatalf("saved %q", got)
	}
	page := shown(r)
	var release int64
	for _, b := range a.chain.Blocks {
		if e, err := ledger.ParseEnvelope(b.Envelope); err == nil && b.CaseRef == dlCase && bytes.Contains(e.Content, []byte(`"action":"report.released"`)) {
			release = b.N
		}
	}
	wants(t, page, dlCase, "#"+strconv.FormatInt(release, 10), "auditor server", "signature valid", audittest.AN.ID, audittest.AN2.ID,
		audittest.RepSHA1, audittest.RepSHA2, "without a dsc signature")
	for _, p := range filesIn(t, folder) {
		wants(t, page, filepath.Base(p))
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm()&0o111 != 0 {
			t.Errorf("%s: mode %v (%v)", p, fi.Mode(), err)
		}
		if !strings.Contains(filepath.Base(p), "318-2026") {
			t.Errorf("%s does not name the case", p)
		}
	}
	if len(r.tok.signatures()) == 0 {
		t.Error("the program did not sign the TLS handshake with the token")
	}
}

func TestSigner_AnEarlierSavedFileIsNotOverwritten_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	get := func() {
		id, _ := r.open(dlCase)
		r.send(id, "M-1", dlReportM1)
		r.send(id, "M-2", dlReportM2)
		if d := r.report(id); d.State != "done" {
			t.Fatalf("download: %+v", d)
		}
	}
	get()
	first := filesIn(t, folder)
	if len(first) != 2 {
		t.Fatalf("saved %v", first)
	}
	const notes = "the officer's own notes"
	if err := os.Chmod(first[0], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first[0], []byte(notes), 0o600); err != nil {
		t.Fatal(err)
	}
	get()
	got := contents(t, folder)
	if !slices.Contains(got, notes) || !slices.Contains(got, dlReportM1) || !slices.Contains(got, dlReportM2) {
		t.Errorf("after the second download: %q", got)
	}
}

// The page, and so whoever runs the main server, sends other bytes.
func TestSigner_AChangedReportIsRefusedLeavesNothingAndAlertsTheAuditor_FR_AUD_12(t *testing.T) {
	for name, bad := range map[string]string{
		"one byte changed": strings.Replace(dlReportM2, "no ", "No ", 1),
		"one byte short":   dlReportM2[:len(dlReportM2)-1],
		"one byte more":    dlReportM2 + " ",
		"the other report": dlReportM1,
		"empty":            "",
	} {
		t.Run(name, func(t *testing.T) {
			a := newAuditorServer(t)
			folder := t.TempDir()
			r := a.officer(t, audittest.IO.Cert, a.link(folder))
			id, _ := r.open(dlCase)
			if w := r.send(id, "M-1", dlReportM1); !ok(w) {
				t.Fatalf("report M-1: %d %s", w.Code, w.Body)
			}
			if w := r.send(id, "M-2", bad); w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status %d %s, want 422", w.Code, w.Body)
			}
			if d := r.report(id); d.State != "refused" || d.Reason != "mismatch" {
				t.Fatalf("state %+v", d)
			}
			nothingIn(t, folder, "a refused report")
			if w := r.send(id, "M-2", dlReportM2); ok(w) {
				t.Error("the refused download took another file")
			}
			wants(t, shown(r), "differs", "not saved", "auditor has been alerted")
			alerts, err := a.aud.Alerts(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			computed := sum(bad)
			if !slices.ContainsFunc(alerts, func(v auditor.Alert) bool {
				return v.Kind == auditor.AlertReportMismatch && strings.Contains(v.Reason, audittest.IO.ID) && len(v.Differences) == 1 &&
					v.Differences[0].Case == dlCase && v.Differences[0].Right == audittest.RepSHA2 && v.Differences[0].Found == computed
			}) {
				t.Errorf("alerts %+v", alerts)
			}
		})
	}
}

func TestSigner_AnAlertThatDidNotArriveIsNotClaimed_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	id, _ := r.open(dlCase)
	a.set(func() { a.down = true })
	r.send(id, "M-1", "another file")
	nothingIn(t, folder, "a refused report")
	page := shown(r)
	wants(t, page, "differs", "could not be told")
	if strings.Contains(page, "has been alerted") {
		t.Error("the window says that the Auditor was alerted")
	}
}

func TestSigner_AnInterruptedFileLeavesNothing_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	id, _ := r.open(dlCase)
	if w := r.sendBody(id, "M-1", io.MultiReader(strings.NewReader(dlReportM1[:20]), broken{})); ok(w) {
		t.Fatalf("a cut file was taken: %d", w.Code)
	}
	nothingIn(t, folder, "a cut file")
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestSigner_SignOutInTheMiddleLeavesNothing_FR_AUD_12_FR_AUTH_05(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	id, _ := r.open(dlCase)
	if w := r.send(id, "M-1", dlReportM1); !ok(w) {
		t.Fatalf("report M-1: %d %s", w.Code, w.Body)
	}
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		t.Fatalf("sign-out: %d", w.Code)
	}
	nothingIn(t, folder, "after sign-out")
}

// refusedWith wants the download refused for this reason, with nothing taken and nothing saved.
func refusedWith(t *testing.T, r *rig, folder, ref, reason string, words ...string) {
	t.Helper()
	id, d := r.open(ref)
	if d.State != "refused" || d.Reason != reason || len(d.Files) != 0 {
		t.Errorf("%+v, want refused %q with no file", d, reason)
	}
	if w := r.send(id, "M-1", dlReportM1); ok(w) {
		t.Error("a file was taken after the refusal")
	}
	nothingIn(t, folder, reason)
	wants(t, shown(r), append(words, "nothing was saved")...)
}

func TestSigner_WhatTheAuditorRefusesTheOfficerIsTold_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	t.Run("not released", func(t *testing.T) {
		refusedWith(t, a.officer(t, audittest.IO.Cert, a.link(folder)), folder, dlPending, "not_released", "not released")
	})
	t.Run("another officer's case", func(t *testing.T) {
		refusedWith(t, a.officer(t, audittest.IO2.Cert, a.link(folder)), folder, dlCase, "not_yours")
	})
	t.Run("held", func(t *testing.T) {
		if err := a.aud.Restored(t.Context()); err != nil {
			t.Fatal(err)
		}
		refusedWith(t, a.officer(t, audittest.IO.Cert, a.link(folder)), folder, dlCase, "held", "on hold")
	})
}

func TestSigner_AnAuditorThatCannotBeReached_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	a.set(func() { a.down = true })
	refusedWith(t, r, folder, dlCase, "no_auditor", "cannot be reached")
}

// Only the installed certificate and the installed key speak for the Auditor.
func TestSigner_AnotherServerCannotAnswerAsTheAuditor_FR_AUD_12_NFR_SEC_02(t *testing.T) {
	a := newAuditorServer(t)
	for name, c := range map[string]struct {
		change func(*signer.AuditorLink)
		reason string
	}{
		"another TLS certificate": {func(l *signer.AuditorLink) { l.Fingerprint = sha256.Sum256([]byte("other")) }, "no_auditor"},
		"another signing key":     {func(l *signer.AuditorLink) { l.Key = &audittest.NewECDSA(t).PublicKey }, "bad_answer"},
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			link := a.link(folder)
			c.change(link)
			before := len(a.asked())
			refusedWith(t, a.officer(t, audittest.IO.Cert, link), folder, dlCase, c.reason)
			if c.reason == "no_auditor" && len(a.asked()) != before {
				t.Error("something was sent to a server with another certificate")
			}
		})
	}
}

type dlBlock struct {
	Envelope []byte         `json:"envelope"`
	Receipt  ledger.Receipt `json:"receipt"`
	By       string         `json:"by"`
}

type dlAnswer struct {
	Count   ledger.CaseCount `json:"count"`
	Release dlBlock          `json:"release"`
	Reports []dlBlock        `json:"reports"`
}

// A changed answer is refused, even from inside the TLS connection.
func TestSigner_AnAlteredAnswerIsRefused_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	other := sum("a report written by someone else")
	swap := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte(audittest.RepSHA1), []byte(other)) }
	// resign gives the block a receipt made with the Auditor's key, so that only the analyst's signature is wrong.
	resign := func(b *dlBlock, envelope []byte) {
		b.Envelope = envelope
		b.Receipt.Code = sha256.Sum256(envelope)
		raw, err := b.Receipt.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		d := sha256.Sum256(raw)
		if b.Receipt.Sig, err = ecdsa.SignASN1(rand.Reader, a.key, d[:]); err != nil {
			t.Fatal(err)
		}
	}
	badSignature := func(envelope []byte) []byte {
		e, err := ledger.ParseEnvelope(envelope)
		if err != nil {
			t.Fatal(err)
		}
		e.Signatures[0].Sig = a.chain.PKI.Sign(audittest.AN.Cert, e.Signatures[0].By, []byte("something else")).Sig
		b, err := ledger.NewBlock(e)
		if err != nil {
			t.Fatal(err)
		}
		return b.Envelope
	}
	for name, change := range map[string]func(*dlAnswer){
		"a fingerprint of the release changed": func(v *dlAnswer) {
			e, err := ledger.ParseEnvelope(v.Release.Envelope)
			if err != nil {
				t.Fatal(err)
			}
			e.Content = swap(e.Content)
			b, err := ledger.NewBlock(e)
			if err != nil {
				t.Fatal(err)
			}
			v.Release.Envelope = b.Envelope
		},
		"the release left out":                 func(v *dlAnswer) { v.Release = dlBlock{} },
		"a report block left out":              func(v *dlAnswer) { v.Reports = v.Reports[1:] },
		"the release of another action":        func(v *dlAnswer) { v.Release = v.Reports[0] },
		"an analyst's signature does not hold": func(v *dlAnswer) { resign(&v.Reports[0], badSignature(v.Reports[0].Envelope)) },
		"the count below the release":          func(v *dlAnswer) { v.Count.Count = 1 },
		"the count says held":                  func(v *dlAnswer) { v.Count.Held = true },
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			r := a.officer(t, audittest.IO.Cert, a.link(folder))
			a.set(func() {
				a.alter = func(req *http.Request, rec *httptest.ResponseRecorder) {
					if req.Method != http.MethodGet || rec.Code != http.StatusOK {
						return
					}
					var v dlAnswer
					if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || len(v.Reports) != 2 {
						t.Errorf("answer: %v %s", err, rec.Body)
						return
					}
					change(&v)
					b, err := json.Marshal(v)
					if err != nil {
						t.Error(err)
					}
					rec.Body = bytes.NewBuffer(b)
				}
			})
			defer a.set(func() { a.alter = nil })
			refusedWith(t, r, folder, dlCase, "bad_answer")
		})
	}
}

// An answer that was true earlier, sent again after the case was held, is not believed.
func TestSigner_AnOldAnswerPlayedAgainIsRefused_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	var old []byte
	a.set(func() {
		a.alter = func(req *http.Request, rec *httptest.ResponseRecorder) {
			if old == nil {
				old = bytes.Clone(rec.Body.Bytes())
				return
			}
			rec.Code, rec.Body = http.StatusOK, bytes.NewBuffer(old)
		}
	})
	if _, d := r.open(dlCase); d.State != "ready" {
		t.Fatalf("first: %+v", d)
	}
	if err := a.aud.Restored(t.Context()); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, r, folder, dlCase, "bad_answer")
}

func TestSigner_AReportDownloadCanBeCancelled_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	id := r.askReport(dlCase)
	r.cancel(id)
	if d := r.report(id); d.State != "cancelled" || len(a.asked()) != 0 {
		t.Errorf("%+v, asked %v", d, a.asked())
	}
	if w := r.send(id, "M-1", dlReportM1); ok(w) {
		t.Error("a file was taken after cancel")
	}
	nothingIn(t, folder, "cancelled")
}

// A locked token asks for the PIN in the program's window before it speaks to the Auditor.
func TestSigner_ALockedTokenAsksForThePINBeforeADownload_FR_SIG_05_FR_AUD_12(t *testing.T) {
	a := newAuditorServer(t)
	r := a.officer(t, audittest.IO.Cert, a.link(t.TempDir()))
	r.pass(31 * 60 * 1e9)
	id := r.askReport(dlCase)
	if !asksPIN(r.window()) {
		t.Fatal("no PIN field with a locked token")
	}
	r.confirm(id)
	if d := r.report(id); d.State != "waiting" || len(a.asked()) != 0 {
		t.Fatalf("without a PIN: %+v", d)
	}
	r.confirmPIN(id, pin)
	if d := r.report(id); d.State != "ready" {
		t.Fatalf("with the PIN: %+v", d)
	}
}

func TestSigner_ReportCallsNeedTheSitting_FR_AUD_12_FR_SIG_03(t *testing.T) {
	a := newAuditorServer(t)
	folder := t.TempDir()
	r := a.officer(t, audittest.IO.Cert, a.link(folder))
	id, _ := r.open(dlCase)
	r.bearer = "not-the-bearer"
	for what, w := range map[string]*httptest.ResponseRecorder{
		"ask":  r.page("POST", "/v1/reports", map[string]any{"case": dlCase}),
		"poll": r.page("GET", "/v1/reports/"+id, nil),
		"file": r.send(id, "M-1", dlReportM1),
	} {
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s without the sitting: %d, want 401", what, w.Code)
		}
	}
	nothingIn(t, folder, "without the sitting")
}

func TestSigner_WithoutTheAuditorSettingNoReportIsTaken_FR_AUD_12(t *testing.T) {
	r := signedIn(t)
	if w := r.page("POST", "/v1/reports", map[string]any{"case": dlCase}); ok(w) || w.Code == http.StatusNotFound {
		t.Errorf("status %d %q, want a refusal that says why", w.Code, w.Body)
	} else if !strings.Contains(strings.ToLower(w.Body.String()), "auditor") {
		t.Errorf("the refusal %q does not name the Auditor", w.Body)
	}
}

func TestSigner_RefusesAnUnsafeAuditorSetting_FR_AUD_12(t *testing.T) {
	good := signer.AuditorLink{URL: "https://auditor.lab.example:8444", Fingerprint: [32]byte{1},
		Key: &audittest.NewECDSA(t).PublicKey, Folder: t.TempDir()}
	try := func(l signer.AuditorLink) error {
		_, err := signer.New(signer.Config{Token: newFakeToken(t), Origin: cmsOrigin, Addr: addr,
			Now: (&rig{}).clock, Open: func(string) error { return nil }, Auditor: &l})
		return err
	}
	if err := try(good); err != nil {
		t.Fatalf("a full setting: %v", err)
	}
	for name, change := range map[string]func(*signer.AuditorLink){
		"plain http":        func(l *signer.AuditorLink) { l.URL = "http://auditor.lab.example:8444" },
		"no address":        func(l *signer.AuditorLink) { l.URL = "" },
		"no certificate":    func(l *signer.AuditorLink) { l.Fingerprint = [32]byte{} },
		"no key":            func(l *signer.AuditorLink) { l.Key = nil },
		"no folder":         func(l *signer.AuditorLink) { l.Folder = "" },
		"a relative folder": func(l *signer.AuditorLink) { l.Folder = "reports" },
	} {
		l := good
		change(&l)
		if try(l) == nil {
			t.Errorf("%s was taken", name)
		}
	}
}
