package auditor

import (
	"testing"
	"time"
)

// One run a night, started after midnight IST; a day and a half without one starts it at any hour (FR-AUD-07).
func TestFileRunDue_FR_AUD_07(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, india) }
	for _, c := range []struct {
		now, last time.Time
		want      bool
	}{
		{at(10, 1), at(9, 1), true},
		{at(10, 2), at(10, 1), false},
		{at(10, 14), at(9, 1), true}, // more than 36 hours
		{at(10, 14), at(9, 3), false},
		{at(10, 23), at(10, 0), false},
		{at(10, 14), time.Time{}, true},
	} {
		if got := fileRunDue(c.now.UTC(), c.last); got != c.want {
			t.Errorf("fileRunDue(%v, %v) = %v", c.now, c.last, got)
		}
	}
}
