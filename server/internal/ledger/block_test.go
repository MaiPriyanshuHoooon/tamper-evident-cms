package ledger_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Independent vectors.
//
// FIPS 180-2 appendix B.1: SHA-256("abc").
const abcHex = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// dscEnvelope() bytes (see TestEnvelope_DSCBytesExact_FR_LED_01), hashed by the
// shell, not by Go:
//
//	printf '%s' '{"alg":"SHA-256","case_seq":5,"content":{"action":"item.imaged",...}}' | sha256sum
//
// where prev is "ab" x 32 and the crl is "c1" x 32, as in envelope_test.go.
const dscEnvelopeCodeHex = "c1af3924716634d2559cedfd9afbad4bdcccda011869dd2dc5c3354c0f621915"

func mustBytes(t *testing.T, e ledger.Envelope) []byte {
	t.Helper()
	b, err := e.Bytes()
	if err != nil {
		t.Fatalf("Envelope.Bytes: %v", err)
	}
	return b
}

func contentRaw(t *testing.T, c ledger.Content) json.RawMessage {
	t.Helper()
	b, err := c.Bytes()
	if err != nil {
		t.Fatalf("Content.Bytes: %v", err)
	}
	return b
}

func sessionEnvelope() ledger.Envelope {
	return ledger.Envelope{
		N: 48224, CaseSeq: 5, Content: json.RawMessage(contentWithCase),
		Prev: prev32(0xab), SavedAt: savedAt, Session: 17,
	}
}

func TestCode_FixedEnvelopeVector_FR_LED_02(t *testing.T) {
	got := ledger.Code(mustBytes(t, dscEnvelope()))
	if hex.EncodeToString(got[:]) != dscEnvelopeCodeHex {
		t.Fatalf("code = %x, want %s", got, dscEnvelopeCodeHex)
	}
}

func TestCode_FIPS180Vector_NFR_INT_01(t *testing.T) {
	got := ledger.Code([]byte("abc"))
	if hex.EncodeToString(got[:]) != abcHex {
		t.Fatalf("code = %x, want %s", got, abcHex)
	}
}

func TestCode_AnyFieldChangeChangesCode_FR_LED_02(t *testing.T) {
	base := ledger.Code(mustBytes(t, dscEnvelope()))
	baseSession := ledger.Code(mustBytes(t, sessionEnvelope()))

	dsc := map[string]func(*ledger.Envelope){
		"n":                   func(e *ledger.Envelope) { e.N++ },
		"case_seq":            func(e *ledger.Envelope) { e.CaseSeq = 6 },
		"prev one bit":        func(e *ledger.Envelope) { e.Prev[31] ^= 0x01 },
		"saved_at one second": func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) },
		"content action": func(e *ledger.Envelope) {
			c := fixedContent()
			c.Action = "item.hashed"
			e.Content = contentRaw(t, c)
		},
		"content actor": func(e *ledger.Envelope) {
			c := fixedContent()
			c.Actor = "pmal"
			e.Content = contentRaw(t, c)
		},
		"content case": func(e *ledger.Envelope) {
			c := fixedContent()
			c.Case = "319/2026"
			e.Content = contentRaw(t, c)
		},
		"content data value": func(e *ledger.Envelope) {
			c := fixedContent()
			c.Data["item"] = "B"
			e.Content = contentRaw(t, c)
		},
		"content id": func(e *ledger.Envelope) {
			c := fixedContent()
			c.ID = "00112233445566778899aabbccddee00"
			e.Content = contentRaw(t, c)
		},
		"content role": func(e *ledger.Envelope) {
			c := fixedContent()
			c.Role = "supervisor"
			e.Content = contentRaw(t, c)
		},
		"content time": func(e *ledger.Envelope) {
			c := fixedContent()
			c.Time = c.Time.Add(time.Second)
			e.Content = contentRaw(t, c)
		},
		"signature by":    func(e *ledger.Envelope) { e.Signatures[0].By = "pmal" },
		"signature certs": func(e *ledger.Envelope) { e.Signatures[0].Certs = []string{"Y2VydDE=", "Y2VydDM="} },
		"signature crls":  func(e *ledger.Envelope) { e.Signatures[0].CRLs = []string{strings.Repeat("c2", 32)} },
		"signature sig":   func(e *ledger.Envelope) { e.Signatures[0].Sig = "c2lo" },
		"dsc to session": func(e *ledger.Envelope) {
			e.Signatures = nil
			e.Session = 17
		},
	}
	for name, mut := range dsc {
		t.Run("dsc/"+name, func(t *testing.T) {
			e := dscEnvelope()
			e.Signatures = append([]ledger.Signature(nil), e.Signatures...)
			e.Signatures[0].Certs = append([]string(nil), e.Signatures[0].Certs...)
			e.Signatures[0].CRLs = append([]string(nil), e.Signatures[0].CRLs...)
			mut(&e)
			if got := ledger.Code(mustBytes(t, e)); got == base {
				t.Fatalf("code did not change for %s", name)
			}
		})
	}

	t.Run("session/number", func(t *testing.T) {
		e := sessionEnvelope()
		e.Session = 18
		if got := ledger.Code(mustBytes(t, e)); got == baseSession {
			t.Fatal("code did not change for session number")
		}
	})
}

