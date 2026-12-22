package main_test

import (
	"testing"
	"time"
)

// The running program compares its clock with the Auditor's from its start (FR-AUD-08).
func TestServe_ComparesItsClockWithTheAuditors_FR_AUD_08(t *testing.T) {
	s := newSite(t)
	onAuditor := s.realAuditor(t)
	s.start(t)
	eventually(t, 20*time.Second, "the Auditor has a clock check", func() bool {
		return onAuditor(`SELECT count(*) FROM clock_checks`) >= 1
	})
	if n := onAuditor(`SELECT count(*) FROM alerts WHERE kind = 'clock'`); n != 0 {
		t.Errorf("%d clock alerts on one machine with one clock", n)
	}
}
