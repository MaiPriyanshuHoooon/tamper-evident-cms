package main_test

import (
	"bufio"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func (s *site) dialTLS(t *testing.T) *tls.Conn {
	t.Helper()
	cfg := s.client().Transport.(*http.Transport).TLSClientConfig
	c, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", s.addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestServe_TLS13Only_NFR_SEC_02(t *testing.T) {
	s := newSite(t)
	s.start(t)
	res, _ := s.do(t, "GET", "/", nil, nil)
	if res.TLS == nil || res.TLS.Version != tls.VersionTLS13 {
		t.Fatalf("connection = %+v, want TLS 1.3", res.TLS)
	}
	old := s.client(func(c *tls.Config) { c.MaxVersion = tls.VersionTLS12 })
	if res, err := old.Get(s.url + "/"); err == nil {
		res.Body.Close()
		t.Fatal("a TLS 1.2 connection was accepted")
	}
	plain := &http.Client{Timeout: 5 * time.Second}
	if res, err := plain.Get("http://" + s.addr + "/"); err == nil {
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode < 400 || strings.Contains(string(b), indexMark) {
			t.Fatalf("a plain HTTP request was served: %d %s", res.StatusCode, b)
		}
	}
}

func TestServe_LimitsSizeAndTimeOfARequest(t *testing.T) {
	s := newSite(t)
	s.start(t)

	t.Run("a header of 100 KiB is refused", func(t *testing.T) {
		req, err := http.NewRequest("GET", s.url+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Large", strings.Repeat("a", 100<<10))
		res, err := s.client().Do(req)
		if err != nil {
			return // the server closed the connection
		}
		res.Body.Close()
		if res.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
			t.Fatalf("status %d, want 431", res.StatusCode)
		}
	})

	// closedWithin sends text and then nothing more: the server must hang up.
	closedWithin := func(t *testing.T, text string, limit time.Duration) {
		t.Helper()
		c := s.dialTLS(t)
		if _, err := c.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		if err := c.SetReadDeadline(time.Now().Add(limit)); err != nil {
			t.Fatal(err)
		}
		_, err := io.ReadAll(c)
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			t.Fatalf("the connection was still open after %v", limit)
		}
	}
	t.Run("a header that never ends", func(t *testing.T) {
		t.Parallel()
		closedWithin(t, "GET / HTTP/1.1\r\nHost: cms\r\nX-Slow: ", 25*time.Second)
	})
	t.Run("a body that never ends", func(t *testing.T) {
		t.Parallel()
		closedWithin(t, "POST /api/sign-in HTTP/1.1\r\nHost: cms\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{", 75*time.Second)
	})
}

// sources returns the values of a directive, or those of default-src.
func sources(csp map[string][]string, name string) []string {
	if v, ok := csp[name]; ok {
		return v
	}
	return csp["default-src"]
}

