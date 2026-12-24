package api_test

// The analyst's queue offers the reveal on each own item on which the server accepts it, and "next" is an item on
// which the analyst can do something now (FR-ITEM-05, FR-DASH-01).

import (
	"net/http"
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

type queue struct {
	Items []struct {
		CaseRef string `json:"case_ref"`
		Mark    string
		Reveal  bool
	}
	Next *struct {
		CaseRef string `json:"case_ref"`
		Mark    string
	}
}

func (w *world) queue(who string) (q queue, reveal []string) {
	w.t.Helper()
	w.get(who, "/api/dashboard", "queue", &q)
	for _, i := range q.Items {
		if i.Reveal {
			reveal = append(reveal, i.CaseRef+" "+i.Mark)
		}
	}
	slices.Sort(reveal)
	return q, reveal
}

// twoLocks registers a case whose two items both hold a lock PIN.
func (w *world) twoLocks(ref, priority string) {
	w.t.Helper()
	data := w.registration(caseOpts{lock: true, priority: priority})
	data["items"].([]any)[1].(map[string]any)["lock_held"] = true
	w.registerData(ref, uIO, data)
	n := int64(w.count(`SELECT last_block FROM cases WHERE case_ref = $1`, ref))
	for _, mark := range []string{"M-1", "M-2"} {
		if err := secrets.Seal(w.ctx, w.app, w.lockKey, ref, mark, n, []byte(devicePIN)); err != nil {
			w.t.Fatalf("seal: %v", err)
		}
	}
	w.accept(ref, priority)
}

func TestDashboard_TheRevealIsOfferedOnEveryItemTheServerAcceptsItFor_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	// First in the queue: M-1 is reported and waits for the other analyst, so there is nothing to do on it.
	w.twoLocks(caseA, "critical")
	w.assign(caseA, uAN, uAN2)
	w.examine(caseA, "M-1", uAN)
	// Then: one item received and one verified.
	w.twoLocks(caseB, "urgent")
	w.assign(caseB, uAN, uAN)
	w.receive(caseB, "M-1", uAN)
	w.receive(caseB, "M-2", uAN)
	w.apply(caseB, "item.imaged", map[string]any{"items": []any{"M-2"}, "imaged": photo(shaABC), "verified": photo(shaABC)}, uAN)
	// Last: assigned and not yet received.
	w.twoLocks(caseD, "routine")
	w.assign(caseD, uAN, uAN2)

	q, reveal := w.queue(uAN)
	if want := []string{caseB + " M-1", caseB + " M-2"}; !slices.Equal(reveal, want) {
		t.Errorf("reveal offered on %v, want %v", reveal, want)
	}
	if q.Next == nil || q.Next.CaseRef != caseB || q.Next.Mark != "M-1" {
		t.Errorf("next %+v, want M-1 of %s: the first item with something to do", q.Next, caseB)
	}
	// The server agrees, item by item.
	for _, i := range q.Items {
		rec := w.tryPrepare(uAN, "secret.revealed", i.CaseRef, map[string]any{"items": []any{i.Mark}})
		if ok := rec.Code == http.StatusOK; ok != i.Reveal {
			t.Errorf("%s %s: offered %v, the server answers %d %q", i.CaseRef, i.Mark, i.Reveal, rec.Code, rec.Body)
		}
	}
	// uAN2's M-2 of the first case is only assigned: to receive it is the next step, and there is no PIN to see yet.
	other, reveal := w.queue(uAN2)
	if len(reveal) != 0 || other.Next == nil || other.Next.CaseRef != caseA {
		t.Errorf("the other analyst: reveal %v, next %+v", reveal, other.Next)
	}
}

func TestDashboard_NoNextStepWhenNothingCanBeDone_FR_DASH_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	w.examine(caseA, "M-1", uAN)
	if q, _ := w.queue(uAN); len(q.Items) != 1 || q.Next != nil {
		t.Errorf("items %+v, next %+v: the report is signed and the other item is awaited", q.Items, q.Next)
	}
}

func TestDashboard_NoRevealWithoutAStoredSecretOrOnAHeldCase_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{lock: true})
	// A case whose registration says that a lock is held, with no secret stored.
	data := w.registration(caseOpts{lock: true})
	w.registerData(caseB, uIO, data)
	for _, ref := range []string{caseA, caseB} {
		w.accept(ref, "urgent")
		w.assign(ref, uAN, uAN2)
		w.receive(ref, "M-1", uAN)
	}
	if _, reveal := w.queue(uAN); !slices.Equal(reveal, []string{caseA + " M-1"}) {
		t.Errorf("reveal %v", reveal)
	}
	w.hold(caseA)
	q, reveal := w.queue(uAN)
	if len(reveal) != 0 || q.Next == nil || q.Next.CaseRef != caseB {
		t.Errorf("on hold: reveal %v, next %+v", reveal, q.Next)
	}
}
