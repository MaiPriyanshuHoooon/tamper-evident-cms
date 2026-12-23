package auditor_test

// The use of a withdrawn DSC of a known officer must show in the audit log, however many strangers call the
// officers' address at the same time (M7 security audit, B3; FR-LOG-01).

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestOfficers_StrangersDoNotHideAWithdrawnDSC_FR_LOG_01(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	audittest.StoreList(t, d.admin, d.pki.List(audittest.Time.Add(-time.Minute), d.pki.Revoked(audittest.IO.Cert, audittest.Time.Add(-time.Hour))))
	door := d.a.Officers()
	call := func(cert *x509.Certificate, address string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/releases/318%2F2026?nonce=n", nil)
		r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
		r.RemoteAddr = address + ":4000"
		rec := httptest.NewRecorder()
		door.ServeHTTP(rec, r)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("answered %d, want 403", rec.Code)
		}
	}
	stranger := audittest.NewCert(t, "stranger").Leaf
	for i := range 600 { // the limit in all, from 20 addresses
		call(stranger, "10.9.0."+strconv.Itoa(i%20))
	}
	officer, err := x509.ParseCertificate(d.dsc(audittest.IO.Cert).Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	for range 70 {
		call(officer, "10.9.0.1")
	}
	refused, limits := 0, 0
	for _, e := range auditLog(t, d.a) {
		if e.UserID == "unknown" || e.UserID == "" {
			continue
		}
		switch e.Action {
		case "audit.limit":
			limits++
		default:
			refused++
		}
	}
	if refused != 60 || limits != 1 {
		t.Fatalf("%d entries that name the officer and %d notices of its limit, want 60 and 1", refused, limits)
	}
}
