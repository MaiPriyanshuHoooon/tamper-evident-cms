package ledger_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Fixed content. Expected bytes worked out by hand from SDS 3.1 / RFC 8785:
// keys sorted (action, actor, case, data, id, role, time); data keys sorted
// (alg, count, imaged, item, list, ok, verified); no spaces; "/" literal.
const contentWithCase = `{"action":"item.imaged","actor":"prao","case":"318/2026","data":{"alg":"SHA-256","count":2,"imaged":"b42e","item":"A","list":["x",1],"ok":true,"verified":"b42e"},"id":"00112233445566778899aabbccddeeff","role":"analyst","time":"2026-12-09T04:18:11Z"}`

// Same without "case" (a user or certificate block).
const contentNoCase = `{"action":"user.created","actor":"admin1","data":{"user":"prao"},"id":"ffeeddccbbaa99887766554433221100","role":"admin","time":"2026-12-09T04:18:11Z"}`

var (
	savedAt = time.Date(2026, 12, 9, 4, 18, 11, 0, time.UTC)
	prevHex = strings.Repeat("ab", 32)
	crlHex  = strings.Repeat("c1", 32)
	zeroHex = strings.Repeat("00", 32)
)

func fixedContent() ledger.Content {
	return ledger.Content{
		Action: "item.imaged",
		Actor:  "prao",
		Case:   "318/2026",
		Data: map[string]any{
			"alg":      "SHA-256",
			"imaged":   "b42e",
			"verified": "b42e",
			"item":     "A",
			"count":    int64(2),
			"ok":       true,
			"list":     []any{"x", int64(1)},
		},
		ID:   "00112233445566778899aabbccddeeff",
		Role: "analyst",
		Time: savedAt,
	}
}

func prev32(b byte) [32]byte {
	var p [32]byte
	for i := range p {
		p[i] = b
	}
	return p
}

func dscEnvelope() ledger.Envelope {
	return ledger.Envelope{
		N:       48223,
		CaseSeq: 5,
		Content: json.RawMessage(contentWithCase),
		Prev:    prev32(0xab),
		SavedAt: savedAt,
		Signatures: []ledger.Signature{{
			By:    "prao",
			Certs: []string{"Y2VydDE=", "Y2VydDI="},
			CRLs:  []string{crlHex},
			Sig:   "c2ln",
		}},
	}
}

// ---- Content ----

func TestContent_BytesExactCanonicalForm_FR_LED_01(t *testing.T) {
	got, err := fixedContent().Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if string(got) != contentWithCase {
		t.Fatalf("got  %s\nwant %s", got, contentWithCase)
	}
}

func TestContent_OmitsCaseWhenEmpty_FR_LED_01(t *testing.T) {
	c := ledger.Content{
		Action: "user.created", Actor: "admin1", Role: "admin",
		Data: map[string]any{"user": "prao"},
		ID:   "ffeeddccbbaa99887766554433221100", Time: savedAt,
	}
	got, err := c.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if string(got) != contentNoCase {
		t.Fatalf("got  %s\nwant %s", got, contentNoCase)
	}
}

func TestContent_TimeConvertedToUTC_FR_LED_01(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	c := fixedContent()
	c.Time = time.Date(2026, 12, 9, 9, 48, 11, 0, ist) // = 04:18:11Z
	got, err := c.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if string(got) != contentWithCase {
		t.Fatalf("got  %s\nwant %s", got, contentWithCase)
	}
}

func TestContent_RefusesBadInput_FR_LED_01(t *testing.T) {
	mut := map[string]func(*ledger.Content){
		"sub-second time": func(c *ledger.Content) { c.Time = savedAt.Add(500 * time.Millisecond) },
		"zero time":       func(c *ledger.Content) { c.Time = time.Time{} },
		"empty action":    func(c *ledger.Content) { c.Action = "" },
		"empty actor":     func(c *ledger.Content) { c.Actor = "" },
		"empty role":      func(c *ledger.Content) { c.Role = "" },
		"empty ID":        func(c *ledger.Content) { c.ID = "" },
		"short ID":        func(c *ledger.Content) { c.ID = "0011" },
		"uppercase ID":    func(c *ledger.Content) { c.ID = strings.ToUpper(c.ID) },
		"non-hex ID":      func(c *ledger.Content) { c.ID = strings.Repeat("zz", 16) },
		"float64 in data": func(c *ledger.Content) { c.Data["f"] = float64(1.5) },
		"whole float64":   func(c *ledger.Content) { c.Data["f"] = float64(2) },
		"nil in data":     func(c *ledger.Content) { c.Data["n"] = nil },
		"nil in list":     func(c *ledger.Content) { c.Data["l"] = []any{nil} },
		"float in nested": func(c *ledger.Content) { c.Data["m"] = map[string]any{"f": float64(1)} },
		"out of range":    func(c *ledger.Content) { c.Data["big"] = int64(9007199254740992) },
	}
	for name, f := range mut {
		t.Run(name, func(t *testing.T) {
			c := fixedContent()
			f(&c)
			if got, err := c.Bytes(); err == nil {
				t.Fatalf("Bytes() = %s, want an error", got)
			}
		})
	}
}

