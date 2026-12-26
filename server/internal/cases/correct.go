package cases

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	actionAccepted  = "case.accepted"
	actionCorrected = "record.corrected"
)

// Correction is the data of record.corrected (FR-LED-05, SDS 3.5). LabManager is empty when none is named.
type Correction struct {
	Block      int64 // the ledger number of the block corrected
	LabManager string
	Reason     string
	Changes    []Change
}

// Change is one new value. Mark is empty for a field of the case. Value is a string, a bool or, for the sections
// of law, a []any of strings; a MAC address is in lower case, as it is stored.
type Change struct {
	Mark, Field string
	Value       any
}

// legalFields are the legal details of the case form (D-76), which are identity fields of the case. A number and
// its date are held in one object of the form, under the key given.
var legalFields = map[string]struct{ in, key, name string }{
	"fir_no": {"fir", "no", "FIR number"}, "fir_date": {"fir", "date", "FIR date"},
	"gd_no": {"gd", "no", "General Diary number"}, "gd_date": {"gd", "date", "General Diary date"},
	"order_no": {"order", "no", "Court order number"}, "order_date": {"order", "date", "Court order date"},
	"sections": {"", "sections", "Sections of law"}, "court": {"", "court", "Forwarding court"},
	"police_station": {"", "police_station", "Police station"},
}

// holder is the object within m, the object that holds field, and the key of field in it.
func holder(m map[string]any, mark, field string) (map[string]any, string) {
	p, ok := legalFields[field]
	if !ok || mark != "" {
		return m, field
	}
	if p.in != "" {
		m, _ = m[p.in].(map[string]any)
	}
	return m, p.key
}

// correctable lists, for each action whose block can be corrected, the fields that can, each with the object of
// the block's data that holds it. An item field with no object is held by the item itself.
var correctable = func() map[string]struct{ ofCase, ofItem map[string]string } {
	type places = struct{ ofCase, ofItem map[string]string }
	registration := places{
		ofCase: map[string]string{"offence": "case", "exam_required": "case", "priority_reason": "case",
			"due_reason": "case", "pending_before_2024_07_01": "case"},
		ofItem: map[string]string{"colour": "", "seized_place": "", "damage": "condition_seized", "make": "",
			"model": "", "serial_no": "", "imei": "", "uin": "", "uid": "", "mac": "", "cloud_id": ""},
	}
	for field := range legalFields {
		registration.ofCase[field] = "case"
	}
	return map[string]places{
		actionRegistered:  registration,
		actionResubmitted: registration,
		actionAccepted: {ofCase: map[string]string{"notes": "checks"},
			ofItem: map[string]string{"damage": "condition_arrived"}},
	}
}()

// identityFields say what a case or device is, the legalFields among them. Changing one needs a Lab Manager too;
// the others are free text.
var identityFields = map[string]bool{"pending_before_2024_07_01": true, "make": true, "model": true,
	"serial_no": true, "imei": true, "uin": true, "uid": true, "mac": true, "cloud_id": true}

func init() {
	for field := range legalFields {
		identityFields[field] = true
	}
}

// Reviewed tells whether any change is of what the technical review judged the reports against: what identifies a
// device, or the examination asked (D-77).
func (c Correction) Reviewed() bool {
	return slices.ContainsFunc(c.Changes, func(ch Change) bool {
		return ch.Mark != "" && identityFields[ch.Field] || ch.Mark == "" && ch.Field == "exam_required"
	})
}

// Identity tells whether any change is of an identity field.
func (c Correction) Identity() bool {
	for _, ch := range c.Changes {
		if identityFields[ch.Field] {
			return true
		}
	}
	return false
}

// ParseCorrection reads the data of record.corrected: exactly {"block", "reason", "changes"} and optionally
// "lab_manager"; each change exactly {"field", "value"} and, for an item field, "mark". It checks the form only;
// Apply checks the fields and marks.
func ParseCorrection(data json.RawMessage) (Correction, error) {
	var c Correction
	if !utf8.Valid(data) {
		return c, invalid("data", "not valid UTF-8")
	}
	m, err := ReadObject(data, "data", []string{"block", "reason", "changes"}, []string{"lab_manager"})
	if err != nil {
		return c, err
	}
	if c.Block, err = strconv.ParseInt(string(m["block"]), 10, 64); err != nil {
		return c, invalid("block", "must be a block number")
	}
	if c.Reason, err = Text(m["reason"], "reason"); err != nil {
		return c, err
	}
	if c.LabManager, err = optText(m["lab_manager"], "lab_manager"); err != nil {
		return c, err
	}
	elems, err := ReadList(m["changes"], "changes")
	if err != nil {
		return c, err
	}
	if len(elems) == 0 {
		return c, invalid("changes", "needs at least one change")
	}
	seen := map[[2]string]bool{}
	for i, el := range elems {
		ch, err := parseChange(el, fmt.Sprintf("changes[%d]", i))
		if err != nil {
			return c, err
		}
		if seen[[2]string{ch.Mark, ch.Field}] {
			return c, invalid("changes", "%q is changed twice", ch.Field)
		}
		seen[[2]string{ch.Mark, ch.Field}] = true
		c.Changes = append(c.Changes, ch)
	}
	return c, nil
}

