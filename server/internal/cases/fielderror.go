package cases

import (
	"encoding/json"
	"fmt"
)

// FieldError is a refusal of one value. Key is the name of the value in the data, so that a caller can name the
// field to the officer without repeating the text of the refusal, which can quote what was sent.
type FieldError struct {
	Key, text string
}

func (e *FieldError) Error() string { return e.text }
func (e *FieldError) Unwrap() error { return ErrInvalid }

// ItemError is a refusal inside one element of the items list. Mark is its mark as sent, "" when it has none.
type ItemError struct {
	Mark string
	err  error
}

func (e *ItemError) Error() string { return e.err.Error() }
func (e *ItemError) Unwrap() error { return e.err }

// inItem says of a refusal which item it is about.
func inItem(raw json.RawMessage, err error) error {
	var item struct {
		Mark string `json:"mark"`
	}
	if json.Unmarshal(raw, &item) != nil || !markPattern.MatchString(item.Mark) {
		item.Mark = "" // not a mark that can be shown
	}
	return &ItemError{item.Mark, err}
}

func invalid(key, format string, args ...any) error {
	return &FieldError{key, fmt.Sprintf("%v: %s: %s", ErrInvalid, key, fmt.Sprintf(format, args...))}
}
