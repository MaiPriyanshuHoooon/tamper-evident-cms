package signer_test

// What the window shows, and what one click signs (FR-SIG-04, FR-SIG-05,
// FR-WF-04; SDS 3.1, 3.7).

import (
	"bytes"
	"strings"
	"testing"
)

func TestSigner_WindowShowsEveryField_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	c := content(t, "items.returned", "prao", "318/2026", map[string]any{
		"items": []any{"MARK-A", "MARK-B"},
		"handed_over_by": map[string]any{
			"name": "Head Constable Verma", "belt_no": "BELT-4471",
		},
		"seal_intact":           false,
		"box_count":             int64(907),
		"field_nobody_expected": "UNEXPECTED-VALUE-1",
		"nested":                []any{map[string]any{"deep_key": []any{"DEEP-VALUE-2"}}},
		"empty_text_field":      "",
		"empty_list_field":      []any{},
		"empty_object_field":    map[string]any{},
	})
	id := r.askSign(c)
	page := text(r.window())
	for _, want := range []string{
		"items.returned", "prao", "318/2026", "analyst", "2026-12-09T04:18:11Z",
		"items", "MARK-A", "MARK-B", "handed_over_by", "name", "Head Constable Verma",
		"belt_no", "BELT-4471", "seal_intact", "false", "box_count", "907",
		"field_nobody_expected", "UNEXPECTED-VALUE-1", "nested", "deep_key", "DEEP-VALUE-2",
		"empty_text_field", "empty_list_field", "empty_object_field",
		// Times are stored in UTC and shown in IST (CLAUDE.md 6).
		"09:48", "IST",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the window does not show %q", want)
		}
	}
	r.confirm(id)
	r.signed(id, c)
}

func TestSigner_WindowEscapesHTML_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	c := content(t, "item.not_examined", "prao", "318/2026", map[string]any{
		"reason":       `<script>alert("x")</script>`,
		"<b>key</b>":   "</form><form action=//evil.example>",
		"ampersand_kv": "A &amp; B",
	})
	r.askSign(c)
	page := r.window()
	for _, raw := range []string{"<script>alert", "<b>key</b>", "<form action=//evil.example>"} {
		if strings.Contains(page, raw) {
			t.Errorf("the page holds %q unescaped", raw)
		}
	}
	// The officer still reads exactly what is signed.
	for _, want := range []string{`<script>alert(`, "<b>key</b>", "</form><form action=//evil.example>", "A &amp; B"} {
		if !strings.Contains(text(page), want) {
			t.Errorf("the window does not show %q", want)
		}
	}
}

func TestSigner_WindowShowsHiddenCharactersEscaped_FR_SIG_04(t *testing.T) {
	for _, c := range []struct {
		r    rune
		code string
	}{
		{0x202E, "202e"}, {0x202D, "202d"}, {0x2066, "2066"}, {0x2069, "2069"},
		{0x200E, "200e"}, {0x200F, "200f"}, {0x061C, "061c"}, {0x200B, "200b"},
		{0xFEFF, "feff"}, {0x007F, "007f"}, {0x0085, "0085"}, {0x009B, "009b"},
		{0x0007, "0007"}, {0x0000, "0000"},
	} {
		t.Run(c.code, func(t *testing.T) {
			r := signedIn(t)
			raw := "report" + string(c.r) + "gpj.exe"
			r.askSign(content(t, "item.not_examined", "prao", "318/2026",
				map[string]any{"reason": raw, "key" + string(c.r) + "end": "v"}))
			page := r.window()
			if strings.ContainsRune(page, c.r) || strings.ContainsRune(text(page), c.r) {
				t.Fatalf("U+%s is in the page as itself", strings.ToUpper(c.code))
			}
			low := strings.ToLower(text(page))
			if strings.Count(low, `u`+c.code)+strings.Count(low, `u+`+c.code) < 2 {
				t.Fatalf("U+%s is not shown escaped, in the value and in the key", strings.ToUpper(c.code))
			}
		})
	}
}

