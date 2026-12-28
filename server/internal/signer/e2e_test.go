package signer_test

// End to end with the real token layer and SoftHSM 2 (ADR-017). The set-up is
// that of internal/token/token_test.go. PKCS#11 state is per process, so this
// test must not run in parallel (t.Setenv enforces it).

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/token"
)

var module = "/usr/lib/softhsm/libsofthsm2.so"

// Homebrew keeps the driver elsewhere; macOS lets nobody write in /usr/lib.
func init() {
	if runtime.GOOS == "darwin" {
		module = "/opt/homebrew/opt/softhsm/lib/softhsm/libsofthsm2.so"
	}
}

func softToken(t *testing.T) (tk *token.Token, tokens string, cert *x509.Certificate) {
	t.Helper()
	if _, err := os.Stat(module); err != nil {
		t.Fatalf("install the packages softhsm2 and opensc: %v", err)
	}
	dir := t.TempDir()
	tokens = filepath.Join(dir, "tokens")
	if err := os.Mkdir(tokens, 0o700); err != nil {
		t.Fatal(err)
	}
	file := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run := func(name string, args ...string) {
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	t.Setenv("SOFTHSM2_CONF", file("softhsm2.conf",
		[]byte("directories.tokendir = "+tokens+"\nobjectstore.backend = file\nlog.level = ERROR\n")))

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: holder},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	if cert, err = x509.ParseCertificate(der); err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	run("softhsm2-util", "--init-token", "--free", "--label", "officer", "--so-pin", "12345678", "--pin", pin)
	run("softhsm2-util", "--import", file("key.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})),
		"--token", "officer", "--pin", pin, "--label", "key", "--id", "01")
	run("pkcs11-tool", "--module", module, "--token-label", "officer", "--login", "--pin", pin,
		"--write-object", file("cert.der", der), "--type", "cert", "--id", "01", "--label", "cert")

	if tk, err = token.Open(module); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tk.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return tk, tokens, cert
}

func TestSigner_SittingWithARealToken_FR_SIG_05_FR_AUTH_05(t *testing.T) {
	tk, tokens, cert := softToken(t)
	r := &rig{t: t, now: time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC)}
	r.p = newProgram(t, tk, r)

	ch := challenge()
	id := r.askPair(ch)
	r.confirmPIN(id, badPIN)
	r.notDone("pair", id)
	r.confirmPIN(id, pin)
	a := r.poll("pair", id)
	if a.State != "done" {
		t.Fatalf("pairing: state %q", a.State)
	}
	if err := auth.VerifySignature(cert, ch, a.Signature); err != nil {
		t.Fatalf("challenge signature: %v", err)
	}
	r.bearer = a.Session

	sign := func(typePIN bool) {
		t.Helper()
		c := comment(t)
		id := r.askSign(c)
		if asksPIN(r.window()) != typePIN {
			t.Fatalf("PIN field shown: %v, want %v", !typePIN, typePIN)
		}
		if typePIN {
			r.confirm(id)
			r.notDone("sign", id)
			r.confirmPIN(id, pin)
		} else {
			r.confirm(id)
		}
		got := r.poll("sign", id)
		if got.State != "done" || len(got.Signatures) != 1 {
			t.Fatalf("sign: state %q", got.State)
		}
		if err := auth.VerifySignature(cert, c, got.Signatures[0]); err != nil {
			t.Fatalf("signature: %v", err)
		}
	}
	sign(false)
	r.pass(31 * time.Minute)
	if _, err := tk.Sign([]byte("x")); err == nil {
		t.Fatal("the real token is still unlocked after the idle time")
	}
	sign(true)

	// Take the token out.
	if err := os.RemoveAll(tokens); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(tokens, 0o700); err != nil {
		t.Fatal(err)
	}
	r.pass(time.Second)
	if w := r.postSign(comment(t)); w.Code != 401 {
		t.Fatalf("after removal: status %d, want 401", w.Code)
	}
}
