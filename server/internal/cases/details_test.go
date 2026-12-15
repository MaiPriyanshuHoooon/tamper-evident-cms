package cases_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// D-14, THE NULL RULE for every case parser (ParseDetails, ParseDocuments, ParseItems, ParseCondition).
// The ledger refuses null in signed content, so content never holds null:
//   - an optional key is OMITTED when it has no value; an explicit JSON null is refused (ErrInvalid naming the key);
//   - a required key that is missing is refused;
//   - unknown, repeated and case-folded keys are refused.
//
// Optional keys: details fir, gd, order (at least one present), due_date and due_reason (both present or both omitted);
// documents mark (required for source_part_a, absent for request_letter, seizure_list and seal_impression, optional for other);
// items make and model (required for the five physical types), colour, serial_no, imei, uin, uid, mac, cloud_id;
// condition battery, damage, sim_present, card_present.
//
// "now" is 2026-12-15 20:00 UTC = 2026-12-16 01:30 IST. The IST date is the
// "today" that registered_on is checked against (times are shown in IST, CLAUDE.md §6).
var now = time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)

type obj = map[string]any

func valid() obj {
	return obj{
		"registered_on":             "2026-12-10",
		"unit":                      "Cyber Crime Unit",
		"offence":                   "Cheating by personation",
		"exam_required":             "Extract chats and call records",
		"fir":                       obj{"no": "123/2026", "date": "2026-12-01"},
		"police_station":            "Central PS",
		"sections":                  []any{"BNS 318", "BNS 319"},
		"court":                     "CJM Court, Lucknow",
		"pending_before_2024_07_01": false,
		"due_date":                  "2026-12-30",
		"due_reason":                "Court hearing",
		"priority_requested":        "urgent",
		"priority_reason":           "Suspect is in custody",
	}
}

// drop removes keys from o (an omitted optional key means "no value", D-14).
func drop(o obj, keys ...string) obj {
	for _, k := range keys {
		delete(o, k)
	}
	return o
}

func with(k string, v any) obj { o := valid(); o[k] = v; return o }
func without(k string) obj     { o := valid(); delete(o, k); return o }

func parse(t *testing.T, o obj) (cases.Details, error) {
	t.Helper()
	raw, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	return cases.ParseDetails(raw, now)
}

// refuses expects ErrInvalid and that the message names key.
func refuses(t *testing.T, raw string, key string) {
	t.Helper()
	_, err := cases.ParseDetails(json.RawMessage(raw), now)
	if err == nil {
		t.Errorf("accepted, want refusal naming %q:\n%s", key, raw)
		return
	}
	if !errors.Is(err, cases.ErrInvalid) {
		t.Errorf("error does not wrap ErrInvalid: %v", err)
	}
	if !strings.Contains(err.Error(), key) {
		t.Errorf("error %q does not name %q", err, key)
	}
}

