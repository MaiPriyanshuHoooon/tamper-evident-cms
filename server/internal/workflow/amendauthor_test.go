package workflow_test

// F10.2 (FR-WF-16, FR-WF-18, ADR-036): the report of a reopened item, first or amended, is signed by the analyst
// of its latest assignment or change of analyst, never by one named only for re-sealing. A reopening saved before
// 25 December 2026 is judged by the rule of its time, so that no saved block becomes a fault.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestCheck_WhoSignsAnAmendedReport_FR_WF_16_FR_WF_18(t *testing.T) {
	t.Parallel()
	const ref = "318/2026"
	for _, tc := range []struct {
		name            string
		reopened        time.Time
		author, refused audittest.Actor
	}{
		// AN examined M-1; AN2 was then named to re-seal it.
		{"reopened from the date on", time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), audittest.AN, audittest.AN2},
		{"reopened before the date", time.Date(2026, 12, 24, 23, 0, 0, 0, time.UTC), audittest.AN2, audittest.AN},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := audittest.NewChain(t)
			c.Case(ref, audittest.Released)
			c.Push(c.DSC(audittest.TL, ref, "item.reseal_assigned", map[string]any{"items": []any{"M-1"},
				"analyst": audittest.AN2.ID, "reasons": []any{map[string]any{"mark": "M-1", "reason": "On leave"}}}))
			c.At = tc.reopened
			c.Push(c.DSC(audittest.LM, ref, "case.reopened",
				map[string]any{"items": []any{"M-1"}, "reason": "The court asked for more."}))

			var of, noCase []ledger.Block
			for _, b := range c.Blocks {
				if b.CaseRef == ref {
					of = append(of, b)
				} else {
					noCase = append(noCase, b)
				}
			}
			h, err := users.HistoryOf(noCase)
			if err != nil {
				t.Fatal(err)
			}
			lists, err := auth.ListsFrom(c.PKI.CRL)
			if err != nil {
				t.Fatal(err)
			}
			check := func(by audittest.Actor) error {
				next := c.Make(c.DSC(by, ref, "report.signed", map[string]any{"items": []any{"M-1"}, "reports": []any{
					map[string]any{"mark": "M-1", "report": hashOf(repSHA1v2), "log": hashOf(audittest.LogSHA1),
						"tool": "Autopsy", "tool_version": "4.21.0", "changes": "Adds the deleted messages."}}}))
				err := workflow.CheckReceived(context.Background(), next, of, h, c.PKI.Pool, lists)
				if errors.Is(err, auth.ErrNoCurrentList) {
					return nil // every other check passed
				}
				return err
			}
			if err := check(tc.author); err != nil {
				t.Errorf("the report by %s: %v", tc.author.ID, err)
			}
			if err := check(tc.refused); !errors.Is(err, workflow.ErrNotAssigned) {
				t.Errorf("the report by %s: %v, want ErrNotAssigned", tc.refused.ID, err)
			}
			_, analysts, err := workflow.Officers(of)
			if err != nil {
				t.Fatal(err)
			}
			if analysts["M-1"] != tc.author.ID {
				t.Errorf("the pages give M-1 to %s, want %s", analysts["M-1"], tc.author.ID)
			}
		})
	}
}
