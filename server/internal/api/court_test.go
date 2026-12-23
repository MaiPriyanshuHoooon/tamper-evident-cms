package api_test

// F8.3 (FR-CRT-01, FR-AUD-05, FR-AUD-06, FR-LOG-01; D-57, ADR-028): the web address of the court package.
//
// INTERFACE UNDER TEST
//
//	GET /api/cases/court-package?case=318%2F2026     roles: lab_manager, io (the case's present IO)
//
//	200  Content-Type application/zip; Content-Disposition: attachment; filename="court-package-<case, with every
//	     other character than letters, digits . _ - replaced>.zip". The body is courtpkg.Export's ZIP, written as it
//	     is made (streamed, never held whole), with a write deadline of its own as for an upload. A link of the
//	     page can fetch it: GET, no CSRF token, the session cookie (SameSite=Strict).
//	A failure after the first byte aborts the connection (http.ErrAbortHandler): the browser never takes a part
//	of a package for a whole one.
//	Refusals are plain words with a code in Cms-Error:
//	  404 not_found     no such case, and an IO who does not hold the case (the same answer)
//	  409 not_released  the reports of the case are not released
//	  409 held          the case is on hold
//	  409 no_auditor    the Auditor server cannot be reached
//	  409 not_checked   a record is in no checkpoint of the Auditor yet. The server asks the Auditor for a full
//	                    check (POST /checks/full) and the words say to try again shortly.
//	Each request gives exactly one audit event: action "case.export" for a package, "refused:<code>" otherwise.
//
//	GET /api/cases/certificate?case=...     F8.4, the print: same roles, same checks and refusals
//	200  text/plain; charset=utf-8, no Content-Disposition (the browser shows it, to be printed). The body is the
//	     very certificate.txt of the package. One audit event, action "case.certificate".

import (
	"crypto/x509"
	"encoding/pem"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

const (
	courtPath       = "/api/cases/court-package"
	certificatePath = "/api/cases/certificate"
)

// courtWorld is a world with a real Auditor over TLS whose line can be cut and whose requests for a full check
// are counted.
type courtWorld struct {
	auditedWorld
	asked *atomic.Int32
	down  *atomic.Bool
}

// withCourtAuditor connects the server of w to a new Auditor. No block is delivered yet.
func withCourtAuditor(w *world) courtWorld {
	t := w.t
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(w.auditor)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "auditor.key")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	u, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, w.crl)
	clock := &audittest.Clock{T: w.now}
	aud := auditor.New(dbtest.As(t, u, "cms_auditor"), key, clock.Now, w.roots)
	c := courtWorld{asked: &atomic.Int32{}, down: &atomic.Bool{}}
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	handler := aud.Handler()
	ts := audittest.ServeTLS(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if c.down.Load() {
			panic(http.ErrAbortHandler)
		}
		if r.Method == http.MethodPost && r.URL.Path == "/checks/full" {
			c.asked.Add(1)
		}
		handler.ServeHTTP(rw, r)
	}), auditor.ServerTLS(server.TLS, main.FP))
	sender, err := feed.New(w.app, ts.URL, feed.ClientTLS(main.TLS, server.FP), &w.auditor.PublicKey, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	cfg := w.config()
	cfg.Auditor = sender
	w.serve(cfg)
	c.auditedWorld = auditedWorld{world: w, aud: aud, sender: sender}
	return c
}

// check is the Auditor's full check, which signs a checkpoint.
func (c courtWorld) check() {
	c.t.Helper()
	res, err := c.aud.Check(c.ctx, dbtest.As(c.t, c.url, "cms_auditor_ro"))
	if err != nil || len(res.Differences) != 0 {
		c.t.Fatalf("full check: %+v, %v", res.Differences, err)
	}
}

// releasedCourt has case D of u-io released, delivered and checked.
func releasedCourt(t *testing.T) courtWorld {
	t.Helper()
	w := newWorld(t)
	w.toFinalReview(caseD, uIO)
	w.release(caseD)
	c := withCourtAuditor(w)
	c.deliver()
	c.check()
	return c
}

