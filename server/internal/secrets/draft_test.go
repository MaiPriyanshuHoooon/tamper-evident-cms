package secrets_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

// The copy kept with a draft must not show the length of the secret either (T5, D-33, D-43).
func TestDraft_StoredLengthIsTheSameAndTheSecretComesBack_FR_ITEM_05(t *testing.T) {
	k := newKey(t)
	want := 0
	for _, secret := range []string{"1", "1234", "12\x00\x00", strings.Repeat("7", 256)} {
		nonce, ct, err := secrets.SealDraft(k, "draft-1", "M-1", []byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		if want == 0 {
			want = len(ct)
		}
		if len(ct) != want {
			t.Errorf("secret of %d bytes: stored length %d, want %d", len(secret), len(ct), want)
		}
		got, err := secrets.OpenDraft(k, "draft-1", "M-1", nonce, ct)
		if err != nil || !bytes.Equal(got, []byte(secret)) {
			t.Errorf("secret of %d bytes came back as %q, %v", len(secret), got, err)
		}
		if _, err := secrets.OpenDraft(k, "draft-2", "M-1", nonce, ct); err == nil {
			t.Error("the secret of one draft was read as that of another")
		}
	}
}
