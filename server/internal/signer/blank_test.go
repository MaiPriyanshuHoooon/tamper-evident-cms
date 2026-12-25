package signer

// M2 audit S8 (FR-SIG-04): a printable character that looks blank is shown as its code.

import (
	"fmt"
	"testing"
)

func TestVisible_ShowsBlankLookingCharactersAsCodes_FR_SIG_04(t *testing.T) {
	// Braille blank, musical null notehead, Khitan filler, Egyptian full and half blank.
	for _, r := range []rune{0x2800, 0x1d159, 0x16fe4, 0x13441, 0x13442} {
		var shown string
		for _, p := range visible("A" + string(r) + "B") {
			if p.Esc {
				shown += p.S
			}
		}
		if want := fmt.Sprintf(`\u%04x`, r); shown != want {
			t.Errorf("U+%04X is shown as %q, want %q", r, shown, want)
		}
	}
}
