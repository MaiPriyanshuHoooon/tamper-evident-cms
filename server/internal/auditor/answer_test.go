package auditor

import (
	"strings"
	"testing"
)

// M6 audit A5: an answer to the main server stays within its limit whatever the number of its items.
func TestFitting_KeepsTheAnswerWithinTheLimit_M6_A5(t *testing.T) {
	items := make([]string, 100)
	for i := range items {
		items[i] = strings.Repeat("a", 98) // 100 bytes in JSON
	}
	for budget, want := range map[int]int{1 << 20: 100, 1010: 10, 50: 1} {
		if got := fitting(items, budget); len(got) != want {
			t.Errorf("a limit of %d bytes keeps %d items, want %d", budget, len(got), want)
		}
	}
	if got := fitting([]string{}, 10); len(got) != 0 {
		t.Errorf("no items become %d", len(got))
	}
}
