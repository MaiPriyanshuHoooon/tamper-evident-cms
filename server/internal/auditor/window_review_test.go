package auditor_test

// Findings of the review of F6.17 and F6.18 (docs/08-reviews/M6-auditor.md, W1 to W12).

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

// W1: a probe missed inside a window is one entry of it, and says nothing about the probes after the window.
func TestW1_AProbeMissedInAWindowDoesNotSilenceTheLaterOnes_FR_ALR_02(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	s.openWindow(t)
	missed := func() {
		t.Helper()
		if err := s.aud.Probe(ctx, s.ro); err != nil {
			t.Fatal(err)
		}
		s.clk.advance(46 * time.Second)
		if err := s.aud.CheckLog(ctx); err != nil {
			t.Fatal(err)
		}
	}
	probeAlerts := func() (n int) {
		for _, a := range ofKind(s.alerts(t), auditor.AlertLog) {
			if strings.Contains(a.Reason, "probe") {
				n++
			}
		}
		return n
	}
	missed()
	missed()
	entries := 0
	for _, e := range s.windows(t)[0].Entries {
		if strings.Contains(e.What, "probe") {
			entries++
		}
	}
	if entries != 1 || probeAlerts() != 0 {
		t.Fatalf("%d entries and %d alerts for two probes in the window, want one entry", entries, probeAlerts())
	}
	s.clk.advance(2 * time.Hour)
	s.end(t)
	for range 3 {
		missed()
	}
	if n := probeAlerts(); n != 1 {
		t.Fatalf("%d alerts for the probes missed after the window, want one", n)
	}
}