func (w *world) exports() (n int) {
	w.t.Helper()
	for _, e := range w.audit() {
		if e["action"] == "case.export" || strings.Contains(e["action"], courtPath) {
			n++
		}
	}
	return n
}

// refusedExport asks for the package and wants a refusal that says want, with one audit event and no file.
func (w *world) refusedExport(who, ref string, status int, code, want string) {
	w.t.Helper()
	before := w.exports()
	rec := w.call(who, "GET", courtPath+q(ref), nil)
	w.wantError(rec, status, code, "court package of "+ref+" by "+who)
	if !strings.Contains(strings.ToLower(rec.Body.String()), strings.ToLower(want)) {
		w.t.Errorf("%s: words %q, want them to say %q", code, rec.Body, want)
	}
	if rec.Header().Get("Content-Disposition") != "" {
		w.t.Errorf("%s: a refusal names a file", code)
	}
	if got := w.exports() - before; got != 1 {
		w.t.Errorf("%s: %d audit events, want 1", code, got)
	}
	last := w.audit()[len(w.audit())-1]
	if last["result"] != "refused:"+code || last["user_id"] != who {
		w.t.Errorf("audit event %v, want refused:%s by %s", last, code, who)
	}
}

func TestCourtPackage_TheLabManagerAndTheCasesIOGetTheFile_FR_CRT_01(t *testing.T) {
	t.Parallel()
	w := releasedCourt(t)
	for _, who := range []string{uLM, uIO} {
		events, blocks := w.exports(), w.blocks()
		rec := w.call(who, "GET", courtPath+q(caseD), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %q", who, rec.Code, rec.Body)
		}
		h := rec.Header()
		if got := h.Get("Content-Type"); got != "application/zip" {
			t.Errorf("Content-Type %q", got)
		}
		if got := h.Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control %q", got)
		}
		kind, params, err := mime.ParseMediaType(h.Get("Content-Disposition"))
		name := params["filename"]
		if err != nil || kind != "attachment" || !regexp.MustCompile(`^court-package-[A-Za-z0-9._-]+\.zip$`).MatchString(name) ||
			!strings.Contains(name, "502") || !strings.Contains(name, "2026") {
			t.Errorf("Content-Disposition %q", h.Get("Content-Disposition"))
		}
		f := courttest.Unzip(t, rec.Body.Bytes())
		for _, part := range []string{"statement.json", "checkpoint.sig", "README.txt", "blocks/000001.json", "files/" + shaReport} {
			if len(f[part]) == 0 {
				t.Errorf("the package of %s lacks %s", who, part)
			}
		}
		if got := w.exports() - events; got != 1 {
			t.Errorf("%s: %d audit events, want 1", who, got)
		}
		last := w.audit()[len(w.audit())-1]
		if last["action"] != "case.export" || last["target"] != caseD || last["result"] != "ok" || last["user_id"] != who {
			t.Errorf("audit event %v", last)
		}
		if w.blocks() != blocks {
			t.Error("the export saved a block")
		}
	}
	if n := w.asked.Load(); n != 0 {
		t.Errorf("a full check was asked for %d times, and nothing was waiting", n)
	}
}

func TestCourtPackage_NobodyElseGetsIt_FR_AUTH_03(t *testing.T) {
	t.Parallel()
	w := releasedCourt(t)
	for _, who := range []string{uTL, uAN, uAU, uSA} {
		rec := w.call(who, "GET", courtPath+q(caseD), nil)
		if rec.Code != http.StatusForbidden || strings.HasPrefix(rec.Body.String(), "PK") {
			t.Errorf("%s: %d, want 403", who, rec.Code)
		}
	}
	// Another IO and a case that does not exist get the same answer.
	w.refusedExport(uIO2, caseD, http.StatusNotFound, "not_found", "no such record")
	w.refusedExport(uLM, noCase, http.StatusNotFound, "not_found", "no such record")
}

