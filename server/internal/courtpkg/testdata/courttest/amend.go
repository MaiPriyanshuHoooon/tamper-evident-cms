package courttest

import (
	"context"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// A released case reopened for an amended report of item M-1 (FR-WF-16), made with the server's own workflow.
const (
	AmendedReport = "Amended report of item M-1: adds the deleted messages."
	// printf '%s' 'Amended report of item M-1: adds the deleted messages.' | sha256sum
	AmendedSHA   = "4300261ea7d3fcd16b37c9d46532e99d5e2b662fd8bcf7d57a53141bd408020d"
	ReopenReason = "The court asked for the deleted messages also."
	ChangedText  = "Adds the deleted messages recovered from the image."
)

func (s *Site) apply(t testing.TB, by audittest.Actor, ref, action string, data map[string]any, more ...audittest.Actor) {
	t.Helper()
	signed := s.Chain.DSC(by, ref, action, data, more...)
	lists := &auth.RevocationLists{DB: s.App}
	if _, err := workflow.Apply(context.Background(), s.App, signed, audittest.Time, s.PKI.Pool, lists); err != nil {
		t.Fatalf("%s on %s: %v", action, ref, err)
	}
}

// Reopen reopens item M-1 of the case and has its analyst sign the second report. Nothing new is released.
func (s *Site) Reopen(t testing.TB, ref string) {
	t.Helper()
	s.apply(t, audittest.LM, ref, "case.reopened", map[string]any{"items": []any{"M-1"}, "reason": ReopenReason})
	store := s.Guard.Files
	if _, err := store.Put(context.Background(), strings.NewReader(AmendedReport), "application/pdf", 1<<20, audittest.Time); err != nil {
		t.Fatal(err)
	}
	s.apply(t, audittest.AN, ref, "report.signed", map[string]any{"items": []any{"M-1"}, "reports": []any{map[string]any{
		"mark": "M-1", "report": sha(AmendedSHA), "log": sha(audittest.LogSHA1), "tool": "Autopsy", "tool_version": "4.21.0",
		"changes": ChangedText}}})
	s.Deliver(t)
	s.Check(t)
}

// ReleaseAmended approves and releases the second report after Reopen.
func (s *Site) ReleaseAmended(t testing.TB, ref string) {
	t.Helper()
	list := map[string]any{"items": []any{
		map[string]any{"mark": "M-1", "report": sha(AmendedSHA)},
		map[string]any{"mark": "M-2", "report": sha(audittest.RepSHA2)},
	}}
	s.apply(t, audittest.TL, ref, "review.approved", list)
	s.apply(t, audittest.LM, ref, "report.released", list)
	s.Deliver(t)
	s.Check(t)
}

func sha(h string) map[string]any { return map[string]any{"alg": ledger.Alg, "sha256": h} }
