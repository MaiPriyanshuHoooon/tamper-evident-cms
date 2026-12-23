package token_test

// A token put in while the signing program runs must be seen without a restart (FR-SIG-04, FR-AUTH-05). SoftHSM,
// like some token drivers, lists the tokens it found when it was started until it is started again.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/token"
)

// insert puts a token with one officer pair into the running driver's store.
func (h *hsm) insert(t *testing.T) *party {
	t.Helper()
	h.run("softhsm2-util", "--init-token", "--free", "--label", tokenLabel, "--so-pin", soPIN, "--pin", userPIN)
	off := officer(t, "ec", rootCA(t, "test root"))
	h.putKey(0x01, off)
	// pkcs11-tool loads the driver in its own process, so this one is not told.
	h.putCert(0x01, off)
	return off
}

func (h *hsm) remove() {
	h.t.Helper()
	all, err := filepath.Glob(filepath.Join(h.tokens, "*"))
	if err != nil {
		h.t.Fatal(err)
	}
	for _, p := range all {
		if err := os.RemoveAll(p); err != nil {
			h.t.Fatal(err)
		}
	}
}

func TestToken_PutInWhileTheProgramRunsIsSeen_FR_AUTH_05(t *testing.T) {
	h := emptyHSM(t)
	tk := open(t)
	if _, err := tk.Chain(); !errors.Is(err, token.ErrNoToken) {
		t.Fatalf("Chain with no token: %v", err)
	}
	off := h.insert(t)
	wantChain(t, tk, off)
	unlock(t, tk)
	signAndVerify(t, tk, off.cert, []byte("first token"))

	// Another officer's token in its place, with the same program still running.
	h.remove()
	if ok, err := tk.Present(); err != nil || ok {
		t.Fatalf("Present after removal = %v, %v", ok, err)
	}
	next := h.insert(t)
	if err := tk.Unlock([]byte(userPIN)); err != nil {
		t.Fatalf("Unlock of the next token: %v", err)
	}
	wantChain(t, tk, next)
	signAndVerify(t, tk, next.cert, []byte("second token"))
}