func refusesObj(t *testing.T, o obj, key string) {
	t.Helper()
	raw, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	refuses(t, string(raw), key)
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestParseDetails_FullObjectGivesTheValues_FR_CASE_01(t *testing.T) {
	d, err := parse(t, valid())
	if err != nil {
		t.Fatal(err)
	}
	if !d.RegisteredOn.Equal(day(2026, 12, 10)) || d.Unit != "Cyber Crime Unit" || d.Offence != "Cheating by personation" ||
		d.ExamRequired != "Extract chats and call records" || d.PoliceStation != "Central PS" || d.Court != "CJM Court, Lucknow" {
		t.Errorf("details = %+v", d)
	}
	if d.FIR == nil || d.FIR.No != "123/2026" || !d.FIR.Date.Equal(day(2026, 12, 1)) {
		t.Errorf("FIR = %+v", d.FIR)
	}
	if d.GD != nil || d.Order != nil {
		t.Errorf("GD = %+v, Order = %+v, want nil for omitted keys", d.GD, d.Order)
	}
	if len(d.Sections) != 2 || d.Sections[0] != "BNS 318" || d.Sections[1] != "BNS 319" {
		t.Errorf("Sections = %v", d.Sections)
	}
	if d.PendingBefore20240701 {
		t.Error("PendingBefore20240701 = true, want false")
	}
	if d.DueDate == nil || !d.DueDate.Equal(day(2026, 12, 30)) || d.DueReason != "Court hearing" {
		t.Errorf("due = %v %q", d.DueDate, d.DueReason)
	}
	if d.PriorityRequested != "urgent" || d.PriorityReason != "Suspect is in custody" {
		t.Errorf("priority = %q %q", d.PriorityRequested, d.PriorityReason)
	}
}

func TestParseDetails_PendingTrueIsKept_FR_CRT_02(t *testing.T) {
	d, err := parse(t, with("pending_before_2024_07_01", true))
	if err != nil {
		t.Fatal(err)
	}
	if !d.PendingBefore20240701 {
		t.Error("PendingBefore20240701 = false, want true")
	}
}

func TestParseDetails_PendingNeverInferredFromFIRDate_FR_CRT_02(t *testing.T) {
	// An old FIR with the flag false stays false; a new FIR with the flag true stays true.
	o := with("fir", obj{"no": "9/2023", "date": "2023-01-01"})
	o["registered_on"] = "2026-12-10"
	d, err := parse(t, o)
	if err != nil {
		t.Fatal(err)
	}
	if d.PendingBefore20240701 {
		t.Error("flag was inferred from the FIR date")
	}
}

func TestParseDetails_EveryRequiredKeyMissingIsRefusedByName_FR_CASE_01(t *testing.T) {
	for _, k := range []string{"registered_on", "unit", "offence", "exam_required", "police_station", "sections", "court",
		"pending_before_2024_07_01", "priority_requested", "priority_reason"} {
		refusesObj(t, without(k), k)
	}
}

func TestParseDetails_NullIsRefusedForEveryKey_FR_CASE_01(t *testing.T) {
	for k := range valid() {
		refusesObj(t, with(k, nil), k)
	}
	for _, k := range []string{"gd", "order"} { // optional keys that valid() omits
		refusesObj(t, with(k, nil), k)
	}
}

func TestParseDetails_WrongTypesAreRefused_FR_CASE_01(t *testing.T) {
	for _, k := range []string{"registered_on", "unit", "offence", "exam_required", "police_station", "court", "priority_requested", "priority_reason", "due_reason"} {
		refusesObj(t, with(k, 5), k)
	}
	refusesObj(t, with("sections", "BNS 318"), "sections")
	refusesObj(t, with("sections", []any{"BNS 318", 7}), "sections")
	refusesObj(t, with("fir", "123/2026"), "fir")
	refusesObj(t, with("due_date", 20261230), "due_date")
}

func TestParseDetails_NotAnObjectIsRefused_FR_CASE_01(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `"x"`, `5`, ``, `{`, `{} {}`, `{}x`} {
		_, err := cases.ParseDetails(json.RawMessage(raw), now)
		if !errors.Is(err, cases.ErrInvalid) {
			t.Errorf("%q: err = %v, want ErrInvalid", raw, err)
		}
	}
}

func TestParseDetails_UnknownKeyIsRefused_FR_CASE_01(t *testing.T) {
	refusesObj(t, with("extra", "x"), "extra")
	refusesObj(t, with("priority_approved", "urgent"), "priority_approved") // set only by the Lab Manager's decision block
	refusesObj(t, with("status", "registered"), "status")
	refusesObj(t, with("io", "u-1"), "io") // the officer comes from the block's actor, not the form
}

func TestParseDetails_FoldedKeysAreRefused_FR_CASE_01(t *testing.T) {
	// Go's struct decoding would fold these onto the real keys (M1 audit).
	for _, bad := range []string{"Unit", "UNIT", "ſections", "Sections", "police_ſtation", "Fir"} {
		o := valid()
		var real string
		switch strings.ToLower(strings.ReplaceAll(bad, "ſ", "s")) {
		case "unit":
			real = "unit"
		case "sections":
			real = "sections"
		case "police_station":
			real = "police_station"
		case "fir":
			real = "fir"
		}
		v := o[real]
		delete(o, real)
		o[bad] = v
		refusesObj(t, o, bad) // refused as an unknown key, not read as the real one
	}
	// Folded key added next to the real one.
	refusesObj(t, with("Court", "x"), "Court")
	// Inside a pair.
	refusesObj(t, with("fir", obj{"No": "1/2026", "date": "2026-12-01"}), "No")
	refusesObj(t, with("fir", obj{"no": "1/2026", "Date": "2026-12-01"}), "Date")
}

func TestParseDetails_DuplicateKeyIsRefused_FR_CASE_01(t *testing.T) {
	raw, _ := json.Marshal(valid())
	dup := strings.Replace(string(raw), `"unit":`, `"unit":"Other Unit","unit":`, 1)
	if dup == string(raw) {
		t.Fatal("test setup: no change")
	}
	refuses(t, dup, "unit")
	dupPair := strings.Replace(string(raw), `"no":"123/2026"`, `"no":"1/1","no":"123/2026"`, 1)
	refuses(t, dupPair, "no")
}

