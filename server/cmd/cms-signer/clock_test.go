package main

import (
	"strings"
	"testing"
)

// M2 review C8 (FR-AUTH-05): on Linux the clock that Go uses for differences of time stands still while the
// computer sleeps. The program counts by the computer's own clock, which does not.
func TestTheProgramsClockCountsTheSleepOfTheComputer_FR_AUTH_05(t *testing.T) {
	if now := wallClock().String(); strings.Contains(now, " m=") {
		t.Fatalf("%s carries a monotonic reading, so differences leave out the time asleep", now)
	}
}