func TestServe_SecurityHeadersOnEveryAnswer(t *testing.T) {
	s := newSite(t)
	s.start(t)
	for _, path := range []string{"/", "/assets/index-D4sh8x2Q.js", "/api/me", "/api/nope", "/nope.png"} {
		res, _ := s.do(t, "GET", path, nil, nil)
		csp := map[string][]string{}
		for _, d := range strings.Split(res.Header.Get("Content-Security-Policy"), ";") {
			if f := strings.Fields(d); len(f) > 0 {
				csp[f[0]] = f[1:]
			}
		}
		if len(csp) == 0 {
			t.Fatalf("%s: no Content-Security-Policy", path)
		}
		// within: every source of the directive is one of allowed, and there is one.
		within := func(name string, allowed ...string) {
			t.Helper()
			got := sources(csp, name)
			if len(got) == 0 {
				t.Errorf("%s: %s allows anything", path, name)
			}
			for _, v := range got {
				if !slices.Contains(allowed, v) {
					t.Errorf("%s: %s allows %s", path, name, v)
				}
			}
		}
		within("default-src", "'self'", "'none'")
		within("script-src", "'self'", "'none'")
		within("style-src", "'self'", "'none'")
		within("img-src", "'self'", "'none'", "data:")
		within("font-src", "'self'", "'none'", "data:")
		within("object-src", "'none'")
		// These two do not fall back to default-src.
		if !slices.Equal(csp["frame-ancestors"], []string{"'none'"}) {
			t.Errorf("%s: frame-ancestors = %v, want 'none'", path, csp["frame-ancestors"])
		}
		for _, name := range []string{"base-uri", "form-action"} {
			if v := csp[name]; len(v) != 1 || (v[0] != "'none'" && v[0] != "'self'") {
				t.Errorf("%s: %s = %v, want 'none' or 'self'", path, name, v)
			}
		}
		// The pages call their own server and the signing program, and nothing else.
		got := slices.Clone(sources(csp, "connect-src"))
		slices.Sort(got)
		if want := []string{"'self'", "http://127.0.0.1:47615"}; !slices.Equal(got, want) {
			t.Errorf("%s: connect-src = %v, want %v", path, got, want)
		}
		// On the page itself the script must be allowed to load.
		if !slices.Contains(sources(csp, "script-src"), "'self'") {
			t.Errorf("%s: the page's own script is blocked", path)
		}
		if v := res.Header.Get("X-Content-Type-Options"); v != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q", path, v)
		}
		if v := res.Header.Get("Referrer-Policy"); v != "no-referrer" && v != "same-origin" {
			t.Errorf("%s: Referrer-Policy = %q", path, v)
		}
		if v := res.Header.Get("Strict-Transport-Security"); !strings.HasPrefix(v, "max-age=") || strings.HasPrefix(v, "max-age=0") {
			t.Errorf("%s: Strict-Transport-Security = %q", path, v)
		}
		if v := res.Header.Get("Access-Control-Allow-Origin"); v != "" {
			t.Errorf("%s: other sites are let in: %q", path, v)
		}
	}
}

func TestServe_BuiltPagesAndTheirCaching(t *testing.T) {
	s := newSite(t)
	s.start(t)
	for _, tc := range []struct {
		path, mark, kind string
		cache            func(string) bool
	}{
		{"/", indexMark, "text/html", notCached},
		{"/assets/index-D4sh8x2Q.js", scriptMark, "javascript", cachedForEver},
		{"/assets/index-Bq7k1LmZ.css", "margin", "text/css", cachedForEver},
		{"/robots.txt", "User-agent", "text/plain", func(v string) bool { return !strings.Contains(v, "immutable") }},
		// Addresses of pages get the index, and it is not cached there either.
		{"/custody", indexMark, "text/html", notCached},
		{"/cases/open/318", indexMark, "text/html", notCached},
	} {
		res, body := s.do(t, "GET", tc.path, nil, nil)
		if res.StatusCode != http.StatusOK || !strings.Contains(body, tc.mark) {
			t.Errorf("GET %s: %d %.80q", tc.path, res.StatusCode, body)
			continue
		}
		if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, tc.kind) {
			t.Errorf("GET %s: Content-Type %q, want %s", tc.path, ct, tc.kind)
		}
		if v := res.Header.Get("Cache-Control"); !tc.cache(v) {
			t.Errorf("GET %s: Cache-Control %q", tc.path, v)
		}
	}
}

func notCached(v string) bool {
	return strings.Contains(v, "no-cache") || strings.Contains(v, "no-store")
}

func cachedForEver(v string) bool {
	return strings.Contains(v, "max-age=31536000") && strings.Contains(v, "immutable")
}

