package cases

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	actionAccepted  = "case.accepted"
	actionCorrected = "record.corrected"
)

// Correction is the data of record.corrected (FR-LED-05, SDS 3.5). LabManager is empty when none is named.
type Correction struct {
	Block      int64 // the ledger number of the block corrected
	LabManager string
	Changes    []Change
}

// Change is one new value. Mark is empty for a field of the case. Value is a string or a bool; a MAC address is
// in lower case, as it is stored.
type Change struct {
	Mark, Field string
	Value       any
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
	return map[string]places{
		actionRegistered:  registration,
		actionResubmitted: registration,
		actionAccepted: {ofCase: map[string]string{"notes": "checks"},
			ofItem: map[string]string{"damage": "condition_arrived"}},
	}
}()

// identityFields say what a case or device is. Changing one needs a Lab Manager too; the others are free text.
var identityFields = map[string]bool{"pending_before_2024_07_01": true, "make": true, "model": true,
	"serial_no": true, "imei": true, "uin": true, "uid": true, "mac": true, "cloud_id": true}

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
	if _, err := Text(m["reason"], "reason"); err != nil {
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
		old, held := object[ch.Field]
		if !held {
			return nil, invalid("field", "%q was not recorded, and a correction only replaces a value", ch.Field)
		}
		if s, ok := old.(string); ok && ch.Field == "mac" {
			old = strings.ToLower(s)
		}
		if old == ch.Value {
			return nil, invalid("field", "%q already has this value", ch.Field)
		}
		object[ch.Field] = ch.Value
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("cases: correction: %w", err)
	}
	return out, nil
}

// Record is an earlier block as it counts now: who signed it, and its data with every correction of it.
type Record struct {
	Action, Actor, Role string
	SavedAt             time.Time // of the block itself
	Data                json.RawMessage
}

// Current returns block n of blocks, the blocks of one case in order, as it counts now. ok is false unless n can
// be corrected: the latest registration of the case, or its acceptance.
func Current(blocks []ledger.Block, n int64) (r Record, ok bool, err error) {
	for _, b := range blocks {
		e, c, err := readBlock(b)
		if err != nil {
			return Record{}, false, err
		}
		switch {
		case b.N == n:
			if _, ok = correctable[c.Action]; ok {
				r = Record{Action: c.Action, Actor: c.Actor, Role: c.Role, SavedAt: e.SavedAt, Data: c.Data}
			}
		case ok && c.Action == actionResubmitted: // never after an acceptance
			r, ok = Record{}, false // a later version of the registration counts
		case ok && c.Action == actionCorrected:
			corr, err := ParseCorrection(c.Data)
			if err == nil && corr.Block == n {
				r.Data, err = corr.Apply(r.Action, r.Data)
			}
			if err != nil {
				return Record{}, false, refuse(b.N, "%w", err)
			}
		}
	}
	return r, ok, nil
}
