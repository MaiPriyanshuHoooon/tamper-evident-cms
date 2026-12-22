package feed_test

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// code is SHA-256("abc"), FIPS 180-2 appendix B.1.
func vectorCode(t *testing.T) (c [32]byte) {
	t.Helper()
	b, err := hex.DecodeString("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
	if err != nil {
		t.Fatal(err)
	}
	copy(c[:], b)
	return c
}

// The signed bytes are canonical JSON (RFC 8785). The strings were written by
// hand and their SHA-256 computed outside Go with
// printf '%s' '<string>' | sha256sum (GNU coreutils).
func TestReceipt_SignedBytesVector_FR_AUD_01(t *testing.T) {
	t.Parallel()
	ist := time.FixedZone("IST", 5*3600+1800)
	for name, v := range map[string]struct {
		r           ledger.Receipt
		bytes, hash string
	}{
		"case block": {
			r: ledger.Receipt{N: 48223, Code: vectorCode(t), Alg: "SHA-256", CaseRef: "318/2026", CaseSeq: 5,
				Time: time.Date(2026, 12, 15, 14, 30, 0, 0, ist)}, // written in UTC
			bytes: `{"alg":"SHA-256","case":"318/2026","case_seq":5,"code":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad","late":false,"n":48223,"time":"2026-12-15T09:00:00Z"}`,
			hash:  "265ae786cc70bcb276343c7fa8900b67ba0fb67fdd57e5805c4c2b3d31101c73",
		},
		"block of no case, late": {
			r:     ledger.Receipt{N: 1, Code: vectorCode(t), Alg: "SHA-256", Time: audittest.Time, Late: true},
			bytes: `{"alg":"SHA-256","code":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad","late":true,"n":1,"time":"2026-12-15T09:00:00Z"}`,
			hash:  "79998e4cb967137f0822ab156d0b28ca58da597b0db24f143ea1baf10bab7c1b",
		},
	} {
		got, err := v.r.Bytes()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sum := sha256.Sum256(got)
		if string(got) != v.bytes || hex.EncodeToString(sum[:]) != v.hash {
			t.Errorf("%s: signed bytes\n got %s\nwant %s", name, got, v.bytes)
		}
	}
}

// sign signs a receipt as the Auditor does: ECDSA over SHA-256 of Bytes(), ASN.1.
func sign(t *testing.T, key *ecdsa.PrivateKey, r ledger.Receipt) ledger.Receipt {
	t.Helper()
	b, err := r.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	if r.Sig, err = ecdsa.SignASN1(rand.Reader, key, h[:]); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReceipt_VerifyFindsAnyChange_FR_AUD_01(t *testing.T) {
	t.Parallel()
	key := audittest.NewECDSA(t)
	good := sign(t, key, ledger.Receipt{N: 7, Code: vectorCode(t), Alg: "SHA-256", CaseRef: "318/2026", CaseSeq: 2, Time: audittest.Time})
	if err := good.Verify(&key.PublicKey); err != nil {
		t.Fatal(err)
	}
	// It survives the wire.
	raw, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	var back ledger.Receipt
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Verify(&key.PublicKey); err != nil {
		t.Fatalf("after JSON: %v", err)
	}
	if err := good.Verify(&audittest.NewECDSA(t).PublicKey); err == nil {
		t.Error("verified with another key")
	}
	for name, change := range map[string]func(*ledger.Receipt){
		"n":        func(r *ledger.Receipt) { r.N++ },
		"code":     func(r *ledger.Receipt) { r.Code[0] ^= 1 },
		"alg":      func(r *ledger.Receipt) { r.Alg = "SHA-1" },
		"case":     func(r *ledger.Receipt) { r.CaseRef = "319/2026" },
		"case_seq": func(r *ledger.Receipt) { r.CaseSeq++ },
		"time":     func(r *ledger.Receipt) { r.Time = r.Time.Add(time.Second) },
		"late":     func(r *ledger.Receipt) { r.Late = true },
		"sig":      func(r *ledger.Receipt) { r.Sig = append([]byte{}, r.Sig...); r.Sig[len(r.Sig)-1] ^= 1 },
		"no sig":   func(r *ledger.Receipt) { r.Sig = nil },
	} {
		r := good
		change(&r)
		if err := r.Verify(&key.PublicKey); err == nil {
			t.Errorf("a receipt with a changed %s verified", name)
		}
	}
}
