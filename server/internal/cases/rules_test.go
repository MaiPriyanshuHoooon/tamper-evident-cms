package cases

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// The page checks the same rules before the officer signs (web/src/rules.test.ts). Both read testdata/rules.json,
// so that the server and the page cannot disagree on these values.
func TestFieldRulesAreThoseOfThePage_FR_CASE_01_FR_ITEM_01(t *testing.T) {
	raw, err := os.ReadFile("testdata/rules.json")
	if err != nil {
		t.Fatal(err)
	}
	var rules map[string]struct{ Good, Bad []string }
	if err := json.Unmarshal(raw, &rules); err != nil {
		t.Fatal(err)
	}
	quoted := func(s string) json.RawMessage {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	checks := map[string]func(string) error{
		"case_ref": func(s string) error { return CheckRef(s, time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)) },
		"seal_no":  func(s string) error { _, err := SealNumber(quoted(s), "seal_no"); return err },
		"serial_no": func(s string) error {
			if _, err := Text(quoted(s), "serial_no"); err != nil {
				return err
			}
			return plain(s, "serial_no")
		},
		"imei": func(s string) error { _, err := imei(quoted(s)); return err },
		"mac":  func(s string) error { _, err := mac(quoted(s)); return err },
		"text": func(s string) error { _, err := Text(quoted(s), "unit"); return err },
	}
	if len(rules) != len(checks) {
		t.Fatalf("%d rules in the file, %d checked", len(rules), len(checks))
	}
	for name, r := range rules {
		for _, v := range r.Good {
			if err := checks[name](v); err != nil {
				t.Errorf("%s %q refused: %v", name, v, err)
			}
		}
		for _, v := range r.Bad {
			if checks[name](v) == nil {
				t.Errorf("%s %q taken", name, v)
			}
		}
	}
}
