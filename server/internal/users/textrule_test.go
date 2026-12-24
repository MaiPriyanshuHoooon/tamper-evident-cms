package users_test

// M6 audit A1: the user ID and name of a new record are held to the rule of every other text, so that no record
// is accepted that the database cannot store or that shows the officer who signs it something else than it holds.

import (
	"errors"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestSave_UserTextsThatCannotBeStoredOrSeenAreRefused_M6_A1(t *testing.T) {
	e := newEnv(t)
	e.install()
	before := blockCount(t, e.super)
	for what, text := range map[string]string{
		"a NUL":                 "A\x00B",
		"a control character":   "A\nB",
		"a zero-width space":    "A\u200bB",
		"a reading-order sign":  "A\u202eB",
		"only spaces":           "   ",
		"more than 500 letters": strings.Repeat("a", 501),
	} {
		for field, change := range map[string]func(*rec){
			"name": func(r *rec) { r.Name = text }, "user_id": func(r *rec) { r.ID = text },
		} {
			r := analyst
			change(&r)
			if _, _, err := e.propose(sa, r); !errors.Is(err, users.ErrRefused) {
				t.Errorf("%s in %s: err %v, want users.ErrRefused", what, field, err)
			}
		}
	}
	if got := blockCount(t, e.super); got != before {
		t.Fatalf("%d blocks were saved", got-before)
	}
	// A name in Hindi with its joiners, as the ordinary program saves it, is still taken.
	r := analyst
	r.Name = "डॉ. अर्\u200dजुन"
	e.change(sa, lm, r)
}
