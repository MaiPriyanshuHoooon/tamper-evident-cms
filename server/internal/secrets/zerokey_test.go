package secrets_test

// M2 review N11: a key of zeros is what an empty or unfilled file gives. It is refused.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

func TestKey_OfZerosIsRefused_NFR_SEC_01(t *testing.T) {
	path := writeKey(t, make([]byte, 32), 0o400)
	if _, err := secrets.ReadKeyFile(path); err == nil {
		t.Error("ReadKeyFile took a key of zeros")
	}
	if _, err := secrets.LoadKey(path); err == nil {
		t.Error("LoadKey took a key of zeros")
	}
}
