// Package cases reads and checks case data (FR-CASE).
package cases

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ErrInvalid wraps every refusal of case details.
var ErrInvalid = errors.New("cases: invalid details")

// Ref is a legal number (FIR, GD or order) with its date.
type Ref struct {
	No   string
	Date time.Time
}

// Details is the registration form of a case (FR-CASE-01).
type Details struct {
	RegisteredOn                      time.Time
	Unit, Offence, ExamRequired       string
	FIR, GD, Order                    *Ref
	PoliceStation                     string
	Sections                          []string
	Court                             string
	PendingBefore20240701             bool
	DueDate                           *time.Time
	DueReason                         string
	PriorityRequested, PriorityReason string
}

const (
	maxText    = 500
	dateLayout = "2006-01-02"
)

// ist is India Standard Time, fixed at +05:30 so no time zone database is needed.
var ist = time.FixedZone("IST", 5*3600+30*60)

func invalid(key, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %s", ErrInvalid, key, fmt.Sprintf(format, args...))
}

var (
	detailKeys = []string{"registered_on", "unit", "offence", "exam_required",
		"police_station", "sections", "court", "pending_before_2024_07_01", "priority_requested", "priority_reason"}
	detailOptional = []string{"fir", "gd", "order", "due_date", "due_reason"}
)

// ParseDetails reads the details object. Keys are matched exactly (Go's struct
// decoding folds case, so none is used): unknown, missing required and repeated keys are refused.
// An optional key with no value is left out; an explicit null is refused (D-14).
func ParseDetails(raw json.RawMessage, now time.Time) (Details, error) {
	var d Details
	if !utf8.Valid(raw) {
		return d, invalid("details", "not valid UTF-8 (police_station and other text must be UTF-8)")
	}
	m, err := ReadObject(raw, "details", detailKeys, detailOptional)
	if err != nil {
		return d, err
	}
	str := func(k string) (string, error) { return Text(m[k], k) }

	if s, err := str("registered_on"); err != nil {
		return d, err
	} else if d.RegisteredOn, err = date(s, "registered_on"); err != nil {
		return d, err
	}
	if today := now.In(ist).Format(dateLayout); d.RegisteredOn.Format(dateLayout) > today {
		return d, invalid("registered_on", "is after today (%s)", today)
	}
	for k, dst := range map[string]*string{"unit": &d.Unit, "offence": &d.Offence, "exam_required": &d.ExamRequired,
		"police_station": &d.PoliceStation, "court": &d.Court, "priority_reason": &d.PriorityReason} {
		if *dst, err = str(k); err != nil {
			return d, err
		}
	}
	for k, dst := range map[string]**Ref{"fir": &d.FIR, "gd": &d.GD, "order": &d.Order} {
		if *dst, err = ref(m[k], k, d.RegisteredOn); err != nil {
			return d, err
		}
	}
	if d.FIR == nil && d.GD == nil && d.Order == nil {
		return d, invalid("fir", "give at least one of fir, gd or order")
	}
	if d.Sections, err = sections(m["sections"]); err != nil {
		return d, err
	}
	if d.PendingBefore20240701, err = Boolean(m["pending_before_2024_07_01"], "pending_before_2024_07_01"); err != nil {
		return d, err
	}

	dueDateGiven, dueReasonGiven := m["due_date"] != nil, m["due_reason"] != nil
	switch {
	case !dueDateGiven && !dueReasonGiven:
	case !dueDateGiven:
		return d, invalid("due_date", "is required when due_reason is given")
	case !dueReasonGiven:
		return d, invalid("due_reason", "is required when due_date is given")
	default:
		s, err := str("due_date")
		if err != nil {
			return d, err
		}
		due, err := date(s, "due_date")
		if err != nil {
			return d, err
		}
		d.DueDate = &due
		if d.DueReason, err = str("due_reason"); err != nil {
			return d, err
		}
	}
	if d.PriorityRequested, err = str("priority_requested"); err != nil {
		return d, err
	}
	switch d.PriorityRequested {
	case "critical", "urgent", "routine":
	default:
		return d, invalid("priority_requested", "must be critical, urgent or routine")
	}
	return d, nil
}

// ReadObject reads one JSON object. Every key in required must be present;
// keys in optional may be left out, and then have no entry in the result. It
// refuses repeated keys, unknown keys, null values and data after the object.
func ReadObject(raw []byte, name string, required, optional []string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, invalid(name, "must be a JSON object")
	}
	m := map[string]json.RawMessage{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, invalid(name, "%v", err)
		}
		key := tok.(string) // the decoder yields a string where an object key must stand
		if _, dup := m[key]; dup {
			return nil, invalid(key, "appears twice")
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, invalid(key, "%v", err)
		}
		if isNull(v) {
			return nil, invalid(key, "must not be null; leave the key out when there is no value")
		}
		if err := noRepeats(v, key); err != nil {
			return nil, err
		}
		m[key] = v
	}
	if _, err := dec.Token(); err != nil {
		return nil, invalid(name, "%v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, invalid(name, "data after the object")
	}
	known := map[string]bool{}
	for _, k := range required {
		known[k] = true
	}
	for _, k := range optional {
		known[k] = true
	}
	for k := range m {
		if !known[k] {
			return nil, invalid(k, "is not a known key")
		}
	}
	for _, k := range required {
		if _, ok := m[k]; !ok {
			return nil, invalid(k, "is missing")
		}
	}
	return m, nil
}

