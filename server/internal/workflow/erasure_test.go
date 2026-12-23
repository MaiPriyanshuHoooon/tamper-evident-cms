package workflow_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F11.2; FR-RET-02, FR-WF-09, FR-WF-10, FR-LED-04, FR-LED-05; SDS 10.3 "erasure.ordered").
//
//	erasure.ordered   DSC, one block with TWO signatures: the Lab Manager, then the Team Lead named in the data.
//	Data, exact keys:
//	  {"ground": "period_over" | "court_order", "reason": text, "method": "clear" | "purge" | "destroy"
//	   (NIST SP 800-88), "media_by": text (who sanitises or destroys the media), "team_lead": user id}
//	  and for "court_order" only: "order_no": text, "order": {"alg": "SHA-256", "sha256": fingerprint} of the
//	  stored file of the order.
//
//   - A closed case only. Never one on hold or reopened.
//   - "period_over" only after the keep_until day of the case has ended in IST; with no period, never.
//     A court order needs no period and does not wait for it.
//   - After it the case is "erased": no further action on it but a comment. Items, rows, fingerprints and blocks
//     stay. The order removes no file by itself (erasuretest).

const (
	erased = workflow.CaseState("erased")

	textOrder = "Court order: erase the files of the case."
	// printf '%s' 'Court order: erase the files of the case.' | sha256sum
	shaOrder = "3524a60ed168f6e6626c6f2ef5b0a302fe81af0660b9c4056ca444abcb6a62dd"
	eraseWhy = "The files are no longer to be kept."
)

func (e env) storeOrder() {
	e.t.Helper()
	f, err := e.store.Put(e.ctx, strings.NewReader(textOrder), "application/pdf", 1<<20, now)
	if err != nil {
		e.t.Fatal(err)
	}
	if hexOf(f.SHA256) != shaOrder {
		e.t.Fatalf("stored %s, want %s", hexOf(f.SHA256), shaOrder)
	}
}

func periodOver() map[string]any {
	return map[string]any{"ground": "period_over", "reason": eraseWhy, "method": "clear",
		"media_by": "Storage officer R. Singh", "team_lead": tl.ID}
}

func courtOrder() map[string]any {
	d := periodOver()
	d["ground"], d["method"] = "court_order", "destroy"
	d["order_no"], d["order"] = "CJM/45/2027", hashOf(shaOrder)
	return d
}

// orderErasure is the block with both signatures.
func orderErasure(t testing.TB, ref string, data map[string]any) ledger.Signed {
	t.Helper()
	return jointly(t, ref, "erasure.ordered", data, lm, tl)
}

