package token_test

// RSA-PSS for TLS 1.3 (F6.15, FR-AUD-12): an RSA DSC must be able to make the handshake with the Auditor server,
// whether the token makes the padding itself or offers only the raw RSA operation.

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
	"os"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/token"
)

// only leaves the software token these mechanisms and no other, before the driver is loaded. A list of what to take
// away would not do: SoftHSM's setting does not know the name of CKM_RSA_PKCS_PSS.
func only(t *testing.T, mechanisms string) {
	t.Helper()
	f, err := os.OpenFile(os.Getenv("SOFTHSM2_CONF"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("slots.mechanisms = " + mechanisms + "\n")
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestSignPSS_VerifiesWithTheCertificate_FR_AUD_12(t *testing.T) {
	for name, kept := range map[string]string{
		"the token pads":    "",
		"padding made here": "CKM_RSA_PKCS,CKM_RSA_X_509",
	} {
		t.Run(name, func(t *testing.T) {
			_, _, off := simpleToken(t, "rsa")
			if kept != "" {
				only(t, kept)
			}
			tk := open(t)
			msg := []byte("the handshake so far")
			if _, err := tk.SignPSS(msg); !errors.Is(err, token.ErrLocked) {
				t.Fatalf("a locked token: %v", err)
			}
			unlock(t, tk)
			// Twice, with different salts: the padding holds for more than one chance value.
			for range 2 {
				sig, err := tk.SignPSS(msg)
				if err != nil {
					t.Fatalf("SignPSS: %v", err)
				}
				digest := sha256.Sum256(msg)
				opts := &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
				if err := rsa.VerifyPSS(off.cert.PublicKey.(*rsa.PublicKey), crypto.SHA256, digest[:], sig, opts); err != nil {
					t.Fatalf("the signature does not verify: %v", err)
				}
			}
		})
	}
}

func TestSignPSS_ATokenThatOffersNeitherSaysSo_FR_AUD_12(t *testing.T) {
	simpleToken(t, "rsa")
	only(t, "CKM_RSA_PKCS")
	tk := open(t)
	unlock(t, tk)
	if _, err := tk.SignPSS([]byte("x")); !errors.Is(err, token.ErrNoPSS) {
		t.Fatalf("got %v, want ErrNoPSS", err)
	}
}
