package ledger_test

// F6.8 (FR-AUD-05, FR-AUD-06, SDS §3.6 "signed count"): the Auditor's signed answer for one case.
//
// Interface:
//
//	ledger.CaseCount{CaseRef string; Count int64; LastCode [32]byte; Alg string; Time time.Time;
//	                 Nonce string; Held bool; Sig []byte}
//	  Count is the number of blocks of the case that the Auditor holds; LastCode is the code of the
//	  newest of them, zeros when Count is 0. Nonce is the one the request sent, so that an old answer
//	  cannot be given again. Held is the hold of FR-ALR-01: false until F6.11.
//	CaseCount.Bytes() ([]byte, error): the canonical JSON that the Auditor signs, keys alg, case, code,
//	  count, held, nonce, time.
//	CaseCount.Verify(pub *ecdsa.PublicKey) error: ECDSA P-256 over SHA-256 of Bytes, ASN.1.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const countNonce = "000102030405060708090a0b0c0d0e0f"

// code is SHA-256("abc"), FIPS 180-2 appendix B.1. The strings were written by hand and their SHA-256
// computed outside Go with printf '%s' '<string>' | sha256sum (GNU coreutils).
func TestCaseCount_SignedBytesVector_FR_AUD_05(t *testing.T) {
	var code [32]byte
	raw, _ := hex.DecodeString("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
	copy(code[:], raw)
	at := time.Date(2026, 12, 15, 14, 30, 0, 0, time.FixedZone("IST", 5*3600+1800)) // written in UTC
	for name, v := range map[string]struct {
		c           ledger.CaseCount
		bytes, hash string
	}{
		"five blocks": {
			c:     ledger.CaseCount{CaseRef: "318/2026", Count: 5, LastCode: code, Alg: "SHA-256", Time: at, Nonce: countNonce},
			bytes: `{"alg":"SHA-256","case":"318/2026","code":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad","count":5,"held":false,"nonce":"000102030405060708090a0b0c0d0e0f","time":"2026-12-15T09:00:00Z"}`,
			hash:  "52b172803bc5c6ec6826da1d58e1172e52ef98d96c3af6e8d100037e6eb4c379",
		},
		"no block, on hold": {
			c:     ledger.CaseCount{CaseRef: "318/2026", Alg: "SHA-256", Time: at, Nonce: countNonce, Held: true},
			bytes: `{"alg":"SHA-256","case":"318/2026","code":"0000000000000000000000000000000000000000000000000000000000000000","count":0,"held":true,"nonce":"000102030405060708090a0b0c0d0e0f","time":"2026-12-15T09:00:00Z"}`,
			hash:  "6218d7cfb3b50a64c23f9d8d9ba75a948829e16347a4700b627877c504f28b6d",
		},
	} {
		got, err := v.c.Bytes()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sum := sha256.Sum256(got)
		if string(got) != v.bytes || hex.EncodeToString(sum[:]) != v.hash {
			t.Errorf("%s: signed bytes\n got %s\nwant %s", name, got, v.bytes)
		}
	}
}

func TestCaseCount_VerifyFindsAnyChange_FR_AUD_05(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	good := ledger.CaseCount{CaseRef: "318/2026", Count: 2, LastCode: sha256.Sum256([]byte("x")), Alg: "SHA-256",
		Time: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC), Nonce: countNonce}
	b, err := good.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	if good.Sig, err = ecdsa.SignASN1(rand.Reader, key, h[:]); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	var back ledger.CaseCount
	if err := json.Unmarshal(wire, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Verify(&key.PublicKey); err != nil {
		t.Fatalf("after JSON: %v", err)
	}
	if err := good.Verify(&other.PublicKey); err == nil {
		t.Error("verified with another key")
	}
	for name, change := range map[string]func(*ledger.CaseCount){
		"case":   func(c *ledger.CaseCount) { c.CaseRef = "319/2026" },
		"count":  func(c *ledger.CaseCount) { c.Count-- },
		"code":   func(c *ledger.CaseCount) { c.LastCode[0] ^= 1 },
		"alg":    func(c *ledger.CaseCount) { c.Alg = "SHA-1" },
		"time":   func(c *ledger.CaseCount) { c.Time = c.Time.Add(time.Second) },
		"nonce":  func(c *ledger.CaseCount) { c.Nonce = "ff" + c.Nonce[2:] },
		"held":   func(c *ledger.CaseCount) { c.Held = true },
		"no sig": func(c *ledger.CaseCount) { c.Sig = nil },
	} {
		c := good
		change(&c)
		if err := c.Verify(&key.PublicKey); err == nil {
			t.Errorf("a signed count with a changed %s verified", name)
		}
	}
}
