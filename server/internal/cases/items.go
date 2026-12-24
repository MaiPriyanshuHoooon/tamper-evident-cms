package cases

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Condition is the state of an item when it was seized, received or re-sealed (FR-ITEM-06).
// Battery, SIMPresent and CardPresent are nil when not recorded; Damage is empty then.
type Condition struct {
	Power, Isolation        string
	Battery                 *int
	Damage                  string
	SIMPresent, CardPresent *bool
	Photographs             [][32]byte
}

// Item is one evidence item of a case (FR-ITEM-01, FR-ITEM-02). Device fields
// that were not given are empty. The lock PIN, password or pattern is never
// part of an item; only whether one is held (FR-ITEM-05).
type Item struct {
	Mark, Type, SealNo            string
	SeizedAt                      time.Time
	SeizedPlace, SeizedBy         string
	Make, Model, Colour, SerialNo string
	IMEI, UIN, UID, MAC, CloudID  string
	TypeFields                    map[string]string
	ConditionSeized               Condition
	LockHeld                      bool
}

var (
	itemKeys = []string{"mark", "type", "seal_no", "seized_at", "seized_place", "seized_by",
		"type_fields", "condition_seized", "lock_held"}
	itemOptional      = []string{"make", "model", "colour", "serial_no", "imei", "uin", "uid", "mac", "cloud_id"}
	conditionKeys     = []string{"power", "isolation", "photographs"}
	conditionOptional = []string{"battery", "damage", "sim_present", "card_present"}

	markPattern     = regexp.MustCompile(`^[A-Za-z0-9/._-]{1,32}$`)
	imeiPattern     = regexp.MustCompile(`^[0-9]{15}$`)
	macPattern      = regexp.MustCompile(`^[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5}$`)
	sealPattern     = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)
	fieldKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	intPattern      = regexp.MustCompile(`^-?[0-9]+$`)
)

const (
	maxTypeFields = 20
	maxItems      = 500 // in one case: more would make each action on the case hold up everyone
)

// ParseItems reads the items list of a case. Each element is matched exactly
// like the details object. A refusal names the element, as items[i].
func ParseItems(raw json.RawMessage, now time.Time) ([]Item, error) {
	if !utf8.Valid(raw) {
		return nil, invalid("items", "not valid UTF-8")
	}
	elems, err := ReadList(raw, "items")
	if err != nil {
		return nil, err
	}
	if len(elems) == 0 {
		return nil, invalid("items", "needs at least one item")
	}
	if len(elems) > maxItems {
		return nil, invalid("items", "has more than %d items", maxItems)
	}
	items := make([]Item, 0, len(elems))
	marks := map[string]bool{}
	for i, el := range elems {
		name := fmt.Sprintf("items[%d]", i)
		it, err := parseItem(el, name, now)
		if err != nil {
			return nil, inItem(el, wrapKey(err, name))
		}
		lower := strings.ToLower(it.Mark)
		if marks[lower] {
			err := invalid("mark", "%q is already used in this case (marks are compared ignoring case)", it.Mark)
			return nil, inItem(el, fmt.Errorf("%w (in %s)", err, name))
		}
		marks[lower] = true
		items = append(items, it)
	}
	return items, nil
}

