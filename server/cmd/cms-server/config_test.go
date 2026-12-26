package main_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// refused expects exit code 1 and a message that names every one of names.
func refused(t *testing.T, s *site, command string, args []string, names ...string) {
	t.Helper()
	code, out := run(t, append([]string{command}, args...)...)
	if code != 1 {
		t.Errorf("%s: exit code %d, want 1:\n%s", command, code, out)
	}
	for _, n := range names {
		if !strings.Contains(out, n) {
			t.Errorf("%s: the message does not name %q:\n%s", command, n, out)
		}
	}
	s.noSecrets(t, out)
}

func TestCheck_AcceptsAGoodInstallationWithoutStarting(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	// The port is taken, so a check that listens would fail.
	l, err := net.Listen("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	s.auditor.mode.Store(auditorDown) // the Auditor need not be there

	code, out := run(t, "check", "-config", s.write(t))
	if code != 0 {
		t.Fatalf("check: exit code %d:\n%s", code, out)
	}
	if n := s.count(t, `SELECT count(*) FROM revocation_lists`) + s.count(t, `SELECT count(*) FROM receipts`); n != 0 {
		t.Fatalf("check wrote %d rows; it only checks", n)
	}
	if s.auditor.calls.Load() != 0 {
		t.Fatal("check sent blocks to the Auditor")
	}
	s.noSecrets(t, out)
}

// Every entry is required, and both check and serve name the one that is missing.
func TestConfig_MissingEntryIsRefusedByName(t *testing.T) {
	s := newSite(t)
	// A copy of the names: the map is changed inside the loop.
	for _, name := range slices.Collect(maps.Keys(s.config)) {
		value := s.config[name]
		for _, missing := range []bool{true, false} {
			if missing {
				delete(s.config, name)
			} else {
				s.config[name] = ""
			}
			path := s.write(t)
			refused(t, s, "check", []string{"-config", path}, name)
			refused(t, s, "serve", []string{"-config", path}, name)
			s.config[name] = value
		}
	}
}

func TestConfig_WrongEntryIsRefusedByName(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other := newKey(t)
	_, otherLeaf := tlsCert(t, nil)
	plain := s.file(t, "plain.txt", []byte("not a certificate"), 0o600)
	key32 := random(t, 32)
	link := filepath.Join(s.dir, "link.key")
	if err := os.Symlink(s.config["lock_key"].(string), link); err != nil {
		t.Fatal(err)
	}
	emptyDir := t.TempDir()
	noIndex := t.TempDir()
	brokenList := t.TempDir()
	if err := os.WriteFile(filepath.Join(brokenList, "broken.crl"), []byte("not a list"), 0o644); err != nil {
		t.Fatal(err)
	}
	goodThenJunk := s.file(t, "junk.pem", append(pemBytes("CERTIFICATE", s.dscCA.cert.Raw), []byte("junk\n")...), 0o644)

	for _, tc := range []struct {
		label, name string
		value       any
		also        []string // other words the message must hold
	}{
		{"listen without a port", "listen", "127.0.0.1", nil},
		{"listen with a word as port", "listen", "127.0.0.1:https", nil},
		{"origin over http", "origin", "http://cms.lab.example", nil},
		{"origin with a path", "origin", s.url + "/cms", nil},
		{"origin without a host", "origin", "https://", nil},
		{"database that does not answer", "database", "postgres://cms_app:" + dbPassword + "@127.0.0.1:1/cms?sslmode=disable&connect_timeout=2", nil},
		{"database address that cannot be read", "database", "postgres://cms_app:" + dbPassword + "@[::bad/cms", nil},
		{"database of the wrong type", "database", 5, nil},
		{"certificate that is absent", "tls_cert", filepath.Join(s.dir, "none.crt"), nil},
		{"certificate that is not one", "tls_cert", plain, nil},
		{"certificate of another key", "tls_cert", s.file(t, "other.crt", pemBytes("CERTIFICATE", otherLeaf.Raw), 0o644), []string{"tls_key"}},
		{"TLS key others can read", "tls_key", s.file(t, "open.key", s.tlsKey, 0o640), nil},
		{"root file that is absent", "root_certs", filepath.Join(s.dir, "none.pem"), nil},
		{"root file that is not certificates", "root_certs", plain, nil},
		{"root file with junk after a certificate", "root_certs", goodThenJunk, nil},
		{"root file holding a key", "root_certs", s.file(t, "key.pem", privatePEM(t, other), 0o600), nil},
		{"list folder that is absent", "crl_dir", filepath.Join(s.dir, "no-crl"), nil},
		{"list folder that is a file", "crl_dir", plain, nil},
		{"list folder with no list", "crl_dir", emptyDir, nil},
		{"list that cannot be read", "crl_dir", brokenList, []string{"broken.crl"}},
		{"TOTP key others can read", "totp_key", s.file(t, "t644.key", key32, 0o644), nil},
		{"TOTP key with an execute bit", "totp_key", s.file(t, "t700.key", key32, 0o700), nil},
		{"TOTP key too short", "totp_key", s.file(t, "t31.key", key32[:31], 0o600), nil},
		{"TOTP key too long", "totp_key", s.file(t, "t33.key", append(random(t, 32), 'x'), 0o600), nil},
		{"lock key others can read", "lock_key", s.file(t, "l604.key", key32, 0o604), nil},
		{"lock key too short", "lock_key", s.file(t, "l16.key", key32[:16], 0o600), nil},
		{"lock key through a link", "lock_key", link, nil},
		{"one file for both keys", "totp_key", s.config["lock_key"], []string{"lock_key"}},
		{"one key in two files", "totp_key", s.file(t, "copy.key", s.lockKey, 0o600), []string{"lock_key"}},
		{"storage that is absent", "storage", filepath.Join(s.dir, "no-storage"), nil},
		{"storage that is a file", "storage", plain, nil},
		{"storage inside the served folder", "storage", filepath.Join(s.web, "assets"), nil},
		{"upload folder that is absent", "upload_folder", filepath.Join(s.dir, "no-uploads"), nil},
		{"upload folder inside the storage", "upload_folder", filepath.Join(s.config["storage"].(string), "waiting"), nil},
		{"web folder that is absent", "web", filepath.Join(s.dir, "no-web"), nil},
		{"web folder without the index page", "web", noIndex, nil},
		{"Auditor over http", "auditor_url", "http://127.0.0.1:1", nil},
		{"Auditor without a host", "auditor_url", "https://", nil},
		{"fingerprint too short", "auditor_fingerprint", "abcd", nil},
		{"fingerprint that is not hex", "auditor_fingerprint", strings.Repeat("z", 64), nil},
		{"Auditor key that is not one", "auditor_key", plain, nil},
		{"Auditor key of the wrong kind", "auditor_key", s.file(t, "rsa.pub", pemBytes("PUBLIC KEY", mustPKIX(t, &rsaKey.PublicKey)), 0o644), nil},
		{"Auditor private key given", "auditor_key", s.file(t, "priv.pem", privatePEM(t, other), 0o600), nil},
		{"unknown entry", "trust_every_certificate", true, nil},
	} {
		t.Run(tc.label, func(t *testing.T) {
			old, had := s.config[tc.name]
			s.config[tc.name] = tc.value
			path := s.write(t)
			if had {
				s.config[tc.name] = old
			} else {
				delete(s.config, tc.name)
			}
			names := append([]string{tc.name}, tc.also...)
			refused(t, s, "check", []string{"-config", path}, names...)
			refused(t, s, "serve", []string{"-config", path}, names...)
		})
	}
}

func TestConfig_FileItselfIsChecked(t *testing.T) {
	s := newSite(t)
	path := s.write(t)
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(s.dir, "config-link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ label, path string }{
		{"others can read it", s.file(t, "c644.json", good, 0o644)},
		{"a link", link},
		{"absent", filepath.Join(s.dir, "none.json")},
		{"not JSON", s.file(t, "bad.json", good[:len(good)/2], 0o600)},
		{"two values", s.file(t, "two.json", append(append([]byte{}, good...), []byte("\n{}")...), 0o600)},
	} {
		t.Run(tc.label, func(t *testing.T) {
			refused(t, s, "check", []string{"-config", tc.path}, "configuration")
			refused(t, s, "serve", []string{"-config", tc.path}, "configuration")
		})
	}
}

func TestCommands_WrongUseExitsOneAndSaysHow(t *testing.T) {
	s := newFiles(t)
	for _, args := range [][]string{nil, {"nonsense"}} {
		code, out := run(t, args...)
		if code != 1 {
			t.Errorf("cms-server %v: exit code %d, want 1", args, code)
		}
		for _, word := range []string{"bootstrap -db", "migrate -db", "check -config", "serve -config"} {
			if !strings.Contains(out, word) {
				t.Errorf("cms-server %v: the usage does not show %q:\n%s", args, word, out)
			}
		}
	}
	for command, flag := range map[string]string{"bootstrap": "-db", "migrate": "-db", "check": "-config", "serve": "-config"} {
		refused(t, s, command, nil, flag)
	}
}

func mustPKIX(t *testing.T, pub any) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return der
}
