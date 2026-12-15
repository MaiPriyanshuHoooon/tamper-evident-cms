package auth_test

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// RFC 6238 Appendix B, SHA-1 secret "12345678901234567890". The RFC lists 8-digit
// codes; the 6-digit codes below are the last six digits, recomputed independently
// with Python hmac/hashlib (HMAC-SHA1, RFC 4226 truncation, mod 10^6).
var rfcSecret = []byte("12345678901234567890")

var rfcVectors = []struct {
	unix int64
	code string
}{
	{59, "287082"},
	{1111111109, "081804"},
	{1111111111, "050471"},
	{1234567890, "005924"},
	{2000000000, "279037"},
	{20000000000, "353130"},
}

func TestTOTP_RFC6238Vectors_FR_AUTH_01(t *testing.T) {
	for _, v := range rfcVectors {
		if got := auth.TOTPCode(rfcSecret, time.Unix(v.unix, 0)); got != v.code {
			t.Errorf("T=%d: got %s want %s", v.unix, got, v.code)
		}
	}
}

func TestTOTP_CurrentStepAcceptedReturnsStep_FR_AUTH_01(t *testing.T) {
	now := time.Unix(1111111111, 0)
	step, err := auth.CheckTOTP(rfcSecret, "050471", now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if step != 1111111111/30 {
		t.Fatalf("step %d", step)
	}
}

func TestTOTP_AdjacentStepsAccepted_FR_AUTH_01(t *testing.T) {
	now := time.Unix(1111111111, 0) // step 37037037
	prev := auth.TOTPCode(rfcSecret, now.Add(-30*time.Second))
	next := auth.TOTPCode(rfcSecret, now.Add(30*time.Second))
	if step, err := auth.CheckTOTP(rfcSecret, prev, now, 0); err != nil || step != 37037036 {
		t.Errorf("previous step: %d %v", step, err)
	}
	if step, err := auth.CheckTOTP(rfcSecret, next, now, 0); err != nil || step != 37037038 {
		t.Errorf("next step: %d %v", step, err)
	}
}

func TestTOTP_TwoStepsAwayRefused_FR_AUTH_01(t *testing.T) {
	now := time.Unix(1111111111, 0)
	for _, d := range []time.Duration{-60 * time.Second, 60 * time.Second} {
		code := auth.TOTPCode(rfcSecret, now.Add(d))
		if _, err := auth.CheckTOTP(rfcSecret, code, now, 0); err == nil {
			t.Errorf("code %v away accepted", d)
		}
	}
}

func TestTOTP_ReplayRefused_FR_AUTH_01(t *testing.T) {
	now := time.Unix(1111111111, 0)
	step := int64(1111111111 / 30)
	if _, err := auth.CheckTOTP(rfcSecret, "050471", now, step); err == nil {
		t.Error("step == lastStep accepted")
	}
	if _, err := auth.CheckTOTP(rfcSecret, "050471", now, step+5); err == nil {
		t.Error("step < lastStep accepted")
	}
	// previous-step code after the current step was used is a replay too
	prev := auth.TOTPCode(rfcSecret, now.Add(-30*time.Second))
	if _, err := auth.CheckTOTP(rfcSecret, prev, now, step); err == nil {
		t.Error("older step after newer used accepted")
	}
}

func TestTOTP_WrongSecretOrCodeRefused_FR_AUTH_01(t *testing.T) {
	now := time.Unix(1111111111, 0)
	if _, err := auth.CheckTOTP([]byte("another-secret-bytes"), "050471", now, 0); err == nil {
		t.Error("wrong secret accepted")
	}
	if _, err := auth.CheckTOTP(rfcSecret, "050472", now, 0); err == nil {
		t.Error("wrong code accepted")
	}
}

func TestTOTP_MalformedCodeRefused_FR_AUTH_01(t *testing.T) {
	now := time.Unix(1111111111, 0)
	for _, c := range []string{"", "05047", "0504711", "05047a", "05 471", "+50471", "-50471", " 050471", "050471 "} {
		if _, err := auth.CheckTOTP(rfcSecret, c, now, 0); err == nil {
			t.Errorf("%q accepted", c)
		}
	}
}
