package main_test

// The running program against a real Auditor server: the audit entries reach it (FR-LOG-01).

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// realAuditor replaces the stand-in Auditor of the site with the real one, on its own database.
func (s *site) realAuditor(t *testing.T) (count func(query string) int) {
	t.Helper()
	mainCert := readCert(t, s.config["tls_cert"].(string))
	u, admin := audittest.NewDB(t)
	key := audittest.Key(t)
	server := audittest.NewCert(t, "auditor")
	a := auditor.New(dbtest.As(t, u, "cms_auditor"), key, time.Now, s.dscPool())
	ts := audittest.ServeTLS(t, a.Handler(), auditor.ServerTLS(server.TLS, sha256.Sum256(mainCert)))
	s.config["auditor_url"] = ts.URL
	s.config["auditor_fingerprint"] = hex.EncodeToString(server.FP[:])
	s.config["auditor_key"] = s.file(t, "real-auditor.pub", publicPEM(t, key.Public()), 0o644)
	return func(query string) (n int) {
		t.Helper()
		if err := admin.QueryRowContext(context.Background(), query).Scan(&n); err != nil {
			return -1 // the table is not there
		}
		return n
	}
}

func TestServe_SendsItsAuditEntriesToTheAuditor_FR_LOG_01(t *testing.T) {
	s := newSite(t)
	onAuditor := s.realAuditor(t)
	s.start(t)
	res, _ := s.do(t, "GET", "/api/users", nil, nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/users without a session: %d", res.StatusCode)
	}
	eventually(t, 20*time.Second, "the refused request is in the Auditor's audit log", func() bool {
		return onAuditor(`SELECT count(*) FROM audit_log WHERE result LIKE 'refused%'`) == 1
	})
	eventually(t, 10*time.Second, "the queue of the main server is empty", func() bool {
		return s.count(t, `SELECT count(*) FROM audit_queue`) == 0
	})
}

// readCert is the DER of the certificate in a PEM file.
func readCert(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := pem.Decode(raw)
	if b == nil {
		t.Fatalf("%s: no certificate", path)
	}
	return b.Bytes
}

func (s *site) dscPool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(s.dscCA.cert)
	return p
}
