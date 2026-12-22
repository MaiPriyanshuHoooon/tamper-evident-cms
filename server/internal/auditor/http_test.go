package auditor_test

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type httpEnv struct {
	env
	server, main audittest.Cert
	ts           *httptest.Server
}

func newHTTPEnv(t *testing.T) httpEnv {
	t.Helper()
	h := httpEnv{env: newEnv(t), server: audittest.NewCert(t, "auditor"), main: audittest.NewCert(t, "main")}
	h.ts = audittest.ServeTLS(t, h.a.Handler(), auditor.ServerTLS(h.server.TLS, h.main.FP))
	return h
}

// client trusts the Auditor's certificate and offers the certificates given.
func (h httpEnv) client(t *testing.T, maxVersion uint16, certs ...tls.Certificate) *http.Client {
	t.Helper()
	pool := x509.NewCertPool()
	pool.AddCert(h.server.Leaf)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, Certificates: certs, MaxVersion: maxVersion}}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr}
}

func do(t *testing.T, c *http.Client, method, url string, body []byte) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, b
}

func TestPostBlocks_AnswersReceiptOrRefusal_FR_AUD_01(t *testing.T) {
	t.Parallel()
	h := newHTTPEnv(t)
	c := h.client(t, 0, h.main.TLS)
	chain := h.chain(t)
	h.load(t, chain)
	b := chain.Add("318/2026")
	status, body := do(t, c, "POST", h.ts.URL+"/blocks", b.Envelope)
	if status != http.StatusOK {
		t.Fatalf("POST /blocks = %d %s", status, body)
	}
	var r ledger.Receipt
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	if r.N != audittest.Preamble+1 || r.Code != b.Code || r.CaseRef != "318/2026" || r.CaseSeq != 1 {
		t.Fatalf("receipt = %+v", r)
	}
	if err := r.Verify(h.key.Public()); err != nil {
		t.Fatal(err)
	}
	gap := chain.Envelope("318/2026", "n")
	gap.N += 7
	status, _ = do(t, c, "POST", h.ts.URL+"/blocks", chain.Block(gap).Envelope)
	if status != http.StatusConflict {
		t.Fatalf("a refused block answered %d, want 409", status)
	}
	if count(t, h.admin, "blocks") != audittest.Preamble+1 {
		t.Fatal("the refused block was stored")
	}
}

func TestPostBlocks_OnlyTheMainServersCertificate_NFR_SEC_02(t *testing.T) {
	t.Parallel()
	h := newHTTPEnv(t)
	b := h.chain(t).Blocks[0]
	// Same name as the main server's certificate, another key.
	impostor := audittest.NewCert(t, "main")
	for name, c := range map[string]*http.Client{
		"no certificate":      h.client(t, 0),
		"another certificate": h.client(t, 0, impostor.TLS),
		"the server's own":    h.client(t, 0, h.server.TLS),
		"TLS 1.2":             h.client(t, tls.VersionTLS12, h.main.TLS),
	} {
		res, err := c.Post(h.ts.URL+"/blocks", "application/json", bytes.NewReader(b.Envelope))
		if err == nil {
			res.Body.Close()
			t.Errorf("%s: answered %d, want the TLS connection refused", name, res.StatusCode)
		}
	}
	// Plain HTTP to the same port.
	res, err := http.Post(strings.Replace(h.ts.URL, "https:", "http:", 1)+"/blocks", "application/json", bytes.NewReader(b.Envelope))
	if err == nil {
		res.Body.Close()
		if res.StatusCode == http.StatusOK {
			t.Error("plain HTTP was answered with 200")
		}
	}
	if count(t, h.admin, "blocks") != 0 {
		t.Fatal("a block from a refused caller was stored")
	}
	if status, body := do(t, h.client(t, 0, h.main.TLS), "POST", h.ts.URL+"/blocks", b.Envelope); status != 200 {
		t.Fatalf("the main server = %d %s", status, body)
	}
}

// Mounted without TLS by mistake, the handler still takes no block.
func TestHandler_WithoutTLSRefuses_NFR_SEC_02(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ts := httptest.NewServer(e.a.Handler())
	t.Cleanup(ts.Close)
	status, _ := do(t, ts.Client(), "POST", ts.URL+"/blocks", e.chain(t).Blocks[0].Envelope)
	if status != http.StatusForbidden {
		t.Errorf("POST over plain HTTP = %d, want 403", status)
	}
	if count(t, e.admin, "blocks") != 0 {
		t.Fatal("a block sent over plain HTTP was stored")
	}
}