func parseItem(raw json.RawMessage, name string, now time.Time) (Item, error) {
	var it Item
	m, err := ReadObject(raw, name, itemKeys, itemOptional)
	if err != nil {
		return it, err
	}
	// Text too: every later action names the item by its mark, so a mark it refuses would leave the item stuck.
	if it.Mark, err = Text(m["mark"], "mark"); err != nil {
		return it, err
	}
	if !markPattern.MatchString(it.Mark) {
		return it, invalid("mark", "must be 1 to 32 characters of letters, digits and / . _ -")
	}
	if it.Type, err = JSONString(m["type"], "type"); err != nil {
		return it, err
	}
	deviceType := false
	switch it.Type {
	case "mobile", "computer", "storage_media", "cctv", "drone":
		deviceType = true
	case "sim", "digital_files", "online_account":
	default:
		return it, invalid("type", "must be mobile, computer, storage_media, cctv, drone, sim, digital_files or online_account")
	}
	if it.SealNo, err = SealNumber(m["seal_no"], "seal_no"); err != nil {
		return it, err
	}
	for k, dst := range map[string]*string{"seized_place": &it.SeizedPlace, "seized_by": &it.SeizedBy} {
		if *dst, err = Text(m[k], k); err != nil {
			return it, err
		}
	}
	if it.SeizedAt, err = seizedAt(m["seized_at"], now); err != nil {
		return it, err
	}
	for k, dst := range map[string]*string{"make": &it.Make, "model": &it.Model, "colour": &it.Colour} {
		if *dst, err = optText(m[k], k); err != nil {
			return it, err
		}
	}
	for k, dst := range map[string]*string{"serial_no": &it.SerialNo, "uin": &it.UIN, "uid": &it.UID, "cloud_id": &it.CloudID} {
		if *dst, err = optText(m[k], k); err != nil {
			return it, err
		}
		if err := plain(*dst, k); err != nil {
			return it, err
		}
	}
	if deviceType {
		for k, v := range map[string]string{"make": it.Make, "model": it.Model} {
			if v == "" {
				return it, invalid(k, "is required for %s", it.Type)
			}
		}
	}
	if it.IMEI, err = imei(m["imei"]); err != nil {
		return it, err
	}
	if it.MAC, err = mac(m["mac"]); err != nil {
		return it, err
	}
	if it.TypeFields, err = typeFields(m["type_fields"]); err != nil {
		return it, err
	}
	if it.ConditionSeized, err = ParseCondition(m["condition_seized"]); err != nil {
		return it, wrapKey(err, "condition_seized")
	}
	if it.LockHeld, err = Boolean(m["lock_held"], "lock_held"); err != nil {
		return it, err
	}
	return it, nil
}

// plain refuses a number or identifier with a character outside ASCII, so that two cannot look alike and differ.
func plain(s, key string) error {
	if strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) {
		return invalid(key, "may have only plain letters, digits and signs")
	}
	return nil
}

// SealNumber reads a seal number: text of ASCII letters, digits and - / . _ only, so that two numbers that look
// alike cannot differ by a space or a look-alike character. Registration and re-sealing both use it.
func SealNumber(raw json.RawMessage, key string) (string, error) {
	s, err := Text(raw, key)
	if err == nil && !sealPattern.MatchString(s) {
		err = invalid(key, "may have only letters, digits and - / . _")
	}
	return s, err
}

// ParseCondition reads a condition object. Keys are matched exactly.
func ParseCondition(raw json.RawMessage) (Condition, error) {
	var c Condition
	if !utf8.Valid(raw) {
		return c, invalid("condition", "not valid UTF-8")
	}
	m, err := ReadObject(raw, "condition", conditionKeys, conditionOptional)
	if err != nil {
		return c, err
	}
	if c.Power, err = JSONString(m["power"], "power"); err != nil {
		return c, err
	}
	switch c.Power {
	case "on", "off", "not_applicable":
	default:
		return c, invalid("power", "must be on, off or not_applicable")
	}
	if c.Isolation, err = JSONString(m["isolation"], "isolation"); err != nil {
		return c, err
	}
	switch c.Isolation {
	case "flight_mode", "shielded_bag", "none", "not_applicable":
	default:
		return c, invalid("isolation", "must be flight_mode, shielded_bag, none or not_applicable")
	}
	if c.Battery, err = battery(m["battery"]); err != nil {
		return c, err
	}
	if c.Damage, err = optText(m["damage"], "damage"); err != nil {
		return c, err
	}
	if c.SIMPresent, err = optBool(m["sim_present"], "sim_present"); err != nil {
		return c, err
	}
	if c.CardPresent, err = optBool(m["card_present"], "card_present"); err != nil {
		return c, err
	}
	if c.Photographs, err = photographs(m["photographs"]); err != nil {
		return c, err
	}
	return c, nil
}

// optText reads an absent key as empty text, or text as text.
func optText(raw json.RawMessage, key string) (string, error) {
	if raw == nil {
		return "", nil
	}
	return Text(raw, key)
}

// optBool reads an absent key as nil, or true or false.
func optBool(raw json.RawMessage, key string) (*bool, error) {
	if raw == nil {
		return nil, nil
	}
	b, err := Boolean(raw, key)
	if err != nil {
		return nil, invalid(key, "must be true or false")
	}
	return &b, nil
}

// seizedAt reads an RFC 3339 time with an explicit offset, as UTC, not after now.
func seizedAt(raw json.RawMessage, now time.Time) (time.Time, error) {
	s, err := Text(raw, "seized_at")
	if err != nil {
		return time.Time{}, err
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, invalid("seized_at", "must be a date and time with its offset, such as 2026-12-10T09:30:00+05:30")
	}
	if t.After(now) {
		return time.Time{}, invalid("seized_at", "is in the future")
	}
	return t.UTC(), nil
}

