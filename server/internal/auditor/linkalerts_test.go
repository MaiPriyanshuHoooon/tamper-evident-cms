package auditor_test

// What the main server is told so that the Lab Manager sees alerts in the app (FR-ALR-01, FR-ALR-04; SDS 11,
// "Main → Auditor GET /alerts"). The answers on the main server's pages are in api/alerts_test.go.

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func (s *site) linkGet(t *testing.T, path string, certified bool) (int, string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.TLS = &tls.ConnectionState{}
	if certified {
		r.TLS.PeerCertificates = []*x509.Certificate{{}} // ServerTLS has verified it
	}
	rec := httptest.NewRecorder()
	s.aud.Handler().ServeHTTP(rec, r)
	return rec.Code, rec.Body.String()
}

func TestLinkAlerts_GivesAlertsAndDifferencesWithoutTheCommandLines_FR_ALR_01(t *testing.T) {
	t.Parallel()
	s, _, _ := heldCase(t)
	if code := s.call(t, "/dblog", byHandRecord("h.1", 1), true); code != http.StatusNoContent {
		t.Fatalf("POST /dblog: %d", code)
	}
	for _, path := range []string{"/alerts", "/incidents"} {
		if code, _ := s.linkGet(t, path, false); code != http.StatusForbidden {
			t.Errorf("GET %s without the main server's certificate: %d, want 403", path, code)
		}
		code, body := s.linkGet(t, path, true)
		if code != http.StatusOK {
			t.Fatalf("GET %s: %d %q", path, code, body)
		}
		for _, want := range []string{caseA, "seal_no", "S-1001", "S-9999"} {
			if !strings.Contains(body, want) {
				t.Errorf("GET %s lacks %q: %s", path, want, body)
			}
		}
		// A logged statement can hold anything an operator typed: it stays on the Auditor server.
		if strings.Contains(body, "UPDATE items") {
			t.Errorf("GET %s holds a line of the command log: %s", path, body)
		}
	}
}