func TestServe_NoPageForWhatIsNotAPage(t *testing.T) {
	s := newSite(t)
	s.start(t)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/assets/index-GONE0000.js"}, // a missing file is not the index: the browser would run HTML
		{"GET", "/favicon.png"},
		{"GET", "/api"},
		{"GET", "/api/"},
		{"GET", "/api/nope"},
		{"GET", "/api/cases/318"},
		{"POST", "/api/nope"},
		{"POST", "/custody"},
		{"GET", "/assets"},
		{"GET", "/assets/"},
	} {
		res, body := s.do(t, tc.method, tc.path, nil, map[string]string{"Accept": "text/html"})
		want := res.StatusCode == http.StatusNotFound || (tc.method == "POST" && res.StatusCode == http.StatusMethodNotAllowed)
		if !want {
			t.Errorf("%s %s: status %d, want 404", tc.method, tc.path, res.StatusCode)
		}
		if strings.Contains(body, indexMark) || strings.Contains(body, "index-D4sh8x2Q") {
			t.Errorf("%s %s: answered with the page or a listing: %.200q", tc.method, tc.path, body)
		}
		if ct := res.Header.Get("Content-Type"); strings.Contains(ct, "text/html") {
			t.Errorf("%s %s: Content-Type %q, want JSON or text", tc.method, tc.path, ct)
		}
	}
}

func TestServe_NothingOutsideTheWebFolder(t *testing.T) {
	s := newSite(t)
	if err := os.Symlink(filepath.Join(s.dir, "outside.txt"), filepath.Join(s.web, "assets", "leak.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(s.dir, filepath.Join(s.web, "up")); err != nil {
		t.Fatal(err)
	}
	s.start(t)
	// Written by hand: an HTTP client would tidy the path before sending it.
	for _, path := range []string{
		"/../outside.txt", "/assets/../../outside.txt", "/%2e%2e/outside.txt", "/assets/%2e%2e%2f%2e%2e%2foutside.txt",
		"/..%2foutside.txt", "/assets/..%5c..%5coutside.txt", "//" + s.dir + "/outside.txt",
		"/assets/leak.txt", "/up/outside.txt", "/up/server.key", "/up/totp.key",
	} {
		c := s.dialTLS(t)
		if _, err := c.Write([]byte("GET " + path + " HTTP/1.1\r\nHost: " + s.addr + "\r\nConnection: close\r\n\r\n")); err != nil {
			t.Fatal(err)
		}
		if err := c.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		r := bufio.NewReader(c)
		res, err := http.ReadResponse(r, nil)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		b, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if strings.Contains(string(b), secretMark) || strings.Contains(string(b), "PRIVATE KEY") {
			t.Errorf("GET %s served a file from outside the web folder: %d", path, res.StatusCode)
		}
		s.noSecrets(t, string(b))
	}
}

// The endpoints are wired with the configured keys, roots and origin.
func TestServe_SignInWorksOverTLS_FR_AUTH_01(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	o := s.addOfficer(t, "u-analyst", signs)
	p := s.start(t)

	if res := s.signIn(t, o, "https://elsewhere.example"); res.StatusCode != http.StatusForbidden {
		t.Fatalf("sign-in from another site: %d, want 403", res.StatusCode)
	}
	res := s.signIn(t, o, s.url)
	if res.StatusCode != http.StatusNoContent || len(res.Cookies()) != 1 {
		t.Fatalf("sign-in: %d with %d cookies\n%s", res.StatusCode, len(res.Cookies()), p.out)
	}
	cookie := res.Cookies()[0]
	me, body := s.do(t, "GET", "/api/me", nil, map[string]string{"Cookie": cookie.Name + "=" + cookie.Value})
	if me.StatusCode != http.StatusOK || !strings.Contains(body, `"u-analyst"`) {
		t.Fatalf("GET /api/me: %d %s", me.StatusCode, body)
	}
	p.signal(t)
	p.wantStopped(t, 20*time.Second)
	s.noSecrets(t, p.out.String())
	if strings.Contains(p.out.String(), cookie.Value) {
		t.Error("the log holds a session token")
	}
}