func TestHandler_BodyLimitMethodsAndPaths_FR_AUD_01(t *testing.T) {
	t.Parallel()
	h := newHTTPEnv(t)
	c := h.client(t, 0, h.main.TLS)
	if auditor.MaxBlockBytes != 2<<20 {
		t.Fatalf("MaxBlockBytes = %d, want 2 MiB: a 1 MiB content (ledger limit) plus certificates and signatures must fit", auditor.MaxBlockBytes)
	}
	if status, _ := do(t, c, "POST", h.ts.URL+"/blocks", bytes.Repeat([]byte("a"), auditor.MaxBlockBytes+1)); status != http.StatusRequestEntityTooLarge {
		t.Errorf("body over the limit = %d, want 413", status)
	}
	for _, m := range []string{"GET", "PUT", "DELETE", "PATCH"} {
		if status, _ := do(t, c, m, h.ts.URL+"/blocks", nil); status != http.StatusMethodNotAllowed {
			t.Errorf("%s /blocks = %d, want 405", m, status)
		}
	}
	for _, p := range []string{"/", "/block", "/blocks/1"} {
		if status, _ := do(t, c, "POST", h.ts.URL+p, nil); status != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", p, status)
		}
	}
	if count(t, h.admin, "blocks") != 0 {
		t.Fatal("something was stored")
	}
	// A large but honest block (a long certificate chain) passes.
	chain := h.chain(t)
	h.load(t, chain)
	large := chain.Envelope("318/2026", "n")
	certs := large.Signatures[0].Certs
	for len(strings.Join(certs, "")) < 200_000 {
		certs = append(certs, certs[1]) // the root again and again
	}
	large.Signatures[0].Certs = certs
	big := chain.Block(large)
	if status, body := do(t, c, "POST", h.ts.URL+"/blocks", big.Envelope); status != 200 {
		t.Fatalf("a 200 kB block = %d %s", status, body)
	}
}

// postAt sends one block with the main server's clock in the Cms-Server-Time header ("" for none).
func postAt(t *testing.T, c *http.Client, url, clock string, body []byte) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest("POST", url+"/blocks", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if clock != "" {
		req.Header.Set("Cms-Server-Time", clock)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, b
}

// Check 6 over HTTP: the main server's clock is read from Cms-Server-Time, RFC 3339 in UTC.
func TestPostBlocks_ReadsTheMainServersClock_FR_AUD_11(t *testing.T) {
	t.Parallel()
	h := newHTTPEnv(t)
	c := h.client(t, 0, h.main.TLS)
	chain := h.chain(t)
	h.load(t, chain)
	for _, v := range []struct {
		clock string
		late  bool
	}{
		{"2026-12-15T09:00:00Z", false},
		{"2026-12-15T09:00:59Z", false},
		{"2026-12-15T09:01:02Z", true},
		{"2026-12-15T08:58:58Z", true},
		{"", true},
		{"yesterday", true},
	} {
		b := chain.Add("")
		res, body := postAt(t, c, h.ts.URL, v.clock, b.Envelope)
		var r ledger.Receipt
		if res.StatusCode != http.StatusOK || json.Unmarshal(body, &r) != nil {
			t.Fatalf("clock %q: %d %s (the block is stored)", v.clock, res.StatusCode, body)
		}
		if r.N != b.N || r.Late != v.late {
			t.Errorf("clock %q: late = %v, want %v", v.clock, r.Late, v.late)
		}
		if err := r.Verify(h.key.Public()); err != nil {
			t.Fatal(err)
		}
	}
}

// A refusal says which check failed: status 409 and JSON {"check": n, "error": text}.
func TestPostBlocks_RefusalNamesTheCheck_FR_AUD_11(t *testing.T) {
	t.Parallel()
	h := newHTTPEnv(t)
	c := h.client(t, 0, h.main.TLS)
	chain := h.chain(t)
	p := chain.Propose(audittest.SA, audittest.TL, "Team Lead", true)
	h.load(t, chain)
	gap := chain.Envelope("", "n")
	gap.N++
	forged := chain.Confirmation(audittest.LM, p)
	forged.Signatures = []ledger.Signature{h.pki.Sign(audittest.IO.Cert, audittest.LM.ID, forged.Content)}
	for check, b := range map[int]ledger.Block{
		1: chain.Block(gap),
		4: chain.Make(forged),
		5: chain.Make(chain.Confirmation(audittest.SA, p)),
	} {
		res, body := postAt(t, c, h.ts.URL, "2026-12-15T09:00:00Z", b.Envelope)
		var got struct {
			Check int    `json:"check"`
			Error string `json:"error"`
		}
		if res.StatusCode != http.StatusConflict || json.Unmarshal(body, &got) != nil {
			t.Fatalf("check %d: answered %d %s, want 409 with JSON", check, res.StatusCode, body)
		}
		if res.Header.Get("Content-Type") != "application/json" || got.Check != check || got.Error == "" {
			t.Errorf("check %d: answer %s (%s)", check, body, res.Header.Get("Content-Type"))
		}
	}
	if count(t, h.admin, "blocks") != len(chain.Blocks) {
		t.Fatal("a refused block was stored")
	}
}

// The Auditor takes exactly what the main server may save (one constant).
func TestMaxBlockBytes_IsTheLedgersLimit_FR_AUD_11(t *testing.T) {
	t.Parallel()
	if auditor.MaxBlockBytes != ledger.MaxEnvelopeBytes {
		t.Fatalf("auditor %d, ledger %d", auditor.MaxBlockBytes, ledger.MaxEnvelopeBytes)
	}
}
