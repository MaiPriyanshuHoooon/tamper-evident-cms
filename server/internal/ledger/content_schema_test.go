package ledger_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Bad content, written as raw canonical JSON (keys sorted, no spaces) so each
// one passes the canonical-form check and is refused only by the content
// schema of SDS 3.1: keys exactly action, actor, case (optional), data, id,
// role, time; id = 32 lowercase hex; action/actor/role non-empty text; time =
// UTC RFC 3339 whole seconds with Z; data an object; case non-empty text.
const (
	okID   = `"id":"00112233445566778899aabbccddeeff"`
	okTime = `"time":"2026-12-09T04:18:11Z"`
)

type badContent struct {
	name    string
	content string
	caseSeq int64 // 1 when the content names a case, else 0
}

func badContents() []badContent {
	return []badContent{
		{"empty object", `{}`, 0},
		{"missing action", `{"actor":"a","data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"missing actor", `{"action":"x","data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"missing data", `{"action":"x","actor":"a",` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"missing id", `{"action":"x","actor":"a","data":{},"role":"r",` + okTime + `}`, 0},
		{"missing role", `{"action":"x","actor":"a","data":{},` + okID + `,` + okTime + `}`, 0},
		{"missing time", `{"action":"x","actor":"a","data":{},` + okID + `,"role":"r"}`, 0},
		{"extra key", `{"action":"x","actor":"a","data":{},` + okID + `,"extra":1,"role":"r",` + okTime + `}`, 0},
		{"id zz", `{"action":"x","actor":"a","data":{},"id":"zz","role":"r",` + okTime + `}`, 0},
		{"id 31 chars", `{"action":"x","actor":"a","data":{},"id":"00112233445566778899aabbccddeef","role":"r",` + okTime + `}`, 0},
		{"id uppercase", `{"action":"x","actor":"a","data":{},"id":"00112233445566778899AABBCCDDEEFF","role":"r",` + okTime + `}`, 0},
		{"id number", `{"action":"x","actor":"a","data":{},"id":5,"role":"r",` + okTime + `}`, 0},
		{"action empty", `{"action":"","actor":"a","data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"action number", `{"action":5,"actor":"a","data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"actor empty", `{"action":"x","actor":"","data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"actor number", `{"action":"x","actor":5,"data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"role empty", `{"action":"x","actor":"a","data":{},` + okID + `,"role":"",` + okTime + `}`, 0},
		{"role number", `{"action":"x","actor":"a","data":{},` + okID + `,"role":5,` + okTime + `}`, 0},
		{"time with fraction", `{"action":"x","actor":"a","data":{},` + okID + `,"role":"r","time":"2026-12-09T04:18:11.5Z"}`, 0},
		{"time with offset", `{"action":"x","actor":"a","data":{},` + okID + `,"role":"r","time":"2026-12-09T09:48:11+05:30"}`, 0},
		{"time not a time", `{"action":"x","actor":"a","data":{},` + okID + `,"role":"r","time":"x"}`, 0},
		{"time number", `{"action":"x","actor":"a","data":{},` + okID + `,"role":"r","time":5}`, 0},
		{"data list", `{"action":"x","actor":"a","data":[],` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"data text", `{"action":"x","actor":"a","data":"x",` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"data null", `{"action":"x","actor":"a","data":null,` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"case empty", `{"action":"x","actor":"a","case":"","data":{},` + okID + `,"role":"r",` + okTime + `}`, 1},
		{"case number", `{"action":"x","actor":"a","case":5,"data":{},` + okID + `,"role":"r",` + okTime + `}`, 1},
		// Keys are matched exactly. Go's JSON reader folds case ("Case", and "caſe"
		// with U+017F, both read as "case"), so a reader of the exact bytes would see
		// one case and a folding reader another (M1 security audit, finding 1).
		{"folded case key beside case", `{"action":"x","actor":"a","case":"B/2026","caſe":"A/2026","data":{},` + okID + `,"role":"r",` + okTime + `}`, 1},
		{"Case in capitals, no case", `{"Case":"A/2026","action":"x","actor":"a","data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
		{"Case in capitals, with case_seq", `{"Case":"A/2026","action":"x","actor":"a","data":{},` + okID + `,"role":"r",` + okTime + `}`, 1},
		{"ID in capitals", `{"ID":"00112233445566778899aabbccddeeff","action":"x","actor":"a","data":{},"role":"r",` + okTime + `}`, 0},
		{"Action beside action", `{"Action":"y","action":"x","actor":"a","data":{},` + okID + `,"role":"r",` + okTime + `}`, 0},
	}
}

// sessionEnvelopeBytes builds canonical envelope bytes by hand around content.
func sessionEnvelopeBytes(content string, caseSeq int64) []byte {
	cs := ""
	if caseSeq > 0 {
		cs = fmt.Sprintf(`,"case_seq":%d`, caseSeq)
	}
	return []byte(`{"alg":"SHA-256"` + cs + `,"content":` + content +
		`,"kind":"session","n":1,"prev":"` + zeroHex + `","saved_at":"2026-12-09T04:18:11Z","session":{"no":1}}`)
}

func TestEnvelope_BytesRefusesBadContentSchema_FR_LED_01(t *testing.T) {
	for _, tc := range badContents() {
		t.Run(tc.name, func(t *testing.T) {
			e := ledger.Envelope{
				N: 1, CaseSeq: tc.caseSeq, Content: json.RawMessage(tc.content),
				SavedAt: savedAt, Session: 1,
			}
			if b, err := e.Bytes(); err == nil {
				t.Fatalf("Bytes accepted bad content, gave %s", b)
			}
		})
	}
}

func TestParseEnvelope_RefusesBadContentSchema_FR_LED_01(t *testing.T) {
	for _, tc := range badContents() {
		t.Run(tc.name, func(t *testing.T) {
			if e, err := ledger.ParseEnvelope(sessionEnvelopeBytes(tc.content, tc.caseSeq)); err == nil {
				t.Fatalf("ParseEnvelope accepted bad content: %+v", e)
			}
		})
	}
}

func TestLedger_AppendRefusesBadContentSchemaSavesNothing_FR_LED_01(t *testing.T) {
	conn := appDB(t)
	ctx := context.Background()
	for _, tc := range badContents() {
		s := ledger.Signed{Content: json.RawMessage(tc.content), Session: 1}
		if _, err := ledger.Append(ctx, conn, s, fixedTime); err == nil {
			t.Errorf("%s: Append accepted bad content", tc.name)
		}
	}
	if n := countRows(t, conn); n != 0 {
		t.Errorf("row count = %d, want 0", n)
	}
}

func TestContent_BytesRefusesInvalidUTF8_FR_LED_01(t *testing.T) {
	bad := strings.Repeat("a", 1) + "\xff" + "b"
	cases := map[string]func(c *ledger.Content){
		"actor":        func(c *ledger.Content) { c.Actor = "\xff" },
		"action":       func(c *ledger.Content) { c.Action = bad },
		"role":         func(c *ledger.Content) { c.Role = bad },
		"case":         func(c *ledger.Content) { c.Case = bad },
		"data value":   func(c *ledger.Content) { c.Data = map[string]any{"k": "a\xffb"} },
		"data key":     func(c *ledger.Content) { c.Data = map[string]any{"a\xffb": "v"} },
		"nested value": func(c *ledger.Content) { c.Data = map[string]any{"k": []any{map[string]any{"z": "a\xffb"}}} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			c := fixedContent()
			mutate(&c)
			if b, err := c.Bytes(); err == nil {
				t.Fatalf("Bytes accepted invalid UTF-8, gave %q", b)
			}
		})
	}
}