// imei reads an absent key, or 15 digits whose last digit passes the Luhn check.
func imei(raw json.RawMessage) (string, error) {
	if raw == nil {
		return "", nil
	}
	s, err := JSONString(raw, "imei")
	if err != nil {
		return "", err
	}
	if !imeiPattern.MatchString(s) || !luhnValid(s) {
		return "", invalid("imei", "must be 15 digits with a correct check digit")
	}
	return s, nil
}

// luhnValid applies the Luhn check to a string of digits.
func luhnValid(digits string) bool {
	sum := 0
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if (len(digits)-1-i)%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

// mac reads an absent key, or six hexadecimal pairs separated by ':', as lower case.
func mac(raw json.RawMessage) (string, error) {
	if raw == nil {
		return "", nil
	}
	s, err := JSONString(raw, "mac")
	if err != nil {
		return "", err
	}
	if !macPattern.MatchString(s) {
		return "", invalid("mac", "must be six hexadecimal pairs separated by colons")
	}
	return strings.ToLower(s), nil
}

// typeFields reads the free fields of an item: up to 20 text values with plain keys.
// A key that names a lock secret is refused (FR-ITEM-05).
func typeFields(raw json.RawMessage) (map[string]string, error) {
	if len(raw) == 0 || raw[0] != '{' {
		return nil, invalid("type_fields", "must be a JSON object")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, invalid("type_fields", "%v", err)
	}
	if len(m) > maxTypeFields {
		return nil, invalid("type_fields", "has more than %d entries", maxTypeFields)
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if !fieldKeyPattern.MatchString(k) {
			return nil, invalid("type_fields", "key %q must be 1 to 40 characters: a lower-case letter, then lower-case letters, digits or _", k)
		}
		if secretKey(k) {
			return nil, invalid(k, "a lock PIN, password or pattern must never be recorded; use lock_held")
		}
		s, err := Text(v, k)
		if err == nil && k == "iccid" { // the number of a SIM card
			err = plain(s, k)
		}
		if err != nil {
			return nil, err
		}
		out[k] = s
	}
	return out, nil
}

// secretKey reports whether a key names a lock secret: any of its
// underscore-separated words is pin, password, passcode, passwd, pwd, pattern, code or unlock,
// or the whole key is lockcode.
func secretKey(k string) bool {
	if k == "lockcode" {
		return true
	}
	for _, w := range strings.Split(k, "_") {
		switch w {
		case "pin", "password", "passcode", "passwd", "pwd", "pattern", "code", "unlock":
			return true
		}
	}
	return false
}

// battery reads an absent key, or a whole number from 0 to 100 (a fraction is refused by the number's text).
func battery(raw json.RawMessage) (*int, error) {
	if raw == nil {
		return nil, nil
	}
	if !intPattern.Match(raw) {
		return nil, invalid("battery", "must be a whole number from 0 to 100")
	}
	n, err := strconv.Atoi(string(raw))
	if err != nil || n < 0 || n > 100 {
		return nil, invalid("battery", "must be a whole number from 0 to 100")
	}
	return &n, nil
}

// ReadHash reads one hash object {"alg":"SHA-256","sha256":"<hex>"}, as a photograph or a document has it.
// name is what a refusal calls the object.
func ReadHash(raw json.RawMessage, name string) ([32]byte, error) {
	var h [32]byte
	m, err := ReadObject(raw, name, []string{"alg", "sha256"}, nil)
	if err != nil {
		return h, err
	}
	alg, err := JSONString(m["alg"], "alg")
	if err != nil {
		return h, err
	}
	if alg != "SHA-256" {
		return h, invalid("alg", "must be SHA-256")
	}
	err = fingerprint(m["sha256"], "sha256", &h)
	return h, err
}

// photographs reads a list of one or more different photograph objects.
func photographs(raw json.RawMessage) ([][32]byte, error) {
	if len(raw) == 0 || raw[0] != '[' {
		return nil, invalid("photographs", "must be a list of photograph objects")
	}
	elems, err := ReadList(raw, "photographs")
	if err != nil {
		return nil, err
	}
	if len(elems) == 0 {
		return nil, invalid("photographs", "needs at least one photograph")
	}
	out := make([][32]byte, 0, len(elems))
	seen := map[[32]byte]bool{}
	for _, el := range elems {
		h, err := ReadHash(el, "photographs")
		if err != nil {
			return nil, wrapKey(err, "photographs")
		}
		if seen[h] {
			return nil, invalid("photographs", "a fingerprint appears twice")
		}
		seen[h] = true
		out = append(out, h)
	}
	return out, nil
}
