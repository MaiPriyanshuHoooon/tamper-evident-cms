package auth_test

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestPassword_HashThenCheck_NFR_SEC_01(t *testing.T) {
	h, err := auth.HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.CheckPassword(h, "correct horse battery"); err != nil {
		t.Fatalf("matching password refused: %v", err)
	}
}

func TestPassword_HashFormatAndParams_NFR_SEC_01(t *testing.T) {
	h, err := auth.HashPassword("pw-one")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(h, "$")
	// "", argon2id, v=19, params, salt, hash
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=2" {
		t.Fatalf("not the ADR-016 PHC form: %q", h)
	}
	if strings.Contains(parts[4], "=") || strings.Contains(parts[5], "=") {
		t.Fatalf("salt/hash must be unpadded base64: %q", h)
	}
	// 16-byte salt -> 22 chars, 32-byte hash -> 43 chars (unpadded base64)
	if len(parts[4]) != 22 || len(parts[5]) != 43 {
		t.Fatalf("salt/hash length wrong: %d/%d", len(parts[4]), len(parts[5]))
	}
}

func TestPassword_SaltDiffers_NFR_SEC_01(t *testing.T) {
	a, _ := auth.HashPassword("same")
	b, _ := auth.HashPassword("same")
	if a == b {
		t.Fatal("two hashes of one password are identical: salt not random")
	}
}

func TestPassword_HashHidesPassword_NFR_SEC_01(t *testing.T) {
	pw := "Zx9-visible-secret"
	h, _ := auth.HashPassword(pw)
	if strings.Contains(h, pw) {
		t.Fatal("hash contains the password")
	}
}

func TestPassword_EmptyRefused_NFR_SEC_01(t *testing.T) {
	if _, err := auth.HashPassword(""); err == nil {
		t.Fatal("empty password was hashed")
	}
	h, _ := auth.HashPassword("something")
	if err := auth.CheckPassword(h, ""); err == nil {
		t.Fatal("empty password accepted")
	}
}

func TestPassword_WrongRefused_NFR_SEC_01(t *testing.T) {
	h, _ := auth.HashPassword("right")
	if err := auth.CheckPassword(h, "wrong"); err == nil {
		t.Fatal("wrong password accepted")
	}
}

func TestPassword_TamperedHashRefused_NFR_SEC_01(t *testing.T) {
	h, _ := auth.HashPassword("right")
	i := strings.LastIndex(h, "$") + 1
	c := byte('A')
	if h[i] == 'A' {
		c = 'B'
	}
	tampered := h[:i] + string(c) + h[i+1:]
	if err := auth.CheckPassword(tampered, "right"); err == nil {
		t.Fatal("tampered hash accepted")
	}
}

func TestPassword_MalformedOrOtherAlgorithmRefused_NFR_SEC_01(t *testing.T) {
	h, _ := auth.HashPassword("right")
	cases := map[string]string{
		"bcrypt":        "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy",
		"empty":         "",
		"plain":         "right",
		"wrong params":  strings.Replace(h, "m=65536,t=3,p=2", "m=8,t=1,p=1", 1),
		"wrong memory":  strings.Replace(h, "m=65536", "m=65537", 1),
		"wrong version": strings.Replace(h, "v=19", "v=16", 1),
		"argon2i":       strings.Replace(h, "argon2id", "argon2i", 1),
		"truncated":     h[:strings.LastIndex(h, "$")],
		"bad base64":    h[:strings.LastIndex(h, "$")+1] + "!!!!",
	}
	for name, stored := range cases {
		if err := auth.CheckPassword(stored, "right"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
