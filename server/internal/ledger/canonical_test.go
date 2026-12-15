package ledger_test

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Vector source: RFC 8785 section 3.2.3 (sorting of object properties by
// UTF-16 code units). The expected order is the one printed in the RFC:
// CR, "1", U+0080, o-umlaut, euro sign, emoji (U+1F600), Hebrew dalet with dagesh.
func TestCanonical_SortsKeysByUTF16_FR_LED_01(t *testing.T) {
	in := `{"\u20ac":"Euro Sign","\r":"Carriage Return","\ufb33":"Hebrew Letter Dalet With Dagesh","1":"One","\ud83d\ude00":"Emoji: Grinning Face","\u0080":"Control","\u00f6":"Latin Small Letter O With Diaeresis"}`
	want := "{\"\\r\":\"Carriage Return\",\"1\":\"One\",\"\u0080\":\"Control\",\"\u00f6\":\"Latin Small Letter O With Diaeresis\",\"\u20ac\":\"Euro Sign\",\"\U0001F600\":\"Emoji: Grinning Face\",\"\ufb33\":\"Hebrew Letter Dalet With Dagesh\"}"

	got, err := ledger.Canonical([]byte(in))
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	if string(got) != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestCanonical_RemovesWhitespaceAndSortsNested_FR_LED_01(t *testing.T) {
	in := " {\n \"b\" : [ 1 , 2 , { \"z\" : true , \"a\" : false } ] ,\n \"a\" : \"x\" \t}\n"
	want := `{"a":"x","b":[1,2,{"a":false,"z":true}]}`

	got, err := ledger.Canonical([]byte(in))
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestCanonical_SameBytesForAnyKeyOrder_FR_LED_01(t *testing.T) {
	a, err := ledger.Canonical([]byte(`{"x":1,"y":{"p":1,"q":2},"z":[true]}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ledger.Canonical([]byte(`{"z":[true],"y":{"q":2,"p":1},"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatalf("different bytes: %s vs %s", a, b)
	}
}

func TestCanonical_StringEscaping_FR_LED_01(t *testing.T) {
	// Input uses every JSON escape; output must use only the RFC 8785 forms:
	// \" \\ \b \f \n \r \t, other controls as lowercase \u00xx, all else literal
	// ("/" , non-ASCII, U+2028, DEL).
	in := `{"s":"a\/b\u00e9\u001F\u2028\"\\\b\f\n\r\t\u007f\u0000\u000b"}`
	want := "{\"s\":\"a/b\u00e9\\u001f\u2028\\\"\\\\\\b\\f\\n\\r\\t\u007f\\u0000\\u000b\"}"

	got, err := ledger.Canonical([]byte(in))
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	if string(got) != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestCanonical_AcceptsWholeNumbersInRange_FR_LED_01(t *testing.T) {
	cases := map[string]string{
		`{"n":0}`:                        `{"n":0}`,
		`{"n":-5}`:                       `{"n":-5}`,
		`{"n":9007199254740991}`:         `{"n":9007199254740991}`,
		`{"n":-9007199254740991}`:        `{"n":-9007199254740991}`,
		`{"a":[1,2,3],"b":"é","c":true}`: `{"a":[1,2,3],"b":"é","c":true}`,
	}
	for in, want := range cases {
		got, err := ledger.Canonical([]byte(in))
		if err != nil {
			t.Errorf("Canonical(%s): %v", in, err)
			continue
		}
		if string(got) != want {
			t.Errorf("Canonical(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestCanonical_RefusesUnsupportedInput_FR_LED_01(t *testing.T) {
	cases := map[string]string{
		"fraction":             `{"n":1.5}`,
		"float with zero":      `{"n":1.0}`,
		"exponent":             `{"n":1e3}`,
		"capital exponent":     `{"n":1E3}`,
		"above max":            `{"n":9007199254740992}`,
		"below min":            `{"n":-9007199254740992}`,
		"huge":                 `{"n":123456789012345678901234567890}`,
		"leading zero":         `{"n":01}`,
		"null value":           `{"n":null}`,
		"null in array":        `{"n":[1,null]}`,
		"duplicate key":        `{"a":1,"a":2}`,
		"duplicate by escape":  `{"a":1,"\u0061":2}`,
		"nested duplicate":     `{"o":{"k":1,"k":1}}`,
		"invalid UTF-8":        "{\"a\":\"\xff\"}",
		"invalid UTF-8 in key": "{\"\xc3\":1}",
		"trailing data":        `{"a":1} {"b":2}`,
		"trailing garbage":     `{"a":1}x`,
		"truncated":            `{"a":`,
		"not JSON":             `hello`,
		"empty":                ``,
		"single quotes":        `{'a':1}`,
		"trailing comma":       `{"a":1,}`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ledger.Canonical([]byte(in))
			if err == nil {
				t.Fatalf("Canonical(%q) = %q, want an error", in, got)
			}
		})
	}
}