func TestCourtPackage_PlainWordsForNotReleasedHeldAndAuditorAway_FR_AUD_06(t *testing.T) {
	t.Parallel()
	a := newWorld(t)
	a.toFinalReview(caseA, uIO)
	a.toFinalReview(caseD, uIO)
	a.release(caseD)
	w := withCourtAuditor(a)
	w.deliver()
	w.check()
	w.refusedExport(uLM, caseA, http.StatusConflict, "not_released", "released")
	w.refusedExport(uIO, caseA, http.StatusConflict, "not_released", "released")
	w.down.Store(true)
	w.refusedExport(uLM, caseD, http.StatusConflict, "no_auditor", "court package")
	w.down.Store(false)
	w.holdCase(caseD)
	w.refusedExport(uLM, caseD, http.StatusConflict, "held", "hold")
	if n := w.asked.Load(); n != 0 {
		t.Errorf("a full check was asked for %d times for refusals that a check does not help", n)
	}
}

func TestCourtPackage_ARecordInNoCheckpointAsksForAFullCheck_FR_AUD_06(t *testing.T) {
	t.Parallel()
	a := newWorld(t)
	a.toFinalReview(caseD, uIO)
	a.release(caseD)
	w := withCourtAuditor(a)
	w.deliver() // receipted, and no checkpoint yet
	w.refusedExport(uLM, caseD, http.StatusConflict, "not_checked", "again")
	if w.asked.Load() == 0 {
		t.Fatal("no full check was asked for")
	}
	w.check()
	if rec := w.call(uLM, "GET", courtPath+q(caseD), nil); rec.Code != http.StatusOK {
		t.Fatalf("after the check: %d %q", rec.Code, rec.Body)
	}
	// A new record after the checkpoint: refused again, and asked again.
	before := w.asked.Load()
	w.sessionBlock(caseD, "comment.added", uLM, comment("sent to court"))
	w.deliver()
	w.refusedExport(uLM, caseD, http.StatusConflict, "not_checked", "again")
	if w.asked.Load() == before {
		t.Error("no full check was asked for the new record")
	}
}

func TestCourtPackage_AChangedReportFileGivesNoPackage_FR_AUD_05(t *testing.T) {
	t.Parallel()
	w := releasedCourt(t)
	p := filepath.Join(w.dir, shaReport)
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("another report"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.refusedExport(uLM, caseD, http.StatusConflict, "check_failed", "did not pass its check")
}

func TestCertificatePrint_IsTheCertificateOfThePackage_FR_CRT_02(t *testing.T) {
	t.Parallel()
	w := releasedCourt(t)
	pack := courttest.Unzip(t, w.call(uLM, "GET", courtPath+q(caseD), nil).Body.Bytes())
	for _, who := range []string{uLM, uIO} {
		before := len(w.audit())
		rec := w.call(who, "GET", certificatePath+q(caseD), nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
			rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Disposition") != "" {
			t.Fatalf("%s: %d %v %q", who, rec.Code, rec.Header(), rec.Body)
		}
		if rec.Body.String() == "" || rec.Body.String() != string(pack["certificate.txt"]) {
			t.Errorf("%s: the print differs from the package:\n%s", who, rec.Body)
		}
		got := w.audit()[before:]
		if len(got) != 1 || got[0]["action"] != "case.certificate" || got[0]["target"] != caseD || got[0]["result"] != "ok" {
			t.Errorf("%s: audit events %v", who, got)
		}
	}
	w.wantError(w.call(uIO2, "GET", certificatePath+q(caseD), nil), http.StatusNotFound, "not_found", "another IO")
	w.holdCase(caseD)
	w.wantError(w.call(uLM, "GET", certificatePath+q(caseD), nil), http.StatusConflict, "held", "a held case")
}

// breaker runs hurt just before the first byte of the body leaves the handler, and notes the write deadline.
type breaker struct {
	http.ResponseWriter
	hurt     func()
	hurted   *atomic.Bool
	deadline *atomic.Int64
}

func (b breaker) Write(p []byte) (int, error) {
	if b.hurted.CompareAndSwap(false, true) {
		b.hurt()
	}
	return b.ResponseWriter.Write(p)
}

func (b breaker) SetWriteDeadline(t time.Time) error {
	b.deadline.Store(t.Unix())
	return nil
}

// fetch gets the package from a real HTTP server, so that an aborted answer shows as one.
func (w *world) fetch(who string, wrap func(http.ResponseWriter) http.ResponseWriter) (status int, body []byte, err error) {
	w.t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = addrA + ":40000"
		w.h.ServeHTTP(wrap(rw), r)
	}))
	defer srv.Close()
	req, err := http.NewRequest("GET", srv.URL+courtPath+q(caseD), nil)
	if err != nil {
		w.t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "cms_session", Value: w.as(who).token})
	res, err := srv.Client().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	body, err = io.ReadAll(res.Body)
	return res.StatusCode, body, err
}