func TestBlock_FirstBlockZeroPrev_FR_LED_02(t *testing.T) {
	e := ledger.Envelope{
		N: 1, Content: json.RawMessage(contentNoCase),
		Prev: [32]byte{}, SavedAt: savedAt,
		Signatures: []ledger.Signature{{By: "admin1", Certs: []string{"Y2VydDE="}, Sig: "c2ln"}},
	}
	b, err := ledger.NewBlock(e)
	if err != nil {
		t.Fatalf("NewBlock: %v", err)
	}
	if b.N != 1 {
		t.Fatalf("N = %d, want 1", b.N)
	}
	if !bytes.Contains(b.Envelope, []byte(`"prev":"`+zeroHex+`"`)) {
		t.Fatalf("envelope has no 64-zero prev: %s", b.Envelope)
	}
}

func TestBlock_ChainLinkBreaksWhenEarlierBlockChanges_FR_LED_02(t *testing.T) {
	e1 := dscEnvelope()
	e1.N = 1
	b1, err := ledger.NewBlock(e1)
	if err != nil {
		t.Fatalf("NewBlock 1: %v", err)
	}
	e2 := sessionEnvelope()
	e2.N = 2
	e2.Prev = b1.Code
	b2, err := ledger.NewBlock(e2)
	if err != nil {
		t.Fatalf("NewBlock 2: %v", err)
	}
	if !bytes.Contains(b2.Envelope, []byte(`"prev":"`+hex.EncodeToString(b1.Code[:])+`"`)) {
		t.Fatalf("block 2 does not carry block 1's code: %s", b2.Envelope)
	}

	e1.SavedAt = e1.SavedAt.Add(time.Second) // tamper with block 1
	b1t, err := ledger.NewBlock(e1)
	if err != nil {
		t.Fatalf("NewBlock 1 tampered: %v", err)
	}
	if b1t.Code == b1.Code {
		t.Fatal("changing block 1 did not change its code")
	}
	if b1t.Code == e2.Prev {
		t.Fatal("block 2's prev still matches the changed block 1")
	}
}

func TestBlock_CopiesCaseFieldsFromContent_FR_LED_02(t *testing.T) {
	b, err := ledger.NewBlock(dscEnvelope())
	if err != nil {
		t.Fatalf("NewBlock: %v", err)
	}
	if b.N != 48223 || b.CaseRef != "318/2026" || b.CaseSeq != 5 || b.ActionID != "00112233445566778899aabbccddeeff" {
		t.Fatalf("copies wrong: n=%d case=%q seq=%d id=%q", b.N, b.CaseRef, b.CaseSeq, b.ActionID)
	}
	if !bytes.Equal(b.Envelope, mustBytes(t, dscEnvelope())) {
		t.Fatal("Block.Envelope is not the exact envelope bytes")
	}
	if b.Code != ledger.Code(b.Envelope) {
		t.Fatal("Block.Code is not the code of Block.Envelope")
	}
}

