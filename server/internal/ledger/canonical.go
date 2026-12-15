package ledger

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// maxSafeInt is the largest whole number JSON can carry without loss (2^53-1).
const maxSafeInt = 1<<53 - 1

// Canonical returns the RFC 8785 form of one JSON value: keys sorted by UTF-16
// code units, no spaces, the shortest string escapes.
//
// limit: this is a subset of RFC 8785 (SDS 3.1). Only text, whole numbers in
// +-(2^53-1), booleans, arrays and objects are accepted. Fractions, exponents,
// null and duplicate keys are refused, so no float formatting is needed.
// A lone surrogate escape (\ud800) is read as U+FFFD by encoding/json, not refused.
func Canonical(in []byte) ([]byte, error) {
	if !utf8.Valid(in) {
		return nil, errors.New("canonical: input is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(in))
	dec.UseNumber()
	out, err := canonicalValue(dec)
	if err != nil {
		return nil, fmt.Errorf("canonical: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("canonical: data after the JSON value")
	}
	return out, nil
}

// canonicalValue reads the next value from dec and returns its canonical bytes.
func canonicalValue(dec *json.Decoder) ([]byte, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '{' {
			return canonicalObject(dec)
		}
		return canonicalArray(dec)
	case string:
		return appendString(nil, t)
	case bool:
		return strconv.AppendBool(nil, t), nil
	case json.Number:
		n, err := strconv.ParseInt(t.String(), 10, 64)
		if err != nil || n > maxSafeInt || n < -maxSafeInt {
			return nil, fmt.Errorf("number %s is not a whole number within +-(2^53-1)", t)
		}
		return strconv.AppendInt(nil, n, 10), nil
	default: // null is the only other token a value can be
		return nil, errors.New("null is not allowed")
	}
}

func canonicalObject(dec *json.Decoder) ([]byte, error) {
	members := map[string][]byte{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := tok.(string) // the decoder only yields a string where an object key must stand
		if _, dup := members[key]; dup {
			return nil, fmt.Errorf("duplicate key %q", key)
		}
		if members[key], err = canonicalValue(dec); err != nil {
			return nil, err
		}
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return nil, err
	}
	keys := make([]string, 0, len(members))
	for k := range members {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
	})
	out := []byte{'{'}
	for i, k := range keys {
		if i > 0 {
			out = append(out, ',')
		}
		out, _ = appendString(out, k) // already valid UTF-8
		out = append(out, ':')
		out = append(out, members[k]...)
	}
	return append(out, '}'), nil
}

func canonicalArray(dec *json.Decoder) ([]byte, error) {
	out := []byte{'['}
	for first := true; dec.More(); first = false {
		if !first {
			out = append(out, ',')
		}
		v, err := canonicalValue(dec)
		if err != nil {
			return nil, err
		}
		out = append(out, v...)
	}
	if _, err := dec.Token(); err != nil { // the closing bracket
		return nil, err
	}
	return append(out, ']'), nil
}

// appendString appends s as an RFC 8785 string literal. It refuses invalid UTF-8.
func appendString(out []byte, s string) ([]byte, error) {
	if !utf8.ValidString(s) {
		return nil, errors.New("string is not valid UTF-8")
	}
	const hexDigits = "0123456789abcdef"
	out = append(out, '"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			out = append(out, '\\', byte(r))
		case r == '\b':
			out = append(out, '\\', 'b')
		case r == '\f':
			out = append(out, '\\', 'f')
		case r == '\n':
			out = append(out, '\\', 'n')
		case r == '\r':
			out = append(out, '\\', 'r')
		case r == '\t':
			out = append(out, '\\', 't')
		case r < 0x20:
			out = append(out, '\\', 'u', '0', '0', hexDigits[r>>4], hexDigits[r&0xf])
		default:
			out = utf8.AppendRune(out, r)
		}
	}
	return append(out, '"'), nil
}