func TestCourtPackage_ABrokenExportNeverLooksComplete_FR_CRT_01(t *testing.T) {
	t.Parallel()
	w := releasedCourt(t)
	var hurted atomic.Bool
	var deadline atomic.Int64
	report := filepath.Join(w.dir, shaReport)
	// The report goes after the checks, while the package is being sent.
	status, body, err := w.fetch(uLM, func(rw http.ResponseWriter) http.ResponseWriter {
		return breaker{ResponseWriter: rw, hurted: &hurted, deadline: &deadline, hurt: func() {
			if err := os.Remove(report); err != nil {
				t.Error(err)
			}
		}}
	})
	if !hurted.Load() {
		t.Fatalf("no body was written: %d %v", status, err)
	}
	if err == nil {
		t.Errorf("the download ended as a whole one: status %d, %d bytes. Either it was held in memory before it "+
			"was sent, or the connection was not aborted", status, len(body))
	}
}

func TestCourtPackage_ALargeDownloadHasItsOwnWriteDeadline_FR_CRT_01(t *testing.T) {
	t.Parallel()
	w := releasedCourt(t)
	var hurted atomic.Bool
	var deadline atomic.Int64
	status, body, err := w.fetch(uLM, func(rw http.ResponseWriter) http.ResponseWriter {
		return breaker{ResponseWriter: rw, hurted: &hurted, deadline: &deadline, hurt: func() {}}
	})
	if err != nil || status != http.StatusOK {
		t.Fatalf("%d %v %q", status, err, body)
	}
	courttest.Unzip(t, body)
	// The server's 70 seconds for an answer would cut a package with large reports.
	if got := time.Unix(deadline.Load(), 0); got.Before(time.Now().Add(10 * time.Minute)) {
		t.Errorf("write deadline %v, want one of the download's own", got)
	}
}

// courtRouteRows are the rows of the route table (matrix_test.go) for this address. It stands last, since it
// connects an Auditor to the world.
func courtRouteRows() []routeRow {
	var connected = map[*world]bool{}
	ready := func(w *world) {
		if connected[w] {
			return
		}
		connected[w] = true
		c := withCourtAuditor(w)
		c.deliver()
		c.check()
	}
	return []routeRow{
		{route: "GET " + courtPath, roles: []auth.Role{auth.IO, auth.LabManager},
			own: func(w *world, _ string) shot { ready(w); return get(courtPath + q(caseD)) },
			// The IO has no part in case B. The Lab Manager has a part in every case; case B is not released.
			other: func(w *world, who string) shot {
				if who == uLM {
					return get(courtPath + q(caseD))
				}
				return get(courtPath + q(caseB))
			},
			everyCase: []auth.Role{auth.LabManager}},
		{route: "GET " + certificatePath, roles: []auth.Role{auth.IO, auth.LabManager},
			own: func(w *world, _ string) shot { ready(w); return get(certificatePath + q(caseD)) },
			other: func(w *world, who string) shot {
				if who == uLM {
					return get(certificatePath + q(caseD))
				}
				return get(certificatePath + q(caseB))
			},
			everyCase: []auth.Role{auth.LabManager}},
	}
}