func TestSigner_RefusesWhatIsNotLedgerContent_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	opens := r.opens()
	const tail = `"id":"00112233445566778899aabbccddeeff","role":"analyst","time":"2026-12-09T04:18:11Z"}`
	good := `{"action":"case.rejected","actor":"prao","data":{},` + tail
	for name, c := range map[string]string{
		"empty":               "",
		"not JSON":            "please sign",
		"a sign-in challenge": string(challenge()),
		"a list":              "[" + good + "]",
		"space":               `{"action": "case.rejected","actor":"prao","data":{},` + tail,
		"trailing newline":    good + "\n",
		"two values":          good + good,
		"keys not sorted":     `{"actor":"prao","action":"case.rejected","data":{},` + tail,
		"duplicate key":       `{"action":"case.rejected","actor":"prao","data":{"a":1,"a":2},` + tail,
		"escaped letter":      `{"action":"case.rejected","actor":"prao","data":{"a":"\u0041"},` + tail,
		"fraction":            `{"action":"case.rejected","actor":"prao","data":{"a":1.5},` + tail,
		"null":                `{"action":"case.rejected","actor":"prao","data":{"a":null},` + tail,
		"invalid UTF-8":       `{"action":"case.rejected","actor":"prao","data":{"a":"` + "\xff\xfe" + `"},` + tail,
		"unknown top key":     `{"action":"case.rejected","actor":"prao","data":{},"extra":1,` + tail,
		"no actor":            `{"action":"case.rejected","data":{},` + tail,
		"no data":             `{"action":"case.rejected","actor":"prao",` + tail,
		"data not an object":  `{"action":"case.rejected","actor":"prao","data":[],` + tail,
		"empty actor":         `{"action":"case.rejected","actor":"","data":{},` + tail,
		"folded case key":     `{"action":"case.rejected","actor":"prao","case":"1/2026","caſe":"2/2026","data":{},` + tail,
	} {
		if w := r.postSign([]byte(c)); !refused(w) {
			t.Errorf("%s: status %d, want a refusal", name, w.Code)
		}
	}
	for name, body := range map[string]any{
		"no contents":  map[string]any{},
		"empty list":   map[string]any{"contents": []string{}},
		"bad base64":   map[string]any{"contents": []string{"not base64!"}},
		"not a list":   map[string]any{"contents": b64([]byte(good))},
		"not a object": []string{good},
	} {
		if w := r.page("POST", "/v1/sign", body); !refused(w) {
			t.Errorf("%s: status %d, want a refusal", name, w.Code)
		}
	}
	if r.opens() != opens || len(r.tok.signatures()) != 1 {
		t.Fatal("a refused content opened the window or was signed")
	}
	r.askSign([]byte(good)) // the plain form is accepted
}

func TestSigner_OneClickSignsSeveralAssignments_FR_WF_04(t *testing.T) {
	r := signedIn(t)
	a := content(t, "items.assigned", "tlead", "318/2026", map[string]any{
		"items": []any{"A"}, "assignments": []any{map[string]any{"mark": "A", "analyst": "analyst-one"}}})
	b := content(t, "items.assigned", "tlead", "322/2026", map[string]any{
		"items": []any{"B"}, "assignments": []any{map[string]any{"mark": "B", "analyst": "analyst-two"}}})
	id := r.askSign(a, b)
	page := text(r.window())
	for _, want := range []string{"318/2026", "322/2026", "analyst-one", "analyst-two"} {
		if !strings.Contains(page, want) {
			t.Errorf("the window does not show %q", want)
		}
	}
	r.confirm(id)
	r.signed(id, a, b) // one signature each, in order
	got := r.tok.signatures()
	if len(got) != 3 || !bytes.Equal(got[1], a) || !bytes.Equal(got[2], b) {
		t.Fatalf("the token signed %d messages after sign-in, want exactly the two contents", len(got)-1)
	}
}

func TestSigner_SeveralContentsOnlyForAssignment_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	assigned := content(t, "items.assigned", "prao", "318/2026", map[string]any{"items": []any{"A"}})
	other := content(t, "item.not_examined", "prao", "322/2026", map[string]any{"reason": "r"})
	other2 := content(t, "item.not_examined", "prao", "323/2026", map[string]any{"reason": "r"})
	otherActor := content(t, "items.assigned", "someone-else", "324/2026", map[string]any{"items": []any{"A"}})
	for name, batch := range map[string][][]byte{
		"two other actions":   {other, other2},
		"assignment + other":  {assigned, other},
		"other + assignment":  {other, assigned},
		"two different actor": {assigned, otherActor},
		"one bad content":     {assigned, []byte("x")},
	} {
		if w := r.postSign(batch...); !refused(w) {
			t.Errorf("%s: status %d, want a refusal", name, w.Code)
		}
	}
	if len(r.tok.signatures()) != 1 {
		t.Fatal("signed")
	}
}

func TestSigner_FailedSignatureGivesNoPartialResult_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	a := content(t, "items.assigned", "tlead", "318/2026", map[string]any{"items": []any{"A"}})
	b := content(t, "items.assigned", "tlead", "322/2026", map[string]any{"items": []any{"B"}})
	id := r.askSign(a, b)
	r.tok.set(func() { r.tok.failSign = r.tok.signCall + 2 })
	r.confirm(id)
	r.notDone("sign", id)
}

func TestSigner_ActorStaysTheSameForTheSitting_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	by := func(actor string) []byte {
		return content(t, "item.not_examined", actor, "318/2026", map[string]any{"reason": "r"})
	}
	// A cancelled request was not signed: it fixes nobody.
	r.cancel(r.askSign(by("typo")))
	c := by("prao")
	id := r.askSign(c)
	r.confirm(id)
	r.signed(id, c)
	for _, actor := range []string{"other", "PRAO", "prao "} {
		if w := r.postSign(by(actor)); !refused(w) {
			t.Errorf("actor %q: status %d, want a refusal", actor, w.Code)
		}
	}
	c = by("prao")
	id = r.askSign(c)
	r.confirm(id)
	r.signed(id, c)
	// A new sign-in starts a new sitting.
	r.signIn()
	c = by("other")
	id = r.askSign(c)
	r.confirm(id)
	r.signed(id, c)
}