func TestNewID_32LowercaseHexAndUnique_FR_LED_06(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{32}$`)
	a, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	b, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if !re.MatchString(a) || !re.MatchString(b) {
		t.Fatalf("not 32 lowercase hex: %q %q", a, b)
	}
	if a == b {
		t.Fatalf("two IDs are equal: %s", a)
	}
}

// ---- Envelope ----

func TestEnvelope_DSCBytesExact_FR_LED_01(t *testing.T) {
	want := `{"alg":"SHA-256","case_seq":5,"content":` + contentWithCase +
		`,"kind":"dsc","n":48223,"prev":"` + prevHex +
		`","saved_at":"2026-12-09T04:18:11Z","signatures":[{"by":"prao","certs":["Y2VydDE=","Y2VydDI="],"crls":["` + crlHex + `"],"sig":"c2ln"}]}`

	got, err := dscEnvelope().Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestEnvelope_SessionBytesExact_FR_LED_01(t *testing.T) {
	e := ledger.Envelope{
		N: 48224, CaseSeq: 6, Content: json.RawMessage(contentWithCase),
		Prev: prev32(0xab), SavedAt: savedAt, Session: 17,
	}
	want := `{"alg":"SHA-256","case_seq":6,"content":` + contentWithCase +
		`,"kind":"session","n":48224,"prev":"` + prevHex +
		`","saved_at":"2026-12-09T04:18:11Z","session":{"no":17}}`

	got, err := e.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestEnvelope_FirstBlockZeroPrevNoCaseOmitsCaseSeqAndEmptyCRLsPresent_FR_LED_02(t *testing.T) {
	e := ledger.Envelope{
		N: 1, CaseSeq: 0, Content: json.RawMessage(contentNoCase),
		Prev: [32]byte{}, SavedAt: savedAt,
		Signatures: []ledger.Signature{{By: "admin1", Certs: []string{"Y2VydDE="}, Sig: "c2ln"}},
	}
	want := `{"alg":"SHA-256","content":` + contentNoCase +
		`,"kind":"dsc","n":1,"prev":"` + zeroHex +
		`","saved_at":"2026-12-09T04:18:11Z","signatures":[{"by":"admin1","certs":["Y2VydDE="],"crls":[],"sig":"c2ln"}]}`

	got, err := e.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestEnvelope_TwoSignatures_FR_LED_01(t *testing.T) {
	e := dscEnvelope()
	e.Signatures = append(e.Signatures, ledger.Signature{By: "boss", Certs: []string{"Y2VydDM="}, CRLs: []string{crlHex}, Sig: "c2lnMg=="})
	got, err := e.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if !strings.Contains(string(got), `"signatures":[{"by":"prao",`) || !strings.Contains(string(got), `},{"by":"boss","certs":["Y2VydDM="],"crls":["`+crlHex+`"],"sig":"c2lnMg=="}]}`) {
		t.Fatalf("both signatures must appear in order: %s", got)
	}
}

func TestEnvelope_ContentAppearsVerbatim_FR_LED_01(t *testing.T) {
	got, err := dscEnvelope().Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"content":`+contentWithCase+`,"kind"`) {
		t.Fatalf("content bytes not verbatim in envelope: %s", got)
	}
}

func TestEnvelope_RefusesBadInput_FR_LED_01(t *testing.T) {
	sig := dscEnvelope().Signatures
	mut := map[string]func(*ledger.Envelope){
		"signatures and session":         func(e *ledger.Envelope) { e.Session = 3 },
		"neither signatures nor session": func(e *ledger.Envelope) { e.Signatures = nil },
		"negative session":               func(e *ledger.Envelope) { e.Signatures = nil; e.Session = -1 },
		"N zero":                         func(e *ledger.Envelope) { e.N = 0 },
		"N negative":                     func(e *ledger.Envelope) { e.N = -4 },
		"negative case_seq":              func(e *ledger.Envelope) { e.CaseSeq = -1 },
		"case in content, no case_seq":   func(e *ledger.Envelope) { e.CaseSeq = 0 },
		"case_seq, no case in content":   func(e *ledger.Envelope) { e.Content = json.RawMessage(contentNoCase) },
		"content with spaces": func(e *ledger.Envelope) {
			e.Content = json.RawMessage(strings.Replace(contentWithCase, `"actor":`, `"actor": `, 1))
		},
		"content keys unsorted": func(e *ledger.Envelope) { e.Content = json.RawMessage(`{"actor":"prao","action":"x"}`) },
		"content not JSON":      func(e *ledger.Envelope) { e.Content = json.RawMessage(`nope`) },
		"content empty":         func(e *ledger.Envelope) { e.Content = nil },
		"sub-second saved_at":   func(e *ledger.Envelope) { e.SavedAt = savedAt.Add(time.Millisecond) },
	}
	for name, f := range mut {
		t.Run(name, func(t *testing.T) {
			e := dscEnvelope()
			e.Signatures = append([]ledger.Signature(nil), sig...)
			f(&e)
			if got, err := e.Bytes(); err == nil {
				t.Fatalf("Bytes() = %s, want an error", got)
			}
		})
	}
}

func TestEnvelope_SavedAtConvertedToUTC_FR_LED_01(t *testing.T) {
	e := dscEnvelope()
	e.SavedAt = time.Date(2026, 12, 9, 9, 48, 11, 0, time.FixedZone("IST", 5*3600+30*60))
	got, err := e.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"saved_at":"2026-12-09T04:18:11Z"`) {
		t.Fatalf("saved_at not UTC Z: %s", got)
	}
}

func TestParseEnvelope_RoundTrip_FR_LED_01(t *testing.T) {
	sessionEnv := ledger.Envelope{
		N: 48224, CaseSeq: 6, Content: json.RawMessage(contentWithCase),
		Prev: prev32(0xcd), SavedAt: savedAt, Session: 17,
	}
	noCaseEnv := ledger.Envelope{
		N: 1, Content: json.RawMessage(contentNoCase), SavedAt: savedAt,
		Signatures: []ledger.Signature{{By: "admin1", Certs: []string{"Y2VydDE="}, CRLs: []string{}, Sig: "c2ln"}},
	}
	for name, e := range map[string]ledger.Envelope{"dsc": dscEnvelope(), "session": sessionEnv, "no case": noCaseEnv} {
		t.Run(name, func(t *testing.T) {
			b, err := e.Bytes()
			if err != nil {
				t.Fatalf("Bytes: %v", err)
			}
			p, err := ledger.ParseEnvelope(b)
			if err != nil {
				t.Fatalf("ParseEnvelope: %v", err)
			}
			if p.N != e.N || p.CaseSeq != e.CaseSeq || p.Session != e.Session || p.Prev != e.Prev || !p.SavedAt.Equal(e.SavedAt) {
				t.Fatalf("scalar fields differ: got %+v want %+v", p, e)
			}
			if string(p.Content) != string(e.Content) {
				t.Fatalf("content not byte-for-byte: %s vs %s", p.Content, e.Content)
			}
			if len(p.Signatures) != len(e.Signatures) {
				t.Fatalf("signature count: %d vs %d", len(p.Signatures), len(e.Signatures))
			}
			for i, s := range e.Signatures {
				g := p.Signatures[i]
				if g.By != s.By || g.Sig != s.Sig || strings.Join(g.Certs, ",") != strings.Join(s.Certs, ",") || strings.Join(g.CRLs, ",") != strings.Join(s.CRLs, ",") {
					t.Fatalf("signature %d differs: %+v vs %+v", i, g, s)
				}
			}
			again, err := p.Bytes()
			if err != nil {
				t.Fatalf("re-Bytes: %v", err)
			}
			if string(again) != string(b) {
				t.Fatalf("bytes differ after round trip:\n%s\n%s", again, b)
			}
		})
	}
}

func TestParseEnvelope_RefusesNonCanonicalOrUnknown_FR_LED_01(t *testing.T) {
	valid, err := dscEnvelope().Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	v := string(valid)
	cases := map[string]string{
		"extra space":      strings.Replace(v, `"n":`, `"n": `, 1),
		"leading space":    " " + v,
		"trailing newline": v + "\n",
		"reordered keys":   strings.Replace(v, `"kind":"dsc","n":48223`, `"n":48223,"kind":"dsc"`, 1),
		"unknown key":      strings.TrimSuffix(v, "}") + `,"zzz":1}`,
		"other algorithm":  strings.Replace(v, `"alg":"SHA-256"`, `"alg":"SHA-512"`, 1),
		"content spaced":   strings.Replace(v, `"actor":"prao"`, `"actor": "prao"`, 1),
		"not JSON":         `garbage`,
		"empty":            ``,
		"both kinds":       strings.TrimSuffix(v, "}") + `,"session":{"no":3}}`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if e, err := ledger.ParseEnvelope([]byte(in)); err == nil {
				t.Fatalf("ParseEnvelope accepted %q as %+v", in, e)
			}
		})
	}
}
