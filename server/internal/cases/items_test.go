package cases_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// Photograph fingerprints: SHA-256("abc") and SHA-256("abcdbcde...") from FIPS 180-2 (see documents_test.go).
// Luhn-valid IMEI 490154203237518: the worked example of the Luhn check in the IMEI specification
// (3GPP TS 23.003 section 6.2.1 uses the same check digit rule); 490154203237519 differs in one digit.
const (
	validIMEI = "490154203237518"
	badIMEI   = "490154203237519"
)

func cond() obj {
	return obj{"power": "off", "isolation": "shielded_bag", "battery": 40,
		"sim_present": true, "card_present": false, "photographs": []any{ph(abcHex)}}
}

func itemObj(mark, typ string) obj {
	return obj{
		"mark": mark, "type": typ, "seal_no": "S-1001",
		"seized_at": "2026-12-10T09:30:00+05:30", "seized_place": "Residence", "seized_by": "SI R. Kumar",
		"make": "Acme", "model": "X1", "serial_no": "SN-1",
		"type_fields": obj{}, "condition_seized": cond(), "lock_held": false,
	}
}

func itemsRaw(t *testing.T, items ...obj) json.RawMessage {
	t.Helper()
	l := make([]any, len(items))
	for i, it := range items {
		l[i] = it
	}
	return rawJSON(t, l)
}

func parseOne(t *testing.T, it obj) (cases.Item, error) {
	t.Helper()
	got, err := cases.ParseItems(itemsRaw(t, it), now)
	if err != nil {
		return cases.Item{}, err
	}
	if len(got) != 1 {
		t.Fatalf("got %d items, want 1", len(got))
	}
	return got[0], nil
}

func refusesItems(t *testing.T, raw json.RawMessage, names ...string) {
	t.Helper()
	_, err := cases.ParseItems(raw, now)
	if err == nil {
		t.Errorf("accepted, want refusal naming %v:\n%s", names, raw)
		return
	}
	if !errors.Is(err, cases.ErrInvalid) {
		t.Errorf("error does not wrap ErrInvalid: %v", err)
	}
	for _, n := range names {
		if !strings.Contains(err.Error(), n) {
			t.Errorf("error %q does not name %q", err, n)
		}
	}
}

func refusesItem(t *testing.T, it obj, key string) {
	t.Helper()
	refusesItems(t, itemsRaw(t, it), "items[0]", key)
}

func itemWith(k string, v any) obj { it := itemObj("M-1", "mobile"); it[k] = v; return it }

func TestParseItems_AllEightTypesAccepted_FR_ITEM_01(t *testing.T) {
	for _, typ := range []string{"mobile", "computer", "storage_media", "cctv", "drone", "sim", "digital_files", "online_account"} {
		it, err := parseOne(t, itemWith("type", typ))
		if err != nil {
			t.Errorf("%s: %v", typ, err)
			continue
		}
		if it.Type != typ {
			t.Errorf("type = %q, want %q", it.Type, typ)
		}
	}
}

func TestParseItems_UnknownTypeRefused_FR_ITEM_01(t *testing.T) {
	for _, v := range []any{"phone", "Mobile", "", nil, 3} {
		refusesItem(t, itemWith("type", v), "type")
	}
}

func TestParseItems_FullItemGivesTheValues_FR_ITEM_02(t *testing.T) {
	o := itemObj("A-1/x._y", "mobile")
	o["colour"], o["uin"], o["uid"], o["cloud_id"] = "Black", "UIN9", "UID9", "cloud@x"
	o["imei"], o["mac"] = validIMEI, "AA:BB:CC:00:11:22"
	o["type_fields"] = obj{"os": "Android", "storage_gb": "128"}
	o["lock_held"] = true
	it, err := parseOne(t, o)
	if err != nil {
		t.Fatal(err)
	}
	wantAt := time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC)
	if it.Mark != "A-1/x._y" || it.SealNo != "S-1001" || !it.SeizedAt.Equal(wantAt) || it.SeizedAt.Location() != time.UTC ||
		it.SeizedPlace != "Residence" || it.SeizedBy != "SI R. Kumar" {
		t.Errorf("item = %+v", it)
	}
	if it.Make != "Acme" || it.Model != "X1" || it.Colour != "Black" || it.SerialNo != "SN-1" || it.IMEI != validIMEI ||
		it.UIN != "UIN9" || it.UID != "UID9" || it.CloudID != "cloud@x" || !it.LockHeld {
		t.Errorf("device fields = %+v", it)
	}
	if it.MAC != "aa:bb:cc:00:11:22" {
		t.Errorf("mac = %q, want lower case", it.MAC)
	}
	if len(it.TypeFields) != 2 || it.TypeFields["os"] != "Android" || it.TypeFields["storage_gb"] != "128" {
		t.Errorf("type_fields = %v", it.TypeFields)
	}
}

