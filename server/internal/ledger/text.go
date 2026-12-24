package ledger

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxText is the most characters a text of a record may have.
const MaxText = 500

// CheckText is the rule for a text of a record that a person reads and a database stores: at most MaxText
// characters with at least one visible letter or digit, and no control character, character that changes the
// reading order or character that nobody can see (hidden). The joiners that Hindi needs are allowed in a text that
// has Hindi letters. The error says what is wrong, without the text.
func CheckText(s string) error {
	// Some characters that Unicode counts as letters show nothing (the Hangul fillers).
	if !strings.ContainsFunc(s, func(r rune) bool {
		return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
	}) {
		return errors.New("needs at least one letter or digit")
	}
	if utf8.RuneCountInString(s) > MaxText {
		return fmt.Errorf("is longer than %d characters", MaxText)
	}
	hindi := strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) && unicode.Is(unicode.Devanagari, r) })
	for _, r := range s {
		if unicode.IsControl(r) {
			return errors.New("has a control character")
		}
		if unicode.Is(unicode.Bidi_Control, r) {
			return errors.New("has a hidden character that changes the reading order")
		}
		if hidden(r, hindi) {
			return errors.New("has a hidden character")
		}
	}
	return nil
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