func TestParseDetails_AtLeastOneLegalNumber_FR_CASE_04(t *testing.T) {
	o := valid()
	drop(o, "fir", "gd", "order")
	refusesObj(t, o, "fir")
	for _, k := range []string{"fir", "gd", "order"} {
		o := valid()
		drop(o, "fir", "gd", "order")
		o[k] = obj{"no": "77/2026", "date": "2026-12-02"}
		d, err := parse(t, o)
		if err != nil {
			t.Errorf("only %s given: %v", k, err)
			continue
		}
		got := map[string]*cases.Ref{"fir": d.FIR, "gd": d.GD, "order": d.Order}
		for name, r := range got {
			if (name == k) != (r != nil) {
				t.Errorf("only %s given: %s = %+v", k, name, r)
			}
		}
	}
	// All three together.
	o = valid()
	o["gd"] = obj{"no": "5", "date": "2026-12-03"}
	o["order"] = obj{"no": "6", "date": "2026-12-04"}
	d, err := parse(t, o)
	if err != nil || d.FIR == nil || d.GD == nil || d.Order == nil {
		t.Errorf("all three: %+v, %v", d, err)
	}
}

func TestParseDetails_HalfLegalPairIsRefused_FR_CASE_04(t *testing.T) {
	for _, k := range []string{"fir", "gd", "order"} {
		refusesObj(t, with(k, obj{"no": "1/2026"}), k)
		refusesObj(t, with(k, obj{"date": "2026-12-01"}), k)
		refusesObj(t, with(k, obj{}), k)
		refusesObj(t, with(k, obj{"no": nil, "date": "2026-12-01"}), k)
		refusesObj(t, with(k, obj{"no": "1/2026", "date": nil}), k)
		refusesObj(t, with(k, obj{"no": "  ", "date": "2026-12-01"}), k)
		refusesObj(t, with(k, obj{"no": "", "date": "2026-12-01"}), k)
		refusesObj(t, with(k, obj{"no": "1/2026", "date": "2026-12-01", "extra": 1}), k)
	}
}

func TestParseDetails_LegalDateAfterRegistrationIsRefused_FR_CASE_04(t *testing.T) {
	for _, k := range []string{"fir", "gd", "order"} {
		refusesObj(t, with(k, obj{"no": "1/2026", "date": "2026-12-11"}), k) // registered_on is 2026-12-10
		if _, err := parse(t, with(k, obj{"no": "1/2026", "date": "2026-12-10"})); err != nil {
			t.Errorf("%s dated the same day as registration: %v", k, err)
		}
	}
}

func TestParseDetails_BadDatesAreRefused_FR_CASE_01(t *testing.T) {
	bad := []string{"", "2026-02-30", "2026-13-01", "2026-1-5", "10-12-2026", "2026/12/10", "2026-12-10T00:00:00Z", "2026-12-10 ", " 2026-12-10", "20261210", "today"}
	for _, s := range bad {
		refusesObj(t, with("registered_on", s), "registered_on")
		refusesObj(t, with("fir", obj{"no": "1", "date": s}), "fir")
		refusesObj(t, with("due_date", s), "due_date")
	}
}

func TestParseDetails_RegisteredOnNotAfterTodayInIST_FR_CASE_01(t *testing.T) {
	// now is 2026-12-15 20:00 UTC, which is already 2026-12-16 in IST.
	if _, err := parse(t, with("registered_on", "2026-12-16")); err != nil {
		t.Errorf("registered_on = today in IST: %v", err)
	}
	refusesObj(t, with("registered_on", "2026-12-17"), "registered_on")
	refusesObj(t, with("registered_on", "2099-01-01"), "registered_on")
}

func TestParseDetails_RegisteredOnUsesISTDateNotUTC_FR_CASE_01(t *testing.T) {
	// 2026-12-15 18:00 UTC = 2026-12-15 23:30 IST; the 16th is still tomorrow.
	early := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	raw, _ := json.Marshal(with("registered_on", "2026-12-16"))
	if _, err := cases.ParseDetails(raw, early); !errors.Is(err, cases.ErrInvalid) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}
	raw, _ = json.Marshal(with("registered_on", "2026-12-15"))
	if _, err := cases.ParseDetails(raw, early); err != nil {
		t.Errorf("today in IST refused: %v", err)
	}
}

