package auditlog_test

// The case numbers of an event that names many (FR-LOG-01): none is cut in two, and the event says how many are
// not named.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
)

func targetOf(t *testing.T, target string) string {
	t.Helper()
	e := event()
	e.Target = target
	raw, err := auditlog.Encode(e)
	if err != nil {
		t.Fatal(err)
	}
	got, err := auditlog.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return got.Target
}

func TestEncode_ALongListOfCasesIsCutBetweenTwoAndSaysHowManyAreLeftOut_FR_LOG_01(t *testing.T) {
	var cases []string
	for i := range 30 {
		cases = append(cases, fmt.Sprintf("%d/2026", 1000+i)) // 9 bytes each
	}
	// 100 bytes: nine numbers and the spaces between them are 89, and " and 21 more" is 12.
	want := strings.Join(cases[:8], " ") + " and 22 more"
	if got := targetOf(t, strings.Join(cases, " ")); got != want {
		t.Errorf("target %q\nwant   %q", got, want)
	}
	// A list that fits is as it was.
	if got, want := targetOf(t, strings.Join(cases[:10], " ")), strings.Join(cases[:10], " "); got != want {
		t.Errorf("target %q, want %q", got, want)
	}
	// One word that is too long has no place to be cut at.
	if got := targetOf(t, strings.Repeat("a", 150)); got != strings.Repeat("a", 100) {
		t.Errorf("target %q", got)
	}
}
