package auditor_test

// Reaching a limit of the audit log means that requests are being left out of it, and somebody floods the
// system. That raises an alert, one for a flood and not one for each minute of it (M7 security audit, B5).

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// limitNotice is the entry of the main server that says a limit was reached.
func limitNotice(no int, user string) map[string]any {
	e := wire(no, user, "alert")
	event := e["event"].(map[string]any)
	event["action"], event["role"], event["target"] = "audit.limit", "", ""
	return e
}

func TestPostEvents_ALimitThatIsReachedRaisesOneAlertForAFlood_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := linkTo(t, s.aud)
	wantAlerts := func(n int, when string) {
		t.Helper()
		if got := ofKind(s.alerts(t), auditor.AlertAuditLog); len(got) != n {
			t.Fatalf("%s: %d alerts, want %d: %+v", when, len(got), n, got)
		}
	}
	l.stored(t, limitNotice(1, ""))
	wantAlerts(1, "the first notice")
	no := 2
	for range 90 { // a flood: a notice each minute
		s.clk.advance(time.Minute)
		l.stored(t, limitNotice(no, ""))
		no++
	}
	wantAlerts(1, "after 90 minutes of one flood")
	l.stored(t, limitNotice(no, "u-7")) // somebody else reaches a limit
	no++
	wantAlerts(2, "the limit of a user")
	s.clk.advance(2 * time.Hour)
	l.stored(t, limitNotice(no, ""))
	wantAlerts(3, "a new flood")
}

func TestOfficers_ALimitThatIsReachedRaisesOneAlert_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	door := s.aud.Officers()
	stranger := audittest.NewCert(t, "stranger")
	for range 70 {
		r := httptest.NewRequest(http.MethodGet, "/releases/318%2F2026?nonce=n", nil)
		r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{stranger.Leaf}}
		door.ServeHTTP(httptest.NewRecorder(), r)
	}
	if got := ofKind(s.alerts(t), auditor.AlertAuditLog); len(got) != 1 {
		t.Fatalf("%d alerts, want 1: %+v", len(got), got)
	}
}
