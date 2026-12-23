// The tests of cms-auditor run the built program, as the IT staff will, against
// a database of its own on the test server. The main database is not there:
// the Auditor starts without it (FR-AUD-09).
package main_test

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log"
	"math/big"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

var binary string

func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "cms-auditor-test")
		if err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(dir)
		binary = filepath.Join(dir, "cms-auditor")
		if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
			log.Fatalf("go build: %v\n%s", err, out)
		}
		return m.Run()
	}())
}

const dbPassword = "DbPw-Marker-7731" // the test server trusts local sign-ins, so any password works

type install struct {
	dir, crlDir, addr string
	config            map[string]any
	admin             *sql.DB // the Auditor's database as superuser
	ca                *x509.Certificate
	list              func(number int64) []byte
}

func write(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func asPEM(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

// newInstall is a complete, correct installation of the Auditor server.
func newInstall(t *testing.T) *install {
	t.Helper()
	dbURL, admin := audittest.NewDB(t)
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("cms_auditor", dbPassword)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &install{dir: t.TempDir(), crlDir: t.TempDir(), addr: l.Addr().String(), admin: admin}
	l.Close()

	caKey := audittest.NewECDSA(t)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "DSC Root"},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(1000 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, caKey.Public(), caKey)
	if err != nil {
		t.Fatal(err)
	}
	if s.ca, err = x509.ParseCertificate(der); err != nil {
		t.Fatal(err)
	}
	s.list = func(number int64) []byte {
		t.Helper()
		list, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(number),
			ThisUpdate: time.Now().Add(time.Duration(number-10) * time.Minute), NextUpdate: time.Now().Add(7 * 24 * time.Hour)},
			s.ca, caKey)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	write(t, filepath.Join(s.crlDir, "first.crl"), s.list(1))

	cert := audittest.NewCert(t, "auditor")
	key, err := x509.MarshalPKCS8PrivateKey(cert.TLS.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	signingKey, _ := audittest.KeyFile(t)
	main := audittest.NewCert(t, "main")
	s.config = map[string]any{
		"listen":           s.addr,
		"database":         u.String(),
		"signing_key":      signingKey,
		"tls_cert":         write(t, filepath.Join(s.dir, "tls.crt"), asPEM("CERTIFICATE", cert.Leaf.Raw)),
		"tls_key":          write(t, filepath.Join(s.dir, "tls.key"), asPEM("PRIVATE KEY", key)),
		"main_fingerprint": hex.EncodeToString(main.FP[:]),
		"roots":            write(t, filepath.Join(s.dir, "roots.pem"), asPEM("CERTIFICATE", der)),
		// Nothing listens here; the Auditor starts without the main server.
		"main_database":   "postgres://cms_auditor_ro:" + dbPassword + "@127.0.0.1:1/cms?sslmode=verify-full",
		"crl_dir":         s.crlDir,
		"storage":         t.TempDir(),
		"auditor_address": "10.0.0.9",
		"admins":          map[string]any{"cms_admin_asha": "10.0.0.7"},
	}
	return s
}

func (s *install) file(t *testing.T) string {
	t.Helper()
	raw, err := json.Marshal(s.config)
	if err != nil {
		t.Fatal(err)
	}
	return write(t, filepath.Join(s.dir, "cms-auditor.json"), raw)
}

type output struct {
	mu sync.Mutex
	b  strings.Builder
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

// serve runs "serve" until it listens or ends. listening is false when it ended,
// with its exit code.
func (s *install) serve(t *testing.T) (listening bool, code int, out *output) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out = &output{}
	cmd := exec.CommandContext(ctx, binary, "serve", "-config", s.file(t))
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	done := make(chan struct{})
	go func() { ended <- cmd.Wait(); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		select {
		case err := <-ended:
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("serve ended: %v\n%s", err, out)
			}
			return false, exit.ExitCode(), out
		default:
		}
		if c, err := net.DialTimeout("tcp", s.addr, time.Second); err == nil {
			c.Close()
			return true, 0, out
		}
	}
	t.Fatalf("serve neither listens nor ends:\n%s", out)
	return false, 0, out
}

// The command log is never left unwatched, nor a signature unchecked: a
// configuration without what that needs is refused at start.
func TestConfig_WhatTheLiveAlertNeedsIsRequired_FR_ALR_02(t *testing.T) {
	t.Parallel()
	t.Run("the complete configuration starts", func(t *testing.T) {
		t.Parallel()
		if listening, code, out := newInstall(t).serve(t); !listening {
			t.Fatalf("exit code %d:\n%s", code, out)
		}
	})
	for name, tc := range map[string]struct {
		entry string
		value any // nil: the entry is left out
	}{
		"no crl_dir":                         {"crl_dir", nil},
		"a crl_dir with no list":             {"crl_dir", "empty"},
		"no auditor_address":                 {"auditor_address", nil},
		"an auditor_address with a port":     {"auditor_address", "10.0.0.9:5432"},
		"a name as auditor_address":          {"auditor_address", "auditor.lab"},
		"no admins":                          {"admins", nil},
		"a service account among the admins": {"admins", map[string]any{"cms_app": "10.0.0.7"}},
		"an admin with no address":           {"admins", map[string]any{"cms_admin_asha": ""}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newInstall(t)
			switch {
			case tc.value == nil:
				delete(s.config, tc.entry)
			case tc.value == "empty":
				s.config[tc.entry] = t.TempDir()
			default:
				s.config[tc.entry] = tc.value
			}
			listening, code, out := s.serve(t)
			if listening || code != 1 {
				t.Fatalf("listening %v, exit code %d, want refused with 1:\n%s", listening, code, out)
			}
			if text := out.String(); !strings.Contains(text, tc.entry) || strings.Contains(text, dbPassword) {
				t.Errorf("the message must name %s and no password:\n%s", tc.entry, text)
			}
		})
	}
}

// A new list put in the folder is used without a restart (SDS §8).
func TestServe_LoadsANewListWhileItRuns_FR_AUD_11(t *testing.T) {
	t.Parallel()
	s := newInstall(t)
	listening, code, out := s.serve(t)
	if !listening {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	lists := func() (n int) {
		t.Helper()
		if err := s.admin.QueryRow(`SELECT count(*) FROM revocation_lists`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	wait := func(want int) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); lists() != want; time.Sleep(100 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d lists stored, want %d:\n%s", lists(), want, out)
			}
		}
	}
	wait(1)
	write(t, filepath.Join(s.crlDir, "broken.crl"), []byte("not a list"))
	write(t, filepath.Join(s.crlDir, "second.crl"), s.list(2))
	wait(2)
}