func TestParseDetails_SectionsRules_FR_CASE_01(t *testing.T) {
	refusesObj(t, with("sections", []any{}), "sections")
	refusesObj(t, with("sections", []any{"BNS 318", "BNS 318"}), "sections")
	refusesObj(t, with("sections", []any{"BNS 318", ""}), "sections")
	refusesObj(t, with("sections", []any{"BNS 318", "   "}), "sections")
	refusesObj(t, with("sections", []any{"BNS 318", nil}), "sections")
	d, err := parse(t, with("sections", []any{"BNS 318"}))
	if err != nil || len(d.Sections) != 1 {
		t.Errorf("one section: %v %v", d.Sections, err)
	}
	// Different text is not a duplicate.
	if _, err := parse(t, with("sections", []any{"BNS 318", "BNS 318(4)"})); err != nil {
		t.Errorf("distinct sections refused: %v", err)
	}
}

func TestParseDetails_TextRules_FR_CASE_01(t *testing.T) {
	for _, k := range []string{"unit", "offence", "exam_required", "police_station", "court", "priority_reason"} {
		for _, s := range []string{"", "   ", "\t \n", "a\nb", "a\tb", "a\x00b", "a\x7fb", "a\u0085b", "a\rb", strings.Repeat("x", 501)} {
			refusesObj(t, with(k, s), k)
		}
		if _, err := parse(t, with(k, strings.Repeat("x", 500))); err != nil {
			t.Errorf("%s of 500 chars: %v", k, err)
		}
		// Max is in characters, not bytes.
		if _, err := parse(t, with(k, strings.Repeat("\u0928", 500))); err != nil {
			t.Errorf("%s of 500 Devanagari chars: %v", k, err)
		}
		refusesObj(t, with(k, strings.Repeat("\u0928", 501)), k)
	}
	refusesObj(t, with("sections", []any{"BNS\n318"}), "sections")
	refusesObj(t, with("sections", []any{strings.Repeat("x", 501)}), "sections")
	refusesObj(t, with("fir", obj{"no": "1\n2", "date": "2026-12-01"}), "fir")
	refusesObj(t, with("fir", obj{"no": strings.Repeat("x", 501), "date": "2026-12-01"}), "fir")
	refusesObj(t, with("due_reason", "a\x00b"), "due_reason")
	refusesObj(t, with("due_reason", strings.Repeat("x", 501)), "due_reason")
}

func TestParseDetails_InvalidUTF8IsRefused_FR_CASE_01(t *testing.T) {
	// encoding/json would silently turn the bad byte into U+FFFD.
	raw, _ := json.Marshal(valid())
	bad := strings.Replace(string(raw), "Central PS", "Central \xffPS", 1)
	refuses(t, bad, "police_station")
}

func TestParseDetails_UnicodeTextIsKept_FR_CASE_01(t *testing.T) {
	d, err := parse(t, with("court", "\u0932\u0916\u0928\u090a \u0928\u094d\u092f\u093e\u092f\u093e\u0932\u092f"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Court != "\u0932\u0916\u0928\u090a \u0928\u094d\u092f\u093e\u092f\u093e\u0932\u092f" {
		t.Errorf("Court = %q", d.Court)
	}
}

func TestParseDetails_PendingMustBeJSONBool_FR_CRT_02(t *testing.T) {
	for _, v := range []any{"true", "false", 1, 0, "", obj{}, []any{}} {
		refusesObj(t, with("pending_before_2024_07_01", v), "pending_before_2024_07_01")
	}
}

func TestParseDetails_DueDateAndReasonTogether_FR_CASE_05(t *testing.T) {
	o := valid()
	drop(o, "due_date", "due_reason")
	d, err := parse(t, o)
	if err != nil {
		t.Fatalf("no due date: %v", err)
	}
	if d.DueDate != nil || d.DueReason != "" {
		t.Errorf("due = %v %q, want none", d.DueDate, d.DueReason)
	}
	o = valid()
	drop(o, "due_reason")
	refusesObj(t, o, "due_reason")
	o = valid()
	drop(o, "due_date")
	refusesObj(t, o, "due_date")
	refusesObj(t, with("due_date", nil), "due_date")
	refusesObj(t, with("due_reason", nil), "due_reason")
	refusesObj(t, with("due_reason", ""), "due_reason")
	refusesObj(t, with("due_reason", "   "), "due_reason")
}

func TestParseDetails_PriorityValues_FR_WF_03(t *testing.T) {
	for _, p := range []string{"critical", "urgent", "routine"} {
		d, err := parse(t, with("priority_requested", p))
		if err != nil || d.PriorityRequested != p {
			t.Errorf("%s: %q, %v", p, d.PriorityRequested, err)
		}
	}
	for _, p := range []string{"", "Critical", "URGENT", "high", "normal", "routine ", " routine", "crítical"} {
		refusesObj(t, with("priority_requested", p), "priority_requested")
	}
	refusesObj(t, with("priority_reason", ""), "priority_reason")
}
