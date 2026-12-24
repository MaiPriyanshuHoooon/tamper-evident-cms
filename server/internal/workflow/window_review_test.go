package workflow_test

// Findings W3 and W11 of the review of F6.17 (docs/08-reviews/M6-auditor.md).

import (
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// agreed has both sign a text of a window.
func (w watched) agreed(content []byte) {
	w.t.Helper()
	if err := w.aud.Sign(w.ctx, content, sign(w.t, au.Cert, au.ID, content)); err != nil {
		w.t.Fatalf("the Auditor's signature: %v", err)
	}
	if err := w.labManagerSigns(content); err != nil {
		w.t.Fatalf("the Lab Manager's signature: %v", err)
	}
}

// W3: a text that cannot be saved stops the closing of its own window, and no other text.
func TestSyncHolds_OneTextThatCannotBeSavedDoesNotStopTheOthers_FR_AUD_10(t *testing.T) {
	w := watchOver(t, releasable(t))
	from := w.clock.Now().Truncate(time.Second).Add(time.Minute)
	opening, err := w.aud.PrepareWindow(w.ctx, auditor.WindowPlan{What: "Update", Workers: "R. Nair", From: from,
		Until: from.Add(time.Hour)}, au.ID)
	if err != nil {
		t.Fatal(err)
	}
	w.agreed(opening)
	w.forward(2 * time.Minute)
	closing, err := w.aud.PrepareWindowEnd(w.ctx, au.ID)
	if err != nil {
		t.Fatal(err)
	}
	w.agreed(closing)
	now := w.clock.Now().Truncate(time.Second)
	record, err := w.aud.PrepareClockRecord(w.ctx, auditor.ClockReading{Source: "NPL", ReadAt: now, ServerTime: now}, au.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.aud.Sign(w.ctx, record, sign(t, au.Cert, au.ID, record)); err != nil {
		t.Fatal(err)
	}
	// The main server cannot save the opening.
	if _, err := w.super.Exec(`CREATE FUNCTION public.no_opening() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'not saved'; END $$;
		CREATE TRIGGER no_opening BEFORE INSERT ON public.ledger_blocks FOR EACH ROW
		WHEN (position(convert_to('maintenance.opened', 'UTF8') IN NEW.envelope) > 0
			OR position(convert_to(encode(convert_to('maintenance.opened', 'UTF8'), 'base64'), 'UTF8') IN NEW.envelope) > 0)
		EXECUTE FUNCTION public.no_opening()`); err != nil {
		t.Fatal(err)
	}
	saved, err := w.g.SyncHolds(w.ctx)
	if err == nil || saved != 1 {
		t.Fatalf("SyncHolds = %d, %v; want one block saved and an error", saved, err)
	}
	_, id, err := ledger.ReadContent(record)
	if err != nil {
		t.Fatal(err)
	}
	var there bool
	if err := w.super.QueryRow(`SELECT EXISTS (SELECT 1 FROM ledger_blocks WHERE action_id = $1)`, id).Scan(&there); err != nil || !there {
		t.Fatalf("the clock record is not saved (%v): the closing was saved without its opening", err)
	}
}

// W11: opening a case saves nothing, so inside a window it is allowed, whether or not the Auditor answers.
func TestGuard_ACaseIsOpenedInAWindowWithAndWithoutTheAuditor_FR_AUD_10(t *testing.T) {
	w := watchOver(t, releasable(t))
	w.window()
	w.forward(2 * time.Minute)
	if _, err := w.g.Open(w.ctx, recvA); err != nil {
		t.Fatalf("with the Auditor: %v", err)
	}
	restarted := w.g
	restarted.Auditor = feed.Offline(&w.key.PublicKey)
	w.network(true)
	if _, err := restarted.Open(w.ctx, recvA); err != nil {
		t.Fatalf("without the Auditor: %v", err)
	}
	w.network(false)
	// Saving is still refused.
	if err := w.comment(recvA, "inside"); !errors.Is(err, workflow.ErrWindow) {
		t.Fatalf("a comment inside the window: %v, want ErrWindow", err)
	}
}
