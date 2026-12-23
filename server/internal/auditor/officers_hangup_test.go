package auditor_test

// Anyone can show some certificate to the officers' address and hang up. Such a call is still refused for its
// certificate, and it stays under the limit of the audit log (M7 security audit, A1; FR-LOG-01).

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestOfficers_CallersWhoHangUpStayUnderTheLimit_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	door := s.aud.Officers()
	stranger := audittest.NewCert(t, "stranger")
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for range 70 {
		r := httptest.NewRequest(http.MethodGet, "/releases/318%2F2026?nonce=n", nil).WithContext(gone)
		r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{stranger.Leaf}}
		door.ServeHTTP(httptest.NewRecorder(), r)
	}
	got := auditLog(t, s.aud)
	if len(got) != 61 || got[0].Result != "refused:certificate" || got[60].Action != "audit.limit" {
		t.Fatalf("%d entries, first %q: want 60 refusals for the certificate and the notice of the limit", len(got), got[0].Result)
	}
}