func parseChange(raw json.RawMessage, name string) (ch Change, err error) {
	m, err := ReadObject(raw, name, []string{"field", "value"}, []string{"mark"})
	if err != nil {
		return ch, err
	}
	if ch.Field, err = Text(m["field"], name+".field"); err != nil {
		return ch, err
	}
	if ch.Mark, err = optText(m["mark"], name+".mark"); err != nil {
		return ch, err
	}
	if ch.Field == "sections" { // the one field that is a list
		elems, err := ReadList(m["value"], name+".value")
		if err != nil {
			return ch, err
		}
		list := make([]any, len(elems))
		for i, el := range elems {
			if list[i], err = Text(el, name+".value"); err != nil {
				return ch, err
			}
		}
		ch.Value = list
		return ch, nil
	}
	if b, err := Boolean(m["value"], name+".value"); err == nil {
		ch.Value = b
		return ch, nil
	}
	s, err := JSONString(m["value"], name+".value")
	if ch.Field == "mac" {
		s = strings.ToLower(s)
	}
	ch.Value = s
	return ch, err
}

// Apply returns data, the data of a block of action, with the changes made. It refuses a field that cannot be
// corrected in such a block, an unknown mark, a field the data does not hold (nothing is added) and a value that
// the data already holds. The caller reads the result with the parser of the action, which checks the values.
func (c Correction) Apply(action string, data json.RawMessage) (json.RawMessage, error) {
	places, ok := correctable[action]
	if !ok {
		return nil, invalid("block", "a %s block cannot be corrected", action)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, invalid("data", "%v", err)
	}
	items := map[any]map[string]any{}
	list, _ := doc["items"].([]any)
	for _, el := range list {
		if it, ok := el.(map[string]any); ok {
			items[it["mark"]] = it
		}
	}
	for _, ch := range c.Changes {
		var object map[string]any
		var known bool
		if ch.Mark == "" {
			var in string
			in, known = places.ofCase[ch.Field]
			object, _ = doc[in].(map[string]any)
		} else {
			var in string
			in, known = places.ofItem[ch.Field]
			if object, ok = items[ch.Mark]; !ok {
				return nil, invalid("mark", "the block has no item %q", ch.Mark)
			}
			if in != "" {
				object, _ = object[in].(map[string]any)
			}
		}
		if !known {
			return nil, invalid("field", "%q cannot be corrected here", ch.Field)
		}
		object, key := holder(object, ch.Mark, ch.Field)
		old, held := object[key]
		if !held {
			return nil, invalid("field", "%q was not recorded, and a correction only replaces a value", ch.Field)
		}
		if s, ok := old.(string); ok && ch.Field == "mac" {
			old = strings.ToLower(s)
		}
		if reflect.DeepEqual(old, ch.Value) {
			return nil, invalid("field", "%q already has this value", ch.Field)
		}
		object[key] = ch.Value
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("cases: correction: %w", err)
	}
	return out, nil
}

// Shown is a value of a corrected field as a person reads it: the sections of law in one line, yes or no.
func Shown(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case []any:
		parts := make([]string, len(v))
		for i, s := range v {
			parts[i] = Shown(s)
		}
		return strings.Join(parts, "; ")
	}
	return fmt.Sprint(v)
}

// Legal tells whether the change is of a legal detail of the case form, and names it as a person reads it (D-76).
func (ch Change) Legal() (name string, ok bool) {
	p, ok := legalFields[ch.Field]
	return p.name, ok && ch.Mark == ""
}

// Old returns the values that data, the data of a block of action, holds where the changes go, one for each
// change. Apply must accept the same data.
func (c Correction) Old(action string, data json.RawMessage) ([]any, error) {
	var d map[string]any
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("cases: old values: %w", err)
	}
	places := correctable[action]
	out := make([]any, len(c.Changes))
	for i, ch := range c.Changes {
		var held any = d
		place := places.ofCase[ch.Field]
		if ch.Mark != "" {
			place = places.ofItem[ch.Field]
			list, _ := d["items"].([]any)
			held = nil
			for _, it := range list {
				if m, ok := it.(map[string]any); ok && m["mark"] == ch.Mark {
					held = m
				}
			}
		}
		m, _ := held.(map[string]any)
		if place != "" {
			m, _ = m[place].(map[string]any)
		}
		m, key := holder(m, ch.Mark, ch.Field)
		out[i] = m[key]
	}
	return out, nil
}