func TestBlock_NoCaseGivesEmptyRefAndZeroSeq_FR_LED_02(t *testing.T) {
	e := ledger.Envelope{
		N: 7, Content: json.RawMessage(contentNoCase), Prev: prev32(0xab), SavedAt: savedAt,
		Signatures: []ledger.Signature{{By: "admin1", Certs: []string{"Y2VydDE="}, Sig: "c2ln"}},
	}
	b, err := ledger.NewBlock(e)
	if err != nil {
		t.Fatalf("NewBlock: %v", err)
	}
	if b.CaseRef != "" || b.CaseSeq != 0 {
		t.Fatalf("case = %q seq = %d, want empty and 0", b.CaseRef, b.CaseSeq)
	}
	if b.ActionID != "ffeeddccbbaa99887766554433221100" {
		t.Fatalf("ActionID = %q", b.ActionID)
	}
}

func TestBlock_AlgIsSHA256_NFR_INT_01(t *testing.T) {
	if ledger.Alg != "SHA-256" {
		t.Fatalf("Alg = %q", ledger.Alg)
	}
	b, err := ledger.NewBlock(dscEnvelope())
	if err != nil {
		t.Fatalf("NewBlock: %v", err)
	}
	if b.Alg != "SHA-256" {
		t.Fatalf("Block.Alg = %q", b.Alg)
	}
	if !bytes.Contains(b.Envelope, []byte(`"alg":"SHA-256"`)) {
		t.Fatal("envelope does not name the algorithm")
	}
}

func TestBlock_TimesAreUTCWithZ_NFR_INT_02(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	c := fixedContent()
	c.Time = time.Date(2026, 12, 9, 9, 48, 11, 0, ist) // 04:18:11Z
	e := dscEnvelope()
	e.Content = contentRaw(t, c)
	e.SavedAt = time.Date(2026, 12, 9, 9, 48, 11, 0, ist)

	b, err := ledger.NewBlock(e)
	if err != nil {
		t.Fatalf("NewBlock: %v", err)
	}
	for _, want := range []string{`"time":"2026-12-09T04:18:11Z"`, `"saved_at":"2026-12-09T04:18:11Z"`} {
		if !bytes.Contains(b.Envelope, []byte(want)) {
			t.Fatalf("envelope lacks %s: %s", want, b.Envelope)
		}
	}
	if bytes.Contains(b.Envelope, []byte("+05:30")) {
		t.Fatalf("envelope holds an IST offset: %s", b.Envelope)
	}
}

func TestBlock_FromEnvelopeRoundTrip_FR_LED_02(t *testing.T) {
	for name, e := range map[string]ledger.Envelope{"dsc": dscEnvelope(), "session": sessionEnvelope()} {
		t.Run(name, func(t *testing.T) {
			want, err := ledger.NewBlock(e)
			if err != nil {
				t.Fatalf("NewBlock: %v", err)
			}
			got, err := ledger.FromEnvelope(want.Envelope)
			if err != nil {
				t.Fatalf("FromEnvelope: %v", err)
			}
			if got.N != want.N || got.CaseRef != want.CaseRef || got.CaseSeq != want.CaseSeq ||
				got.ActionID != want.ActionID || got.Alg != want.Alg || got.Code != want.Code ||
				!bytes.Equal(got.Envelope, want.Envelope) {
				t.Fatalf("round trip differs:\n got %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestBlock_FromEnvelopeRefusesNonCanonical_FR_LED_02(t *testing.T) {
	good := mustBytes(t, dscEnvelope())
	cases := map[string][]byte{
		"trailing space": append(append([]byte(nil), good...), ' '),
		"spaced colon":   bytes.Replace(good, []byte(`"n":`), []byte(`"n": `), 1),
		"not json":       []byte("abc"),
		"empty":          nil,
		"unknown key":    bytes.Replace(good, []byte(`{"alg"`), []byte(`{"a":1,"alg"`), 1),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ledger.FromEnvelope(b); err == nil {
				t.Fatalf("FromEnvelope accepted %q", b)
			}
		})
	}
}
