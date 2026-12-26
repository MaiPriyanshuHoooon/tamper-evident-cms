package main_test

// Finding M5 of the security audit of M9: the command log has an address and a certificate of its own, as the
// gateway has (dblog_listen, dblog_fingerprint: both or none). The main server's certificate is not taken for it.

import (
	"bytes"
	"crypto/tls"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestConfig_TheCommandLogsAddress_FR_ALR_02(t *testing.T) {
	own := audittest.NewCert(t, "dblog")
	fp := hex.EncodeToString(own.FP[:])
	for name, set := range map[string]func(c map[string]any){
		"listen alone":      func(c map[string]any) { c["dblog_listen"] = freePort(t) },
		"fingerprint alone": func(c map[string]any) { c["dblog_fingerprint"] = fp },
		"short fingerprint": func(c map[string]any) { c["dblog_listen"], c["dblog_fingerprint"] = freePort(t), "ab" },
		"the main server's": func(c map[string]any) {
			c["dblog_listen"], c["dblog_fingerprint"] = freePort(t), c["main_fingerprint"]
		},
		"the port of the link": func(c map[string]any) { c["dblog_listen"], c["dblog_fingerprint"] = c["listen"], fp },
		"the port of the gateway": func(c map[string]any) {
			a := freePort(t)
			c["gateway_listen"], c["gateway_fingerprint"] = a, strings.Repeat("ab", 32)
			c["dblog_listen"], c["dblog_fingerprint"] = a, fp
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newInstall(t)
			set(s.config)
			listening, _, out := s.serve(t)
			if listening || !strings.Contains(out.String(), "dblog_") {
				t.Errorf("listening %v:\n%s", listening, out)
			}
		})
	}
}

// post sends an empty set of records to address with the certificate. status is 0 when there is no answer.
func post(address string, cert tls.Certificate) (status int) {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true,
		// The server's certificate is not what is tested here.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, Certificates: []tls.Certificate{cert}}}}
	res, err := client.Post("https://"+address+"/dblog", "text/csv", bytes.NewReader(nil))
	if err != nil {
		return 0
	}
	res.Body.Close()
	return res.StatusCode
}

func TestServe_TakesTheCommandLogOnlyWithItsOwnCertificate_FR_ALR_02(t *testing.T) {
	t.Parallel()
	own, main := audittest.NewCert(t, "dblog"), audittest.NewCert(t, "main")
	s := newInstall(t)
	s.config["main_fingerprint"] = hex.EncodeToString(main.FP[:])
	address := freePort(t)
	s.config["dblog_listen"], s.config["dblog_fingerprint"] = address, hex.EncodeToString(own.FP[:])
	listening, _, out := s.serve(t)
	if !listening {
		t.Fatalf("it does not start:\n%s", out)
	}
	link := s.config["listen"].(string)
	if got := post(address, own.TLS); got != http.StatusNoContent {
		t.Errorf("its own address and certificate: %d, want 204:\n%s", got, out)
	}
	if got := post(address, main.TLS); got != 0 {
		t.Errorf("the main server's certificate on the log's address: %d, want no connection", got)
	}
	if got := post(link, main.TLS); got != http.StatusNotFound {
		t.Errorf("the main server's certificate on the link: %d, want 404", got)
	}
	if got := post(link, own.TLS); got != 0 {
		t.Errorf("the log's certificate on the link: %d, want no connection", got)
	}
}

// Without the two settings the Auditor starts, says so, and takes the command log from nobody.
func TestServe_WithoutAnAddressForTheLogItTakesNone_FR_ALR_02(t *testing.T) {
	t.Parallel()
	main := audittest.NewCert(t, "main")
	s := newInstall(t)
	s.config["main_fingerprint"] = hex.EncodeToString(main.FP[:])
	listening, _, out := s.serve(t)
	if !listening {
		t.Fatalf("it does not start:\n%s", out)
	}
	if got := post(s.config["listen"].(string), main.TLS); got != http.StatusNotFound {
		t.Errorf("POST /dblog with the main server's certificate: %d, want 404", got)
	}
	if !strings.Contains(out.String(), "dblog_listen") {
		t.Errorf("no warning:\n%s", out)
	}
}
