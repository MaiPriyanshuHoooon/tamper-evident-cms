package secrets_test

// T5 (second security audit of M4, D-43): the stored value must not show how long
// a PIN, password or pattern is. It is filled up to one length before encryption.

import (
	"bytes"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

func (e env) storedLength(t *testing.T, mark string) int {
	t.Helper()
	var n int
	if err := e.super.QueryRow(`SELECT octet_length(ciphertext) FROM item_secrets WHERE mark = $1`, mark).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSecrets_StoredLengthIsTheSameForEveryAllowedLength_FR_ITEM_05(t *testing.T) {
	k := newKey(t)
	var all []int
	for _, lengths := range [][]int{{1, 4, 256}, {6, 8, 255}} {
		e := newEnv(t)
		for i, mark := range []string{"M-1", "M-2", "M-3"} {
			if err := secrets.Seal(ctx, e.app, k, caseRef, mark, e.reg, []byte(strings.Repeat("7", lengths[i]))); err != nil {
				t.Fatalf("%d bytes: %v", lengths[i], err)
			}
			all = append(all, e.storedLength(t, mark))
		}
	}
	for _, n := range all {
		if n != all[0] {
			t.Fatalf("stored lengths = %v for secrets of 1, 4, 256, 6, 8 and 255 bytes; want one length", all)
		}
	}
}

// Filling up must give back exactly what was typed, also when it ends in the bytes a filler might use.
func TestSecrets_FilledSecretComesBackUnchanged_FR_ITEM_05(t *testing.T) {
	k := newKey(t)
	for name, secret := range map[string][]byte{
		"shortest":                []byte("7"),
		"longest":                 bytes.Repeat([]byte("9"), 256),
		"one zero byte":           {0},
		"ends in zero bytes":      []byte("12\x00\x00"),
		"ends in 0x80 and zeros":  []byte("12\x80\x00"),
		"spaces around it":        []byte("  a b  "),
		"longest, all zero bytes": make([]byte, 256),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			if err := secrets.Seal(ctx, e.app, k, caseRef, "M-1", e.reg, bytes.Clone(secret)); err != nil {
				t.Fatal(err)
			}
			got, err := secrets.Reveal(ctx, e.app, k, caseRef, "M-1", "u-an-1", auth.Analyst)
			if err != nil || !bytes.Equal(got, secret) {
				t.Fatalf("Reveal = %q, %v; want %q", got, err, secret)
			}
		})
	}
}

// The filled value is still bound to its key and its place.
func TestSecrets_FilledSecretNeedsItsKeyAndItsPlace_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	for mark, secret := range map[string]string{"M-1": "7", "M-2": strings.Repeat("9", 256)} {
		if err := secrets.Seal(ctx, e.app, k, caseRef, mark, e.reg, []byte(secret)); err != nil {
			t.Fatal(err)
		}
	}
	reveal := func(k secrets.Key, mark string) ([]byte, error) {
		return secrets.Reveal(ctx, e.app, k, caseRef, mark, "u-an-1", auth.Analyst)
	}
	for _, mark := range []string{"M-1", "M-2"} {
		if got, err := reveal(newKey(t), mark); err == nil || len(got) != 0 {
			t.Errorf("%s with another key: %d bytes, err %v", mark, len(got), err)
		}
	}
	e.tamper(t, `UPDATE item_secrets d SET nonce = s.nonce, ciphertext = s.ciphertext
		FROM item_secrets s WHERE d.mark = 'M-2' AND s.mark = 'M-1'`)
	if got, err := reveal(k, "M-2"); err == nil || len(got) != 0 {
		t.Errorf("moved ciphertext: %d bytes, err %v", len(got), err)
	}
}