func TestParseItems_OmittedOptionalFieldsGiveEmptyText_FR_ITEM_04(t *testing.T) {
	it, err := parseOne(t, itemObj("M-1", "mobile"))
	if err != nil {
		t.Fatal(err)
	}
	if it.Colour != "" || it.IMEI != "" || it.UIN != "" || it.UID != "" || it.MAC != "" || it.CloudID != "" {
		t.Errorf("omitted fields not empty: %+v", it)
	}
}

func TestParseItems_ExactKeysOnly_FR_ITEM_02(t *testing.T) {
	for _, k := range []string{"mark", "type", "seal_no", "seized_at", "seized_place", "seized_by", "type_fields", "condition_seized", "lock_held"} {
		it := itemObj("M-1", "mobile")
		delete(it, k)
		refusesItem(t, it, k)
	}
	refusesItem(t, itemWith("photos", "x"), "photos")
	refusesItem(t, itemWith("Mark", "M-2"), "Mark")
	refusesItems(t, json.RawMessage(`[{"mark":"M-1","mark":"M-2"}]`), "mark")
	refusesItems(t, json.RawMessage(`[5]`), "items[0]")
	for _, raw := range []string{`{}`, `null`, `"x"`, ``, `[`, `[] []`} {
		refusesItems(t, json.RawMessage(raw), "items")
	}
}

func TestParseItems_AtLeastOneItem_FR_ITEM_01(t *testing.T) {
	refusesItems(t, json.RawMessage(`[]`), "items")
}

func TestParseItems_NotUTF8Refused_FR_ITEM_02(t *testing.T) {
	raw := `[` + strings.Replace(string(rawJSON(t, itemObj("M-1", "mobile"))), "Residence", "\xff", 1) + `]`
	refusesItems(t, json.RawMessage(raw), "items")
}

func TestParseItems_MarkRules_FR_ITEM_02(t *testing.T) {
	for _, m := range []any{"", strings.Repeat("a", 33), "has space", "a;b", "é", "a\n", nil, 5} {
		refusesItem(t, itemWith("mark", m), "mark")
	}
	if _, err := parseOne(t, itemWith("mark", strings.Repeat("a", 32))); err != nil {
		t.Errorf("32 chars: %v", err)
	}
	if _, err := parseOne(t, itemWith("mark", "Az09/._-")); err != nil {
		t.Errorf("allowed punctuation: %v", err)
	}
}

func TestParseItems_MarkUniqueExactAndIgnoringCase_FR_ITEM_02(t *testing.T) {
	refusesItems(t, itemsRaw(t, itemObj("M-1", "mobile"), itemObj("M-1", "computer")), "items[1]", "mark")
	refusesItems(t, itemsRaw(t, itemObj("A1", "mobile"), itemObj("a1", "computer")), "items[1]", "mark")
	got, err := cases.ParseItems(itemsRaw(t, itemObj("A1", "mobile"), itemObj("A2", "sim")), now)
	if err != nil || len(got) != 2 || got[0].Mark != "A1" || got[1].Mark != "A2" {
		t.Errorf("got %v, %v; want two items in order", got, err)
	}
}

func TestParseItems_TextFieldsRules_FR_ITEM_02(t *testing.T) {
	for _, k := range []string{"seal_no", "seized_place", "seized_by"} {
		for _, v := range []any{"", "  ", strings.Repeat("a", 501), "tab\t", nil, 4} {
			refusesItem(t, itemWith(k, v), k)
		}
	}
}

func TestParseItems_SeizedAtRules_FR_ITEM_02(t *testing.T) {
	for _, v := range []any{"2026-12-10", "2026-12-10T09:30:00", "2026-12-10 09:30:00+05:30", "yesterday", "", nil, 5,
		"2026-12-16T01:30:01+05:30"} { // one second after now (20:00:00 UTC)
		refusesItem(t, itemWith("seized_at", v), "seized_at")
	}
	if it, err := parseOne(t, itemWith("seized_at", "2026-12-16T01:30:00+05:30")); err != nil || !it.SeizedAt.Equal(now) {
		t.Errorf("seized exactly at now: %v, %v", it.SeizedAt, err)
	}
	if it, err := parseOne(t, itemWith("seized_at", "2026-12-10T04:00:00Z")); err != nil || it.SeizedAt.Location() != time.UTC {
		t.Errorf("Z offset: %v, %v", it.SeizedAt, err)
	}
}

