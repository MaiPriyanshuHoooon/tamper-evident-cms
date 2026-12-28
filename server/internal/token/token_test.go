// Tests for the PKCS#11 token layer of the signing program (ADR-017).
//
// They run against a real software token, SoftHSM 2, with the keys made by Go
// and put on the token by softhsm2-util and pkcs11-tool (opensc). Each test
// has its own token folder. PKCS#11 driver state is per process, so these
// tests must not run in parallel: t.Setenv enforces that, and every Token is
// closed when its test ends so the driver reads the next configuration.
//
// Not testable with SoftHSM 2: ErrPINBlocked, because SoftHSM never blocks a
// PIN. It must be tried on a real token before the pilot.
package token_test

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/token"
)

const (
	tokenLabel = "officer"
	userPIN    = "483920"
	soPIN      = "12345678"
	wrongPIN   = "wrong-PIN-7351"
)

var module = "/usr/lib/softhsm/libsofthsm2.so"

// Homebrew keeps the driver elsewhere; macOS lets nobody write in /usr/lib.
func init() {
	if runtime.GOOS == "darwin" {
		module = "/opt/homebrew/opt/softhsm/lib/softhsm/libsofthsm2.so"
	}
}

// ---- test certificates ----

type party struct {
	key  crypto.Signer
	cert *x509.Certificate
}

var serial int64

func newKey(t *testing.T, kind string) crypto.Signer {
	t.Helper()
	var k crypto.Signer
	var err error
	if kind == "rsa" {
		k, err = rsa.GenerateKey(rand.Reader, 2048)
	} else {
		k, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	if err != nil {
		t.Fatalf("make %s key: %v", kind, err)
	}
	return k
}

// issue makes a certificate for name. A nil issuer makes a self-signed one.
func issue(t *testing.T, name, kind string, issuer *party, isCA bool, usage x509.KeyUsage) *party {
	t.Helper()
	key := newKey(t, kind)
	serial++
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(serial),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              usage,
		IsCA:                  isCA,
		BasicConstraintsValid: true,
	}
	parent, signer := tmpl, key
	if issuer != nil {
		parent, signer = issuer.cert, issuer.key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, key.Public(), signer)
	if err != nil {
		t.Fatalf("make certificate %s: %v", name, err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate %s: %v", name, err)
	}
	return &party{key, cert}
}

func rootCA(t *testing.T, name string) *party {
	return issue(t, name, "ec", nil, true, x509.KeyUsageCertSign|x509.KeyUsageCRLSign)
}

func officer(t *testing.T, kind string, issuer *party) *party {
	return issue(t, "officer "+kind, kind, issuer, false,
		x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment)
}

// ---- software token ----

type hsm struct {
	t      *testing.T
	dir    string // private scratch files
	tokens string // SoftHSM token folder
}

func needSoftHSM(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(module); err != nil {
		t.Fatalf("SoftHSM 2 driver %s is missing: install the package softhsm2 (%v)", module, err)
	}
	for tool, pkg := range map[string]string{"softhsm2-util": "softhsm2", "pkcs11-tool": "opensc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is missing: install the package %s", tool, pkg)
		}
	}
}

// emptyHSM gives the test its own token folder with no initialised token.
func emptyHSM(t *testing.T) *hsm {
	t.Helper()
	needSoftHSM(t)
	dir := t.TempDir()
	h := &hsm{t: t, dir: dir, tokens: filepath.Join(dir, "tokens")}
	if err := os.Mkdir(h.tokens, 0o700); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "softhsm2.conf")
	text := "directories.tokendir = " + h.tokens + "\nobjectstore.backend = file\nlog.level = ERROR\n"
	if err := os.WriteFile(conf, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOFTHSM2_CONF", conf)
	return h
}

func newHSM(t *testing.T) *hsm {
	t.Helper()
	h := emptyHSM(t)
	h.run("softhsm2-util", "--init-token", "--free", "--label", tokenLabel, "--so-pin", soPIN, "--pin", userPIN)
	return h
}

