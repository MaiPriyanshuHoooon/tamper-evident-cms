package feed_test

// F6.8 (FR-AUD-05, SDS §3.6 and §11): the main server asks the Auditor for the signed count of a case.
//
// Interface:
//
//	Auditor handler: GET /cases/{ref}?nonce=<random text, at most 64 characters>, the ref path-escaped.
//	  The answer is a ledger.CaseCount as JSON, signed with the Auditor's key, from the Auditor's own
//	  blocks and clock (whole seconds). A missing or too long nonce is 400.
//	(*feed.Sender).CaseCount(ctx, caseRef) (ledger.CaseCount, error)
//	  A new random nonce each call. It returns an answer only when the Auditor's key signed it, it is for
//	  this case and it carries this nonce.

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// countSite is a real Auditor behind TLS with a network in front of it: rewrite changes a request before
// the Auditor sees it, alter changes its answer. Set both only while no request is running.
type countSite struct {
	server  audittest.Cert
	ts      *httptest.Server
	rewrite func(r *http.Request)
	alter   func(rec *httptest.ResponseRecorder)
}

func newCountSite(t *testing.T, m mainSide) (*countSite, *auditSide) {
	t.Helper()
	u, admin := audittest.NewDB(t)
	a := &auditSide{key: audittest.Key(t), admin: admin, cert: audittest.NewCert(t, "auditor")}
	audittest.StoreList(t, admin, m.chain.PKI.CRL)
	real := auditor.New(dbtest.As(t, u, "cms_auditor"), a.key, (&audittest.Clock{T: audittest.Time}).Now, m.chain.PKI.Pool).Handler()
	s := &countSite{server: a.cert}
	s.ts = audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.rewrite != nil {
			s.rewrite(r)
		}
		rec := httptest.NewRecorder()
		real.ServeHTTP(rec, r)
		if s.alter != nil {
			s.alter(rec)
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
	}), auditor.ServerTLS(a.cert.TLS, m.cert.FP))
	a.ts = s.ts
	return s, a
}

func TestCaseCount_IsTheAuditorsOwnCountSignedAndBoundToTheRequest_FR_AUD_05(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "318/2026", "7/2026")
	s, a := newCountSite(t, m)
	sender := m.sender(t, s.ts.URL, s.server, a.key.Public())
	send(t, sender, audittest.Preamble+3)
	// Saved but not sent: the Auditor does not count it.
	m.append(t, "318/2026")

	blocks := m.chain.Blocks
	want := blocks[audittest.Preamble+1] // the second block of 318/2026
	first, err := sender.CaseCount(context.Background(), "318/2026")
	if err != nil {
		t.Fatalf("CaseCount: %v", err)
	}
	if first.CaseRef != "318/2026" || first.Count != 2 || first.LastCode != want.Code || first.Alg != ledger.Alg || first.Held {
		t.Fatalf("CaseCount = %+v, want 2 blocks ending in block %d, not held", first, want.N)
	}
	if !first.Time.Equal(audittest.Time) {
		t.Errorf("time = %s, want the Auditor's clock in whole seconds %s", first.Time, audittest.Time)
	}
	if err := first.Verify(a.key.Public()); err != nil {
		t.Fatal(err)
	}
	second, err := sender.CaseCount(context.Background(), "318/2026")
	if err != nil {
		t.Fatalf("CaseCount: %v", err)
	}
	if len(first.Nonce) < 16 || first.Nonce == second.Nonce {
		t.Fatalf("nonces %q and %q: each request needs a new random one", first.Nonce, second.Nonce)
	}
	none, err := sender.CaseCount(context.Background(), "999/2026")
	if err != nil || none.Count != 0 || none.LastCode != ([32]byte{}) || none.CaseRef != "999/2026" {
		t.Fatalf("CaseCount of an unknown case = %+v, %v; want 0 blocks", none, err)
	}
}

func TestCaseCount_AForgedOldOrOtherAnswerIsRefused_FR_AUD_05(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "7/2026")
	s, a := newCountSite(t, m)
	sender := m.sender(t, s.ts.URL, s.server, a.key.Public())
	send(t, sender, audittest.Preamble+2)

	var old []byte
	s.alter = func(rec *httptest.ResponseRecorder) { old = append([]byte(nil), rec.Body.Bytes()...) }
	if _, err := sender.CaseCount(context.Background(), "318/2026"); err != nil {
		t.Fatalf("CaseCount: %v", err)
	}

	body := func(rec *httptest.ResponseRecorder, b []byte) {
		rec.Body.Reset()
		rec.Body.Write(b)
	}
	edit := func(f func(c *ledger.CaseCount)) func(*httptest.ResponseRecorder) {
		return func(rec *httptest.ResponseRecorder) {
			var c ledger.CaseCount
			if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
				t.Error(err)
				return
			}
			f(&c)
			b, err := json.Marshal(c)
			if err != nil {
				t.Error(err)
			}
			body(rec, b)
		}
	}
	forger := audittest.NewECDSA(t)
	for name, tc := range map[string]struct {
		rewrite func(*http.Request)
		alter   func(*httptest.ResponseRecorder)
	}{
		"an old answer given again": {alter: func(rec *httptest.ResponseRecorder) { body(rec, old) }},
		// The Auditor's own signature over the other case, with this request's nonce.
		"the count of another case": {rewrite: func(r *http.Request) { r.URL.Path, r.URL.RawPath = "/cases/7/2026", "/cases/7%2F2026" }},
		"a changed count":           {alter: edit(func(c *ledger.CaseCount) { c.Count++ })},
		"signed by another key": {alter: edit(func(c *ledger.CaseCount) {
			b, err := c.Bytes()
			if err != nil {
				t.Error(err)
			}
			h := sha256.Sum256(b)
			if c.Sig, err = ecdsa.SignASN1(rand.Reader, forger, h[:]); err != nil {
				t.Error(err)
			}
		})},
		"not an answer":   {alter: func(rec *httptest.ResponseRecorder) { body(rec, []byte("ok")) }},
		"an error status": {alter: func(rec *httptest.ResponseRecorder) { rec.Code = http.StatusInternalServerError }},
	} {
		s.rewrite, s.alter = tc.rewrite, tc.alter
		if c, err := sender.CaseCount(context.Background(), "318/2026"); err == nil {
			t.Errorf("%s was accepted: %+v", name, c)
		}
	}
}

func TestCaseCount_RequestWithoutAProperNonceIsRefused_FR_AUD_05(t *testing.T) {
	t.Parallel()
	m := newMain(t)
	s, _ := newCountSite(t, m)
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, Certificates: []tls.Certificate{m.cert.TLS}}}
	t.Cleanup(tr.CloseIdleConnections)
	client := &http.Client{Transport: tr}
	status := func(query string) int {
		t.Helper()
		res, err := client.Get(s.ts.URL + "/cases/318%2F2026" + query)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if got := status("?nonce=000102030405060708090a0b0c0d0e0f"); got != http.StatusOK {
		t.Fatalf("GET with a nonce = %d, want 200", got)
	}
	for name, q := range map[string]string{"no nonce": "", "empty": "?nonce=", "too long": "?nonce=" + strings.Repeat("a", 65)} {
		if got := status(q); got != http.StatusBadRequest {
			t.Errorf("%s: GET = %d, want 400", name, got)
		}
	}
}