func TestParseItems_NullIsRefusedForOptionalFields_D_14(t *testing.T) {
	for _, k := range []string{"make", "model", "colour", "serial_no", "imei", "uin", "uid", "mac", "cloud_id"} {
		for _, typ := range []string{"mobile", "digital_files"} {
			it := itemObj("M-1", typ)
			it[k] = nil
			refusesItem(t, it, k)
		}
	}
}

func TestParseItems_OptionalKeysMayBeOmitted_D_14(t *testing.T) {
	for _, k := range []string{"colour", "serial_no", "imei", "uin", "uid", "mac", "cloud_id"} {
		it := itemObj("M-1", "mobile")
		delete(it, k)
		if _, err := parseOne(t, it); err != nil {
			t.Errorf("%s omitted: %v", k, err)
		}
	}
}

func TestParseItems_DeviceFieldsOmittedOrText_FR_ITEM_04(t *testing.T) {
	for _, k := range []string{"make", "model", "colour", "serial_no", "uin", "uid", "cloud_id"} {
		for _, v := range []any{5, true, "  ", strings.Repeat("a", 501), "x\ny"} {
			refusesItem(t, itemWith(k, v), k)
		}
	}
	// make and model are optional for sim, digital_files, online_account.
	for _, typ := range []string{"sim", "digital_files", "online_account"} {
		o := itemObj("M-1", typ)
		delete(o, "make")
		delete(o, "model")
		if _, err := parseOne(t, o); err != nil {
			t.Errorf("%s without make and model: %v", typ, err)
		}
	}
}

func TestParseItems_MakeAndModelRequiredForDevices_FR_ITEM_04(t *testing.T) {
	for _, typ := range []string{"mobile", "computer", "storage_media", "cctv", "drone"} {
		for _, k := range []string{"make", "model"} {
			o := itemObj("M-1", typ)
			delete(o, k)
			refusesItem(t, o, k)
		}
	}
}

func TestParseItems_IMEIRules_FR_ITEM_04(t *testing.T) {
	if it, err := parseOne(t, itemWith("imei", validIMEI)); err != nil || it.IMEI != validIMEI {
		t.Errorf("valid IMEI: %q, %v", it.IMEI, err)
	}
	for _, v := range []any{badIMEI, "49015420323751", "4901542032375180", "49015420323751a", " 490154203237518", "", 490154203237518} {
		refusesItem(t, itemWith("imei", v), "imei")
	}
}

func TestParseItems_MACRules_FR_ITEM_04(t *testing.T) {
	for _, v := range []any{"aabbcc001122", "aa-bb-cc-00-11-22", "aa:bb:cc:00:11", "aa:bb:cc:00:11:22:33", "gg:bb:cc:00:11:22", "a:b:c:0:1:2", "", 5} {
		refusesItem(t, itemWith("mac", v), "mac")
	}
	if it, err := parseOne(t, itemWith("mac", "aA:bB:cC:0d:1E:2f")); err != nil || it.MAC != "aa:bb:cc:0d:1e:2f" {
		t.Errorf("mac = %q, %v", it.MAC, err)
	}
}

func TestParseItems_TypeFieldsRules_FR_ITEM_02(t *testing.T) {
	refusesItem(t, itemWith("type_fields", nil), "type_fields")
	refusesItem(t, itemWith("type_fields", []any{}), "type_fields")
	refusesItem(t, itemWith("type_fields", "x"), "type_fields")
	refusesItem(t, itemWith("type_fields", obj{"os": 5}), "os")
	refusesItem(t, itemWith("type_fields", obj{"os": nil}), "os")
	refusesItem(t, itemWith("type_fields", obj{"os": ""}), "os")
	for _, k := range []string{"OS", "1os", "_os", "o-s", "o s", "", strings.Repeat("a", 41)} {
		refusesItem(t, itemWith("type_fields", obj{k: "v"}), "type_fields")
	}
	refusesItems(t, json.RawMessage("["+strings.Replace(string(rawJSON(t, itemObj("M-1", "mobile"))), `"type_fields":{}`, `"type_fields":{"os":"a","os":"b"}`, 1)+"]"), "os")

	ok := obj{strings.Repeat("a", 40): "v"}
	if _, err := parseOne(t, itemWith("type_fields", ok)); err != nil {
		t.Errorf("40-char key: %v", err)
	}
	twenty, twentyOne := obj{}, obj{}
	for i := 0; i < 21; i++ {
		if i < 20 {
			twenty[fmt.Sprintf("k%d", i)] = "v"
		}
		twentyOne[fmt.Sprintf("k%d", i)] = "v"
	}
	if _, err := parseOne(t, itemWith("type_fields", twenty)); err != nil {
		t.Errorf("20 entries: %v", err)
	}
	refusesItem(t, itemWith("type_fields", twentyOne), "type_fields")
}

