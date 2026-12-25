package auditor_test

// FR-RET-02, FR-AUD-07 (M11 audit S1): an order on the ground of the period that the Auditor received before the
// last day kept was over never counts for cms-server erase, so it excuses no missing file.

import (
	"context"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// orderedByPeriod has the closed case A with an order on the ground of the period, received at the time given, and
// a store from which every file of the case was removed by hand.
func orderedByPeriod(t *testing.T, received time.Time) *fileSite {
	t.Helper()
	s := newFileSite(t)
	s.c.Case(caseA, audittest.Released)
	s.c.Push(s.c.DSC(audittest.LM, caseA, "item.kept", keptBoth()))
	s.c.Push(s.c.DSC(audittest.LM, caseA, "case.retention_set",
		map[string]any{"keep_until": "2026-12-16", "reason": "The rules of the laboratory."}))
	s.load(t, s.c)
	s.c.At = audittest.Time.Add(40 * time.Hour) // the day by the main server's clock
	order := s.c.Push(s.c.DSC(audittest.LM, caseA, "erasure.ordered", map[string]any{"ground": "period_over",
		"reason": "The period is over.", "method": "clear", "media_by": "Storage officer R. Singh",
		"team_lead": audittest.TL.ID}, audittest.TL))
	s.clock.T = received
	s.receive(t, order)
	s.put(t, storage.MarkName, "the mark of a mounted store")
	return s
}

func TestCheckFiles_AnOrderReceivedBeforeThePeriodEndedExcusesNoMissingFile_FR_RET_02_FR_AUD_07(t *testing.T) {
	for name, c := range map[string]struct {
		received time.Time // the Auditor's clock at the order
		excused  bool
	}{
		"received after the last day":  {received: audittest.Time.Add(40 * time.Hour), excused: true},
		"received before the last day": {received: audittest.Time},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := orderedByPeriod(t, c.received)
			s.clk.advance(31 * day)
			s.run(t)
			if c.excused {
				s.wantAlerts(t)
			} else {
				s.wantAlerts(t, missingIn(caseA)...)
			}
		})
	}
}

// The check of one case that the Auditor asks for (F6.19) goes by the same rule.
func TestVerifyCase_AFileRemovedUnderAnOrderThatDoesNotCountIsAMismatch_FR_RET_02_FR_AUD_07(t *testing.T) {
	for name, c := range map[string]struct {
		received time.Time // the Auditor's clock at the order
		result   string
	}{
		"received after the last day":  {received: audittest.Time.Add(40 * time.Hour), result: "match"},
		"received before the last day": {received: audittest.Time, result: "mismatch"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := orderedByPeriod(t, c.received)
			s.aud.FilesDir = s.dir
			v, err := s.aud.VerifyCase(context.Background(), nil, audittest.AU.ID, caseA)
			if err != nil {
				t.Fatal(err)
			}
			files := v.Parts[len(v.Parts)-1]
			if files.Key != "files" || files.Result != c.result {
				t.Errorf("part %+v, want files %s", files, c.result)
			}
		})
	}
}