func TestErasure_ACourtOrderWithTwoSignaturesMakesTheCaseErasedAndKeepsTheRecord_FR_RET_02(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	e.storeOrder()
	m1, m2 := e.itemRow(recvA, "M-1"), e.itemRow(recvA, "M-2")
	count := func() (n int) {
		t.Helper()
		if err := e.app.QueryRow(`SELECT (SELECT count(*) FROM files) + (SELECT count(*) FROM case_files)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	fingerprints, blocks := count(), e.caseBlocks(recvA)

	data := courtOrder()
	b := e.applied(orderErasure(t, recvA, data), data) // one block, both signatures
	if env, err := ledger.ParseEnvelope(b.Envelope); err != nil || len(env.Signatures) != 2 ||
		env.Signatures[0].By != lm.ID || env.Signatures[1].By != tl.ID {
		t.Fatalf("envelope %+v, %v: want the signatures of the Lab Manager and the Team Lead", env, err)
	}
	e.wantCaseState(recvA, erased, workflow.ItemReturned, workflow.ItemReturned)
	e.wantCase(recvA, "erased", b.N)
	if e.itemRow(recvA, "M-1") != m1 || e.itemRow(recvA, "M-2") != m2 {
		t.Error("the erasure order changed an item row")
	}
	if got := count(); got != fingerprints {
		t.Errorf("fingerprint rows %d -> %d: they stay", fingerprints, got)
	}
	for i, was := range blocks {
		if got := e.caseBlocks(recvA)[i]; got.Code != was.Code {
			t.Errorf("block %d of the case changed", i+1)
		}
	}

	for action, s := range map[string]ledger.Signed{
		"reopen":       dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")),
		"download":     sess(t, io, recvA, "report.downloaded", goodRelease()),
		"second order": orderErasure(t, recvA, courtOrder()),
		"retention":    dsc(t, lm, recvA, "case.retention_set", keep("2040-01-01")),
	} {
		t.Run(action, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(s, workflow.ErrOutOfOrder)
		})
	}
	e.mustApply(sess(t, io, recvA, "comment.added", comment("Order received by the unit.")))
	e.rebuildsAsLive()
}

func TestErasure_OneSignatureOrAWrongSecondSignerIsRefused_FR_RET_02_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	e.storeOrder()
	good := courtOrder()
	named := func(a actor) map[string]any {
		d := courtOrder()
		d["team_lead"] = a.ID
		return d
	}

	e.refusedRows(dsc(t, lm, recvA, "erasure.ordered", good), workflow.ErrWrongKind)
	e.refusedRows(sess(t, lm, recvA, "erasure.ordered", good), workflow.ErrWrongKind)
	e.refusedRows(jointly(t, recvA, "erasure.ordered", good, lm, lm), workflow.ErrInvalid)
	e.refusedRows(jointly(t, recvA, "erasure.ordered", named(lm), lm, lm), workflow.ErrInvalid)
	e.refusedRows(jointly(t, recvA, "erasure.ordered", named(an), lm, an), workflow.ErrInvalid)
	e.refusedRows(jointly(t, recvA, "erasure.ordered", good, lm, an), workflow.ErrInvalid)
	e.refusedRows(jointly(t, recvA, "erasure.ordered", good, tl, lm), workflow.ErrRole)

	other := orderErasure(t, recvA, good)
	other.Signatures[1] = sign(t, tl.Cert, tl.ID, []byte("other bytes"))
	e.refusedRows(other, nil)
}

// One who can write to the database cannot make an erasure order of one signature count.
func TestErasure_RebuildRefusesAnOrderWithOneSignature_FR_RET_02_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	e.storeOrder()
	e.closedDevices(recvB)
	e.mustApply(orderErasure(t, recvB, courtOrder())) // with both signatures it is accepted and rebuilt
	e.rebuildsAsLive()
	e.seedAssigned(dsc(t, lm, recvA, "erasure.ordered", courtOrder()))
	e.refusedRebuild("an erasure ordered by one officer")
}

func TestErasure_OnlyAClosedCaseThatIsNotOnHoldOrReopened_FR_RET_02_FR_WF_10(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.storeOrder()
	e.refusedRows(orderErasure(t, recvA, courtOrder()), workflow.ErrOutOfOrder) // released
	e.mustApply(dsc(t, an, recvA, "items.resealed", goodReseal1()))
	e.mustApply(dsc(t, an2, recvA, "items.resealed", goodReseal2()))
	e.refusedRows(orderErasure(t, recvA, courtOrder()), workflow.ErrOutOfOrder) // re-sealed, not collected
	e.mustApply(dsc(t, io, recvA, "items.returned", goodReturn1()))
	e.mustApply(dsc(t, io, recvA, "items.returned", goodReturn2()))
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.refusedRows(orderErasure(t, recvA, courtOrder()), workflow.ErrOutOfOrder) // reopened

	e.closedDevices(recvB)
	e.place(recvB)
	e.refusedRows(orderErasure(t, recvB, courtOrder()), workflow.ErrHeld)
}

func TestErasure_TheDataOfTheOrderIsChecked_FR_RET_02(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	e.storeOrder()
	with := func(f func(map[string]any)) map[string]any {
		d := courtOrder()
		f(d)
		return d
	}
	for name, data := range map[string]map[string]any{
		"no ground":        with(func(d map[string]any) { delete(d, "ground") }),
		"unknown ground":   with(func(d map[string]any) { d["ground"] = "space" }),
		"blank reason":     with(func(d map[string]any) { d["reason"] = " " }),
		"unknown method":   with(func(d map[string]any) { d["method"] = "delete" }),
		"nobody for media": with(func(d map[string]any) { delete(d, "media_by") }),
		"no order number":  with(func(d map[string]any) { delete(d, "order_no") }),
		"no order file":    with(func(d map[string]any) { delete(d, "order") }),
		"file not stored":  with(func(d map[string]any) { d["order"] = hashOf(noSuchSHA) }),
		"unknown key":      with(func(d map[string]any) { d["note"] = "x" }),
		"period with order": with(func(d map[string]any) {
			d["ground"] = "period_over"
		}),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(orderErasure(t, recvA, data), workflow.ErrInvalid)
		})
	}
}

// The day of the period is a day in IST: keep_until 17 December lasts to 18:30 UTC of that day.
func TestErasure_ThePeriodMustBeOverInIST_FR_RET_02(t *testing.T) {
	e := newEnv(t)
	e.closedDevices(recvA)
	at := func(ts time.Time) ledger.Signed {
		c := contentAt(t, lm, recvA, "erasure.ordered", periodOver(), ts)
		return ledger.Signed{Content: c, Signatures: []ledger.Signature{sign(t, lm.Cert, lm.ID, c), sign(t, tl.Cert, tl.ID, c)}}
	}
	refused := func(ts time.Time, why string) {
		t.Helper()
		before := e.countBlocks()
		if _, err := e.applyAt(at(ts), ts); err == nil {
			t.Fatalf("erasure accepted %s", why)
		} else if !errors.Is(err, workflow.ErrOutOfOrder) {
			t.Fatalf("%s: err = %v, want ErrOutOfOrder", why, err)
		}
		if e.countBlocks() != before {
			t.Fatalf("a refused order was saved (%s)", why)
		}
	}
	refused(now, "with no retention period")
	e.mustApply(dsc(t, lm, recvA, "case.retention_set", keep("2026-12-17")))
	refused(time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC), "at 23:30 IST on the last day kept")
	e.mustApplyAt(at(time.Date(2026, 12, 17, 18, 40, 0, 0, time.UTC)), time.Date(2026, 12, 17, 18, 40, 0, 0, time.UTC))
	if got := e.stateOf(recvA).Case; got != erased {
		t.Errorf("state %q, want erased", got)
	}
}
