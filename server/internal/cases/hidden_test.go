package cases_test

// Finding N3 of the check of the M4 fixes (docs/08-reviews/M4-workflow.md; REVIEW.md D-48): a text may hold no
// invisible character, except U+200C and U+200D, which Hindi needs; the free fields of an item that hold a number
// or identifier take plain (ASCII) characters only.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// hiddenCharacters show nothing on a screen or in print. Code points from the Unicode character database.
var hiddenCharacters = map[string]string{
	"zero width space":          "\u200b",
	"soft hyphen":               "\u00ad",
	"word joiner":               "\u2060",
	"byte order mark":           "\ufeff",
	"invisible times":           "\u2062",
	"mongolian vowel separator": "\u180e",
	"language tag":              "\U000e0001",
	"tag capital A":             "\U000e0041",
	"cancel tag":                "\U000e007f",
	"line separator":            "\u2028",
	"paragraph separator":       "\u2029",
	"combining grapheme joiner": "\u034f",
	"hangul filler":             "\u3164",
	"variation selector 1":      "\ufe00",
}

func TestText_RefusesAnInvisibleCharacterInsideAText_FR_CASE_01(t *testing.T) {
	for name, hidden := range hiddenCharacters {
		t.Run(name, func(t *testing.T) {
			for _, s := range []string{"Seal" + hidden + "intact", "Seal intact" + hidden, hidden + "Seal intact", "रक्त" + hidden + "के नमूने"} {
				raw, err := json.Marshal(s)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := cases.Text(raw, "reason"); !errors.Is(err, cases.ErrInvalid) {
					t.Errorf("%+q: err = %v, want ErrInvalid", s, err)
				}
			}
		})
	}
}

// The texts of a registration, each with a zero width space inside.
func TestRegistrationTexts_RefuseAnInvisibleCharacter_FR_CASE_01(t *testing.T) {
	const bad = "Abc\u200bdef"
	for _, key := range []string{"unit", "offence", "exam_required", "police_station", "court", "priority_reason"} {
		t.Run(key, func(t *testing.T) { refusesObj(t, with(key, bad), key) })
	}
	t.Run("sections", func(t *testing.T) { refusesObj(t, with("sections", []any{bad}), "sections") })
	for _, key := range []string{"seized_place", "seized_by", "make", "model", "colour"} {
		t.Run(key, func(t *testing.T) { refusesItem(t, itemWith(key, bad), key) })
	}
	t.Run("a type field", func(t *testing.T) { refusesItem(t, itemWith("type_fields", obj{"os": bad}), "os") })
	t.Run("damage", func(t *testing.T) {
		c := cond()
		c["damage"] = bad
		refusesCond(t, c, "damage")
	})
	t.Run("document name", func(t *testing.T) {
		docs := validDocs()
		docs[0].(obj)["name"] = bad + ".pdf"
		refusesDocList(t, docs, "name")
	})
}

// The one identifier among the type fields that the intake screen sends is the ICCID of a SIM card. A look-alike
// digit or letter in it would name another card (FR-ITEM-02, FR-ITEM-04).
func TestParseItems_IdentifierTypeFieldTakesOnlyPlainCharacters_FR_ITEM_02(t *testing.T) {
	sim := func(iccid string) obj {
		it := itemObj("M-1", "sim")
		it["type_fields"] = obj{"iccid": iccid}
		return it
	}
	for _, ok := range []string{"8991101200003204510", "8991 1012-0000/3204510F"} {
		if _, err := parseOne(t, sim(ok)); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for name, bad := range map[string]string{
		"full width digit":  "899110120000320451\uff10",
		"Devanagari digits": "८९९११०१२",
		"Cyrillic O":        "89911012\u041e",
		"en dash":           "8991\u20131012",
		"no-break space":    "8991\u00a01012",
		"zero width joiner": "8991\u200d1012",
	} {
		t.Run(name, func(t *testing.T) { refusesItem(t, sim(bad), "iccid") })
	}
}