func TestParseItems_LockHeldIsABoolean_FR_ITEM_05(t *testing.T) {
	for _, v := range []any{"true", "yes", 1, 0, nil, "1234"} {
		refusesItem(t, itemWith("lock_held", v), "lock_held")
	}
	if it, err := parseOne(t, itemWith("lock_held", true)); err != nil || !it.LockHeld {
		t.Errorf("true: %v, %v", it.LockHeld, err)
	}
}

func TestParseItems_PINLikeKeysRefused_FR_ITEM_05(t *testing.T) {
	for _, k := range []string{"pin", "password", "pattern", "lock_pin"} {
		refusesItem(t, itemWith("type_fields", obj{k: "1234"}), k)
		it := itemObj("M-1", "mobile")
		it[k] = "1234"
		refusesItem(t, it, k)
		c := cond()
		c[k] = "1234"
		refusesItem(t, itemWith("condition_seized", c), k)
	}
}

func TestParseCondition_ValidGivesTheValues_FR_ITEM_06(t *testing.T) {
	c := cond()
	c["damage"], c["battery"] = "Cracked screen", 100
	got, err := cases.ParseCondition(rawJSON(t, c))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := hex.DecodeString(abcHex)
	if got.Power != "off" || got.Isolation != "shielded_bag" || got.Battery == nil || *got.Battery != 100 ||
		got.Damage != "Cracked screen" || got.SIMPresent == nil || !*got.SIMPresent || got.CardPresent == nil || *got.CardPresent ||
		len(got.Photographs) != 1 || hex.EncodeToString(got.Photographs[0][:]) != hex.EncodeToString(want) {
		t.Errorf("condition = %+v", got)
	}
}

func TestParseCondition_OmittedKeysGiveNilAndEmpty_FR_ITEM_06(t *testing.T) {
	c := cond()
	delete(c, "battery")
	delete(c, "sim_present")
	delete(c, "card_present")
	delete(c, "damage")
	got, err := cases.ParseCondition(rawJSON(t, c))
	if err != nil {
		t.Fatal(err)
	}
	if got.Battery != nil || got.SIMPresent != nil || got.CardPresent != nil || got.Damage != "" {
		t.Errorf("condition = %+v", got)
	}
}

func TestParseCondition_NullIsRefusedForOptionalKeys_D_14(t *testing.T) {
	for _, k := range []string{"battery", "damage", "sim_present", "card_present"} {
		c := cond()
		c[k] = nil
		refusesCond(t, c, k)
	}
}

func TestParseCondition_EnumsChecked_FR_ITEM_06(t *testing.T) {
	for _, p := range []string{"on", "off", "not_applicable"} {
		c := cond()
		c["power"] = p
		if _, err := cases.ParseCondition(rawJSON(t, c)); err != nil {
			t.Errorf("power %s: %v", p, err)
		}
	}
	for _, i := range []string{"flight_mode", "shielded_bag", "none", "not_applicable"} {
		c := cond()
		c["isolation"] = i
		if _, err := cases.ParseCondition(rawJSON(t, c)); err != nil {
			t.Errorf("isolation %s: %v", i, err)
		}
	}
	for _, k := range []string{"power", "isolation"} {
		for _, v := range []any{"ON", "", "standby", nil, 1} {
			c := cond()
			c[k] = v
			refusesCond(t, c, k)
		}
	}
}

func refusesCond(t *testing.T, c obj, key string) {
	t.Helper()
	_, err := cases.ParseCondition(rawJSON(t, c))
	if err == nil {
		t.Errorf("accepted, want refusal naming %q: %v", key, c)
		return
	}
	if !errors.Is(err, cases.ErrInvalid) || !strings.Contains(err.Error(), key) {
		t.Errorf("error %v does not wrap ErrInvalid and name %q", err, key)
	}
}

func TestParseCondition_BatteryIntegerZeroToHundred_FR_ITEM_06(t *testing.T) {
	for _, v := range []int{0, 1, 100} {
		c := cond()
		c["battery"] = v
		if got, err := cases.ParseCondition(rawJSON(t, c)); err != nil || got.Battery == nil || *got.Battery != v {
			t.Errorf("battery %d: %v", v, err)
		}
	}
	for _, v := range []any{-1, 101, 50.5, "50", true, []any{}} {
		c := cond()
		c["battery"] = v
		refusesCond(t, c, "battery")
	}
	_, err := cases.ParseCondition(json.RawMessage(`{"power":"on","isolation":"none","battery":50.5,"photographs":[{"alg":"SHA-256","sha256":"` + abcHex + `"}]}`))
	if err == nil {
		t.Error("50.5 accepted")
	}
}