// noRepeats refuses a repeated key at any object level inside v.
func noRepeats(v json.RawMessage, name string) error {
	dec := json.NewDecoder(bytes.NewReader(v))
	var walk func() error
	walk = func() error {
		tok, err := dec.Token()
		if err != nil {
			return invalid(name, "%v", err)
		}
		switch tok {
		case json.Delim('{'):
			seen := map[string]bool{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return invalid(name, "%v", err)
				}
				k := kt.(string)
				if seen[k] {
					return invalid(k, "appears twice")
				}
				seen[k] = true
				if err := walk(); err != nil {
					return err
				}
			}
			_, err = dec.Token()
		case json.Delim('['):
			for dec.More() {
				if err := walk(); err != nil {
					return err
				}
			}
			_, err = dec.Token()
		}
		if err != nil {
			return invalid(name, "%v", err)
		}
		return nil
	}
	return walk()
}

func isNull(raw json.RawMessage) bool { return string(raw) == "null" }

// Boolean reads a JSON true or false.
func Boolean(raw json.RawMessage, key string) (bool, error) {
	switch string(raw) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, invalid(key, "must be true or false")
}

// JSONString reads a JSON string value.
func JSONString(raw json.RawMessage, key string) (string, error) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", invalid(key, "must be text")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", invalid(key, "%v", err)
	}
	return s, nil
}

// Text reads a JSON string of at most 500 characters with at least one visible letter or digit, and no control
// character, character that changes the reading order or character that nobody can see (hidden). The joiners that
// Hindi needs are allowed in a text that has Hindi letters.
func Text(raw json.RawMessage, key string) (string, error) {
	s, err := JSONString(raw, key)
	if err != nil {
		return "", err
	}
	// Some characters that Unicode counts as letters show nothing (the Hangul fillers).
	if !strings.ContainsFunc(s, func(r rune) bool {
		return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
	}) {
		return "", invalid(key, "needs at least one letter or digit")
	}
	if utf8.RuneCountInString(s) > maxText {
		return "", invalid(key, "is longer than %d characters", maxText)
	}
	hindi := strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) && unicode.Is(unicode.Devanagari, r) })
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", invalid(key, "has a control character")
		}
		if unicode.Is(unicode.Bidi_Control, r) {
			return "", invalid(key, "has a hidden character that changes the reading order")
		}
		if hidden(r, hindi) {
			return "", invalid(key, "has a hidden character")
		}
	}
	return s, nil
}

// hidden tells whether r shows nothing of its own: a format character, a line or paragraph separator, or one that
// Unicode says to leave out of the picture. The signs written before a number (in Arabic script, for one) are
// format characters that do show. hindi says that the text has Hindi letters, which need the two joiners.
func hidden(r rune, hindi bool) bool {
	if r == '\u200c' || r == '\u200d' {
		return !hindi
	}
	return unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point,
		unicode.Variation_Selector) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r)
}

// date reads YYYY-MM-DD exactly, as UTC midnight.
func date(s, key string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil || t.Format(dateLayout) != s {
		return time.Time{}, invalid(key, "must be a date as YYYY-MM-DD")
	}
	return t, nil
}

// ref reads a legal number: absent (nil), or {"no", "date"} with the date not after registration.
func ref(raw json.RawMessage, key string, registeredOn time.Time) (*Ref, error) {
	if raw == nil {
		return nil, nil
	}
	m, err := ReadObject(raw, key, []string{"no", "date"}, nil)
	if err != nil {
		return nil, wrapKey(err, key)
	}
	no, err := Text(m["no"], key+".no")
	if err != nil {
		return nil, wrapKey(err, key)
	}
	ds, err := Text(m["date"], key+".date")
	if err != nil {
		return nil, wrapKey(err, key)
	}
	d, err := date(ds, key+".date")
	if err != nil {
		return nil, err
	}
	if d.After(registeredOn) {
		return nil, invalid(key, "is dated after registered_on")
	}
	return &Ref{No: no, Date: d}, nil
}

// wrapKey makes sure the error names the whole key as well as the inner one.
func wrapKey(err error, key string) error {
	if strings.Contains(err.Error(), key) {
		return err
	}
	return fmt.Errorf("%w (in %s)", err, key)
}

func sections(raw json.RawMessage) ([]string, error) {
	var items []json.RawMessage
	if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &items) != nil {
		return nil, invalid("sections", "must be a list of text")
	}
	if len(items) == 0 {
		return nil, invalid("sections", "needs at least one section")
	}
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		s, err := Text(it, "sections")
		if err != nil {
			return nil, err
		}
		if seen[s] {
			return nil, invalid("sections", "%q is listed twice", s)
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, nil
}