func (h *hsm) run(name string, args ...string) {
	h.t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		h.t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

func (h *hsm) file(name string, data []byte) string {
	h.t.Helper()
	p := filepath.Join(h.dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		h.t.Fatal(err)
	}
	return p
}

// putKey imports the private and public key of p under CKA_ID id.
func (h *hsm) putKey(id byte, p *party) {
	h.t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(p.key)
	if err != nil {
		h.t.Fatal(err)
	}
	f := h.file(fmt.Sprintf("key%02x.pem", id), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	h.run("softhsm2-util", "--import", f, "--token", tokenLabel, "--pin", userPIN,
		"--label", fmt.Sprintf("key%02x", id), "--id", hex.EncodeToString([]byte{id}))
}

// putCert writes only the certificate of p under CKA_ID id.
func (h *hsm) putCert(id byte, p *party) {
	h.t.Helper()
	f := h.file(fmt.Sprintf("cert%02x.der", id), p.cert.Raw)
	h.run("pkcs11-tool", "--module", module, "--token-label", tokenLabel, "--login", "--pin", userPIN,
		"--write-object", f, "--type", "cert", "--id", hex.EncodeToString([]byte{id}),
		"--label", fmt.Sprintf("cert%02x", id))
}

// open opens the token layer and closes it when the test ends.
func open(t *testing.T) *token.Token {
	t.Helper()
	tk, err := token.Open(module)
	if err != nil {
		t.Fatalf("Open(%s): %v", module, err)
	}
	t.Cleanup(func() {
		if err := tk.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return tk
}

// simpleToken is a token with one officer pair and its root certificate.
func simpleToken(t *testing.T, kind string) (*hsm, *party, *party) {
	t.Helper()
	h := newHSM(t)
	root := rootCA(t, "test root")
	off := officer(t, kind, root)
	h.putKey(0x01, off)
	h.putCert(0x01, off)
	h.putCert(0x10, root)
	return h, root, off
}

func unlock(t *testing.T, tk *token.Token) {
	t.Helper()
	if err := tk.Unlock([]byte(userPIN)); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
}

func signAndVerify(t *testing.T, tk *token.Token, cert *x509.Certificate, msg []byte) []byte {
	t.Helper()
	sig, err := tk.Sign(msg)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if err := auth.VerifySignature(cert, msg, sig); err != nil {
		t.Fatalf("signature does not verify: %v", err)
	}
	return sig
}

func wantChain(t *testing.T, tk *token.Token, want ...*party) {
	t.Helper()
	got, err := tk.Chain()
	if err != nil {
		t.Fatalf("Chain: %v", err)
	}
	names := func(cs []*x509.Certificate) (s []string) {
		for _, c := range cs {
			s = append(s, fmt.Sprintf("%s#%s", c.Subject.CommonName, c.SerialNumber))
		}
		return s
	}
	var exp []*x509.Certificate
	for _, p := range want {
		exp = append(exp, p.cert)
	}
	if len(got) != len(exp) {
		t.Fatalf("Chain = %v, want %v", names(got), names(exp))
	}
	for i := range exp {
		if !bytes.Equal(got[i].Raw, exp[i].Raw) {
			t.Fatalf("Chain = %v, want %v", names(got), names(exp))
		}
	}
}

func wantNoPIN(t *testing.T, err error, pin string) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), pin) {
		t.Fatal("error text contains the PIN")
	}
}

// ---- loading and presence ----

func TestToken_OpenRefusesDriverThatCannotBeLoaded_FR_SIG_04(t *testing.T) {
	needSoftHSM(t)
	notADriver := filepath.Join(t.TempDir(), "driver.so")
	if err := os.WriteFile(notADriver, []byte("not a shared library"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"missing file": filepath.Join(t.TempDir(), "absent.so"),
		"not a driver": notADriver,
		"empty path":   "",
	} {
		tk, err := token.Open(path)
		if err == nil {
			tk.Close()
			t.Errorf("%s: Open succeeded, want an error", name)
		}
	}
}

func TestToken_CloseTwiceAndReopen_FR_SIG_05(t *testing.T) {
	_, _, off := simpleToken(t, "ec")
	tk, err := token.Open(module)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	unlock(t, tk)
	if err := tk.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := tk.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	// Close locks: a new Token starts locked.
	again := open(t)
	if _, err := again.Sign([]byte("x")); !errors.Is(err, token.ErrLocked) {
		t.Fatalf("Sign after reopen: %v, want ErrLocked", err)
	}
	unlock(t, again)
	signAndVerify(t, again, off.cert, []byte("after reopen"))
}

func TestToken_PresentWithInitialisedToken_FR_SIG_04(t *testing.T) {
	simpleToken(t, "ec")
	ok, err := open(t).Present()
	if err != nil || !ok {
		t.Fatalf("Present = %v, %v; want true, nil", ok, err)
	}
}

func TestToken_NoInitialisedToken_FR_AUTH_05(t *testing.T) {
	emptyHSM(t) // SoftHSM still shows one slot, holding an uninitialised token
	tk := open(t)
	ok, err := tk.Present()
	if err != nil || ok {
		t.Fatalf("Present = %v, %v; want false, nil", ok, err)
	}
	err = tk.Unlock([]byte(userPIN))
	if !errors.Is(err, token.ErrNoToken) {
		t.Fatalf("Unlock: %v, want ErrNoToken", err)
	}
	wantNoPIN(t, err, userPIN)
	if _, err := tk.Chain(); !errors.Is(err, token.ErrNoToken) {
		t.Fatalf("Chain: %v, want ErrNoToken", err)
	}
	if sig, err := tk.Sign([]byte("x")); err == nil || len(sig) != 0 {
		t.Fatal("Sign succeeded without a token")
	}
	if err := tk.Lock(); err != nil {
		t.Fatalf("Lock without a token: %v", err)
	}
}

// Removing the token is simulated by deleting its folder while the driver is
// loaded and the token unlocked.
func TestToken_RemovedTokenIsReported_FR_AUTH_05(t *testing.T) {
	h, _, off := simpleToken(t, "ec")
	tk := open(t)
	unlock(t, tk)
	signAndVerify(t, tk, off.cert, []byte("before removal"))

	if err := os.RemoveAll(h.tokens); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(h.tokens, 0o700); err != nil {
		t.Fatal(err)
	}

	if sig, err := tk.Sign([]byte("after removal")); !errors.Is(err, token.ErrNoToken) || len(sig) != 0 {
		t.Fatalf("Sign: %d bytes, %v; want no signature and ErrNoToken", len(sig), err)
	}
	if ok, err := tk.Present(); err != nil || ok {
		t.Fatalf("Present = %v, %v; want false, nil", ok, err)
	}
	if _, err := tk.Chain(); !errors.Is(err, token.ErrNoToken) {
		t.Fatalf("Chain: %v, want ErrNoToken", err)
	}
}

// ---- unlock and lock ----

func TestToken_SignBeforeUnlockIsLocked_FR_SIG_05(t *testing.T) {
	simpleToken(t, "ec")
	sig, err := open(t).Sign([]byte("content"))
	if !errors.Is(err, token.ErrLocked) || len(sig) != 0 {
		t.Fatalf("Sign: %d bytes, %v; want no signature and ErrLocked", len(sig), err)
	}
}

func TestToken_PINOncePerSitting_FR_SIG_05(t *testing.T) {
	_, _, off := simpleToken(t, "ec")
	tk := open(t)
	unlock(t, tk)
	for i := range 5 {
		signAndVerify(t, tk, off.cert, fmt.Appendf(nil, "action %d", i))
	}
	if err := tk.Unlock([]byte(userPIN)); err != nil {
		t.Fatalf("Unlock of an unlocked token: %v, want nil", err)
	}
	signAndVerify(t, tk, off.cert, []byte("still unlocked"))
}

func TestToken_LockNeedsPINAgain_FR_AUTH_05(t *testing.T) {
	_, _, off := simpleToken(t, "ec")
	tk := open(t)
	if err := tk.Lock(); err != nil {
		t.Fatalf("Lock of a locked token: %v", err)
	}
	unlock(t, tk)
	signAndVerify(t, tk, off.cert, []byte("unlocked"))
	for i := range 2 {
		if err := tk.Lock(); err != nil {
			t.Fatalf("Lock %d: %v", i+1, err)
		}
	}
	if sig, err := tk.Sign([]byte("idle")); !errors.Is(err, token.ErrLocked) || len(sig) != 0 {
		t.Fatalf("Sign after Lock: %d bytes, %v; want no signature and ErrLocked", len(sig), err)
	}
	// The wrong PIN must not work just because the right one was given before.
	if err := tk.Unlock([]byte(wrongPIN)); !errors.Is(err, token.ErrWrongPIN) {
		t.Fatalf("Unlock with wrong PIN after Lock: %v, want ErrWrongPIN", err)
	}
	unlock(t, tk)
	signAndVerify(t, tk, off.cert, []byte("unlocked again"))
}

func TestToken_WrongPINStaysLocked_FR_SIG_05(t *testing.T) {
	simpleToken(t, "ec")
	tk := open(t)
	for _, pin := range []string{wrongPIN, userPIN + "0", userPIN[:5]} {
		err := tk.Unlock([]byte(pin))
		if !errors.Is(err, token.ErrWrongPIN) {
			t.Fatalf("Unlock with a wrong PIN: %v, want ErrWrongPIN", err)
		}
		wantNoPIN(t, err, pin)
		if _, err := tk.Sign([]byte("x")); !errors.Is(err, token.ErrLocked) {
			t.Fatalf("Sign after wrong PIN: %v, want ErrLocked", err)
		}
	}
}

func TestToken_EmptyPINRefused_FR_SIG_05(t *testing.T) {
	simpleToken(t, "ec")
	tk := open(t)
	for _, pin := range [][]byte{nil, {}} {
		if err := tk.Unlock(pin); err == nil {
			t.Fatal("Unlock with an empty PIN succeeded")
		}
		if _, err := tk.Sign([]byte("x")); !errors.Is(err, token.ErrLocked) {
			t.Fatalf("Sign after empty PIN: %v, want ErrLocked", err)
		}
	}
}

// ---- certificate chain ----

func TestToken_ChainRootToOfficerWorksLocked_FR_SIG_04(t *testing.T) {
	_, root, off := simpleToken(t, "ec")
	tk := open(t)
	wantChain(t, tk, off, root)
	unlock(t, tk)
	wantChain(t, tk, off, root)
}

// The token also holds certificates that must never be taken for the signing
// one, written before the officer's so that "first found" is wrong.
func TestToken_ChainPicksSigningCertificateAndIssuers_FR_SIG_04(t *testing.T) {
	h := newHSM(t)
	root := rootCA(t, "test root")
	issuing := issue(t, "test issuing CA", "ec", root, true, x509.KeyUsageCertSign|x509.KeyUsageCRLSign)
	off := officer(t, "rsa", issuing)

	// A CA with its private key on the token and even DigitalSignature usage.
	caWithKey := issue(t, "CA with key", "ec", root, true, x509.KeyUsageCertSign|x509.KeyUsageDigitalSignature)
	// The usual encryption certificate: private key, but not for signing.
	encryption := issue(t, "officer encryption", "rsa", issuing, false, x509.KeyUsageKeyEncipherment)
	// A signing certificate whose private key is not on the token.
	noKey := officer(t, "ec", issuing)
	// Not an issuer: another CA, and one with the issuing CA's name but another key.
	other := rootCA(t, "unrelated root")
	impostor := rootCA(t, "test issuing CA")

	h.putKey(0x02, caWithKey)
	h.putCert(0x02, caWithKey)
	h.putKey(0x03, encryption)
	h.putCert(0x03, encryption)
	h.putCert(0x04, noKey)
	h.putCert(0x11, other)
	h.putCert(0x12, impostor)
	h.putCert(0x10, root)
	h.putCert(0x13, issuing)
	h.putKey(0x20, off)
	h.putCert(0x20, off)

	tk := open(t)
	wantChain(t, tk, off, issuing, root)
	unlock(t, tk)
	wantChain(t, tk, off, issuing, root)

	chain, err := tk.Chain()
	if err != nil {
		t.Fatal(err)
	}
	// The signature is made by that certificate's key, not by a decoy's.
	msg := []byte("chosen key")
	sig := signAndVerify(t, tk, chain[0], msg)
	for _, decoy := range []*party{caWithKey, encryption, noKey} {
		if auth.VerifySignature(decoy.cert, msg, sig) == nil {
			t.Errorf("signature verifies with %q", decoy.cert.Subject.CommonName)
		}
	}
}

func TestToken_ChainStopsAtLastIssuerOnToken_FR_SIG_04(t *testing.T) {
	h := newHSM(t)
	root := rootCA(t, "test root")
	issuing := issue(t, "test issuing CA", "ec", root, true, x509.KeyUsageCertSign)
	off := officer(t, "ec", issuing)
	h.putKey(0x01, off)
	h.putCert(0x01, off)
	h.putCert(0x11, issuing) // the root is not on the token
	wantChain(t, open(t), off, issuing)
}

func TestToken_ChainErrorWithoutUsableCertificate_FR_SIG_04(t *testing.T) {
	root := rootCA(t, "test root")
	cases := map[string]func(h *hsm){
		"empty token":             func(*hsm) {},
		"key without certificate": func(h *hsm) { h.putKey(0x01, officer(t, "ec", root)) },
		"certificate without key": func(h *hsm) { h.putCert(0x01, officer(t, "ec", root)) },
		"CA certificate with key": func(h *hsm) { h.putKey(0x10, root); h.putCert(0x10, root) },
		"key and cert differ by id": func(h *hsm) {
			off := officer(t, "ec", root)
			h.putKey(0x01, off)
			h.putCert(0x02, off)
		},
		"encryption certificate only": func(h *hsm) {
			enc := issue(t, "enc", "rsa", root, false, x509.KeyUsageKeyEncipherment)
			h.putKey(0x01, enc)
			h.putCert(0x01, enc)
		},
	}
	for name, fill := range cases {
		t.Run(name, func(t *testing.T) {
			fill(newHSM(t))
			tk := open(t)
			chain, err := tk.Chain()
			if err == nil || len(chain) != 0 {
				t.Fatalf("Chain = %d certificates, %v; want none and an error", len(chain), err)
			}
			if errors.Is(err, token.ErrNoToken) {
				t.Fatalf("Chain: %v; the token is present", err)
			}
			unlock(t, tk)
			if sig, err := tk.Sign([]byte("x")); err == nil || len(sig) != 0 {
				t.Fatal("Sign succeeded with no signing certificate")
			}
		})
	}
}

// ---- signatures ----

func TestToken_SignVerifiesAndDetectsChange_FR_SIG_04(t *testing.T) {
	for _, kind := range []string{"rsa", "ec"} {
		t.Run(kind, func(t *testing.T) {
			_, root, off := simpleToken(t, kind)
			tk := open(t)
			wantChain(t, tk, off, root)
			unlock(t, tk)
			for name, msg := range map[string][]byte{
				"content": []byte(`{"action":"items.assigned","case_seq":3}`),
				"empty":   {},
				"nil":     nil,
				"1 MiB":   bytes.Repeat([]byte{0xA5, 0x00, 0x17, 0x3C}, 1<<18),
			} {
				t.Run(name, func(t *testing.T) {
					kept := bytes.Clone(msg)
					sig := signAndVerify(t, tk, off.cert, msg)
					if !bytes.Equal(msg, kept) {
						t.Fatal("Sign changed the message")
					}
					changed := append(bytes.Clone(msg), 'x')
					if len(msg) > 0 {
						changed = bytes.Clone(msg)
						changed[len(changed)-1] ^= 1
					}
					if auth.VerifySignature(off.cert, changed, sig) == nil {
						t.Fatal("signature verifies for changed content")
					}
				})
			}
		})
	}
}

// P-256 values have a leading zero or high bit at random; the DER encoding
// must be right every time.
func TestToken_ECDSAEncodingIsAlwaysValid_FR_SIG_04(t *testing.T) {
	_, _, off := simpleToken(t, "ec")
	tk := open(t)
	unlock(t, tk)
	for i := range 600 {
		signAndVerify(t, tk, off.cert, fmt.Appendf(nil, "block %d", i))
	}
}

func TestToken_ConcurrentSign_FR_SIG_05(t *testing.T) {
	for _, kind := range []string{"rsa", "ec"} {
		t.Run(kind, func(t *testing.T) {
			_, _, off := simpleToken(t, kind)
			tk := open(t)
			unlock(t, tk)
			var wg sync.WaitGroup
			for g := range 8 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := range 10 {
						msg := fmt.Appendf(nil, "goroutine %d message %d", g, i)
						sig, err := tk.Sign(msg)
						if err != nil {
							t.Errorf("Sign: %v", err)
							return
						}
						if err := auth.VerifySignature(off.cert, msg, sig); err != nil {
							t.Errorf("signature of %q does not verify: %v", msg, err)
							return
						}
					}
				}()
			}
			wg.Wait()
		})
	}
}

// The idle timer locks from another goroutine while signatures are asked for.
func TestToken_LockDuringSigning_FR_AUTH_05(t *testing.T) {
	_, _, off := simpleToken(t, "ec")
	tk := open(t)
	unlock(t, tk)
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				msg := fmt.Appendf(nil, "%d/%d", g, i)
				sig, err := tk.Sign(msg)
				switch {
				case errors.Is(err, token.ErrLocked):
				case err != nil:
					t.Errorf("Sign: %v, want nil or ErrLocked", err)
					return
				case auth.VerifySignature(off.cert, msg, sig) != nil:
					t.Error("signature does not verify")
					return
				}
			}
		}()
	}
	if err := tk.Lock(); err != nil {
		t.Errorf("Lock: %v", err)
	}
	wg.Wait()
	if _, err := tk.Sign([]byte("x")); !errors.Is(err, token.ErrLocked) {
		t.Fatalf("Sign after Lock: %v, want ErrLocked", err)
	}
}