func TestParseCondition_DamageOmittedOrText_FR_ITEM_06(t *testing.T) {
	for _, v := range []any{"", "  ", 5, true, strings.Repeat("a", 501)} {
		c := cond()
		c["damage"] = v
		refusesCond(t, c, "damage")
	}
}

func TestParseCondition_PresenceFlagsOmittedOrBool_FR_ITEM_06(t *testing.T) {
	for _, k := range []string{"sim_present", "card_present"} {
		for _, v := range []any{"true", 1, "yes"} {
			c := cond()
			c[k] = v
			refusesCond(t, c, k)
		}
	}
}

func TestParseCondition_PhotographsRequired_FR_ITEM_06(t *testing.T) {
	for _, v := range []any{nil, []any{}, "x", abcHex} {
		c := cond()
		c["photographs"] = v
		refusesCond(t, c, "photographs")
	}
	bad := []any{ph(""), ph(strings.Repeat("a", 63)), ph(strings.Repeat("a", 65)), ph(strings.Repeat("g", 64)), ph(strings.ToUpper(abcHex)), 5, nil}
	for _, h := range bad {
		c := cond()
		c["photographs"] = []any{h}
		refusesCond(t, c, "photographs")
	}
	c := cond()
	c["photographs"] = []any{ph(abcHex), ph(abcHex)}
	refusesCond(t, c, "photographs")
	c["photographs"] = []any{ph(abcHex), ph(abcdbcHex)}
	got, err := cases.ParseCondition(rawJSON(t, c))
	if err != nil || len(got.Photographs) != 2 || hex.EncodeToString(got.Photographs[1][:]) != abcdbcHex {
		t.Errorf("two photographs: %v, %v", got.Photographs, err)
	}
}

func TestParseCondition_ExactKeys_FR_ITEM_06(t *testing.T) {
	for _, k := range []string{"power", "isolation", "photographs"} {
		c := cond()
		delete(c, k)
		refusesCond(t, c, k)
	}
	c := cond()
	c["extra"] = 1
	refusesCond(t, c, "extra")
	c = cond()
	c["Power"] = "on"
	refusesCond(t, c, "Power")
	if _, err := cases.ParseCondition(json.RawMessage(`{"power":"on","power":"off"}`)); err == nil || !errors.Is(err, cases.ErrInvalid) {
		t.Errorf("repeated key: %v", err)
	}
	for _, raw := range []string{`[]`, `null`, `"x"`, ``, `{} {}`} {
		if _, err := cases.ParseCondition(json.RawMessage(raw)); err == nil || !errors.Is(err, cases.ErrInvalid) {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

func TestParseItems_ConditionSeizedRequiredAndChecked_FR_ITEM_06(t *testing.T) {
	refusesItem(t, itemWith("condition_seized", nil), "condition_seized")
	c := cond()
	c["photographs"] = []any{}
	refusesItem(t, itemWith("condition_seized", c), "photographs")
	c = cond()
	c["power"] = "standby"
	refusesItem(t, itemWith("condition_seized", c), "power")
}

// N3 (M3 review): the PIN-like key guard also refuses passcode, passwd, pwd, code and unlock as
// underscore-separated words, and the whole keys lock_code, lockcode and passcode.
func TestParseItems_MorePINLikeKeysRefused_N3(t *testing.T) {
	for _, k := range []string{"passcode", "passwd", "pwd", "code", "unlock", "lock_code", "lockcode",
		"screen_unlock", "device_passcode", "my_pwd", "unlock_method", "sim_passwd"} {
		refusesItem(t, itemWith("type_fields", obj{k: "1234"}), k)
		it := itemObj("M-1", "mobile")
		it[k] = "1234"
		refusesItem(t, it, k)
		c := cond()
		c[k] = "1234"
		refusesItem(t, itemWith("condition_seized", c), k)
	}
}

// Control for N3: keys that only contain these letters inside a longer word stay accepted.
func TestParseItems_OrdinaryKeysStillAccepted_N3(t *testing.T) {
	for _, k := range []string{"barcode", "unlocked", "pinned", "operator", "colour_family"} {
		if _, err := parseOne(t, itemWith("type_fields", obj{k: "x"})); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
}
