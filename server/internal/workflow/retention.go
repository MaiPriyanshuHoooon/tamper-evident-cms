package workflow

// The retention period of a case (FR-RET-02): the last day, in IST, on which its files are kept. The Lab Manager
// signs it, and may only move it to a later day. There is no default. It is read from the blocks, never from a row.

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

var india = time.FixedZone("IST", 5*3600+30*60)

// Retention is the data of case.retention_set. KeepUntil is written YYYY-MM-DD, so that two days compare as text.
type Retention struct {
	KeepUntil string `json:"keep_until"`
	Reason    string `json:"reason"`
}

func parseRetention(data json.RawMessage) (r Retention, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return r, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", []string{"keep_until", "reason"}, nil)
	if err != nil {
		return r, err
	}
	if r.KeepUntil, err = cases.Text(m["keep_until"], "keep_until"); err != nil {
		return r, err
	}
	if _, err := time.Parse(time.DateOnly, r.KeepUntil); err != nil {
		return r, fmt.Errorf("%w: keep_until is not a day as YYYY-MM-DD", ErrInvalid)
	}
	r.Reason, err = cases.Text(m["reason"], "reason")
	return r, err
}

// RetentionOf is the latest period that the blocks of a case give, or nil while none is set.
func RetentionOf(prior *cases.Log) (*Retention, error) {
	for _, b := range slices.Backward(prior.Blocks) {
		if b.Content.Action != actionRetention {
			continue
		}
		r, err := parseRetention(b.Content.Data)
		if err != nil {
			return nil, damaged(b.N, err)
		}
		return &r, nil
	}
	return nil, nil
}

// checkRetention refuses case.retention_set unless its day is after the day of signing and after the day that is
// set now.
func checkRetention(c cases.Content, prior *cases.Log) error {
	r, err := parseRetention(c.Data)
	if err != nil {
		return err
	}
	if r.KeepUntil <= c.Time.In(india).Format(time.DateOnly) {
		return fmt.Errorf("%w: keep_until must be after the day of signing", ErrInvalid)
	}
	now, err := RetentionOf(prior)
	if err != nil {
		return err
	}
	if now != nil && r.KeepUntil <= now.KeepUntil {
		return fmt.Errorf("%w: a retention period is never shortened: the files are kept until %s", ErrInvalid, now.KeepUntil)
	}
	return nil
}
