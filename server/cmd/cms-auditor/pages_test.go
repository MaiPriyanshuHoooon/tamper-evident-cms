// The Auditor's own screens (F6.14, FR-AUD-09): served by cms-auditor on an address of their own, with the main
// server and its database off (in these tests nothing answers for them at all).
//
// Four further settings, all or none, so that a server without screens starts as before:
//
//	screens_listen  address of the pages; not the address of the main server's link
//	screens_origin  their address as a browser writes it, https://…
//	totp_key        32-byte key file, mode 0600, that seals the authenticator secrets
//	web             folder of the built pages
//
// The pages use tls_cert and tls_key, and ask no client certificate.
package main_test

import (
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var screenSettings = []string{"screens_listen", "screens_origin", "totp_key", "web"}

// screens adds the settings of the pages to an installation and returns their address and the key.
func (s *install) screens(t *testing.T) (addr string, key []byte) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr = l.Addr().String()
	l.Close()
	key = make([]byte, 32)
	rand.Read(key)
	web := t.TempDir()
	write(t, filepath.Join(web, "index.html"), []byte("<title>auditor pages</title>"))
	s.config["screens_listen"] = addr
	s.config["screens_origin"] = "https://auditor.lab.example"
	s.config["totp_key"] = write(t, filepath.Join(s.dir, "totp.key"), key)
	s.config["web"] = web
	return addr, key
}

// browser trusts the server's certificate and has none of its own.
func (s *install) browser(t *testing.T) *http.Client {
	t.Helper()
	raw, err := os.ReadFile(s.config["tls_cert"].(string))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(raw)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr, Timeout: 10 * time.Second}
}

func fetch(t *testing.T, c *http.Client, url string) (*http.Response, string) {
	t.Helper()
	var res *http.Response
	var err error
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if res, err = c.Get(url); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("GET %s: %v", url, err)
		}
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

func TestServe_ThePagesWorkWithoutTheMainServer_FR_AUD_09(t *testing.T) {
	t.Parallel()
	s := newInstall(t)
	addr, key := s.screens(t)
	listening, code, out := s.serve(t)
	if !listening {
		t.Fatalf("serve ended with %d:\n%s", code, out)
	}
	c := s.browser(t)
	res, body := fetch(t, c, "https://"+addr+"/")
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "auditor pages") ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") || res.TLS.Version != tls.VersionTLS13 {
		t.Errorf("GET /: %d %q %v", res.StatusCode, body, res.Header)
	}
	if res, body := fetch(t, c, "https://"+addr+"/api/me"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /api/me without a session: %d %q, want 401", res.StatusCode, body)
	}
	for _, path := range []string{"/holds", "/incidents", "/system-blocks"} {
		if _, body := fetch(t, c, "https://"+addr+path); !strings.Contains(body, "auditor pages") {
			t.Errorf("GET %s on the pages' address: %q, want only a page", path, body)
		}
	}
	// The link of the main server keeps to the main server's certificate.
	if res, err := s.browser(t).Get("https://" + s.addr + "/api/me"); err == nil {
		res.Body.Close()
		t.Errorf("the link answered without a client certificate: %d", res.StatusCode)
	}
	if strings.Contains(out.String(), string(key)) || strings.Contains(out.String(), dbPassword) {
		t.Errorf("a secret is in the output:\n%s", out)
	}
}

func TestConfig_TheScreenSettingsAreAllOrNone_FR_AUD_09(t *testing.T) {
	t.Parallel()
	refused := func(t *testing.T, s *install, name string) {
		t.Helper()
		listening, code, out := s.serve(t)
		if listening || code != 1 || !strings.Contains(out.String(), name) {
			t.Errorf("listening %v, code %d, want a refusal that names %s:\n%s", listening, code, name, out)
		}
	}
	for _, missing := range screenSettings {
		t.Run("without "+missing, func(t *testing.T) {
			t.Parallel()
			s := newInstall(t)
			s.screens(t)
			delete(s.config, missing)
			refused(t, s, missing)
		})
	}
	t.Run("on the address of the link", func(t *testing.T) {
		t.Parallel()
		s := newInstall(t)
		s.screens(t)
		s.config["screens_listen"] = s.addr
		refused(t, s, "screens_listen")
	})
	t.Run("a key that others can read", func(t *testing.T) {
		t.Parallel()
		s := newInstall(t)
		s.screens(t)
		if err := os.Chmod(s.config["totp_key"].(string), 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, s, "totp_key")
	})
	t.Run("a folder of pages that is not there", func(t *testing.T) {
		t.Parallel()
		s := newInstall(t)
		s.screens(t)
		s.config["web"] = filepath.Join(s.dir, "no-pages")
		refused(t, s, "web")
	})
}
