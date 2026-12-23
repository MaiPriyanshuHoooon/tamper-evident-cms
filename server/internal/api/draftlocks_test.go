package api_test

// A lock secret belongs to the item it was typed for (FR-ITEM-05). An item can be removed from a draft, and its mark
// is then given to the next item added. The secret of the removed item must not go with the mark.

import (
	"net/http"
	"slices"
	"testing"
)

func TestDraft_ARemovedItemTakesItsLockSecretWithIt_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	body := draftOf(w, caseA)
	items := body["items"].([]any)
	first := items[0].(map[string]any)
	mark := first["mark"].(string)
	first["lock_held"] = true
	id := w.newDraft(uIO, body)
	if code := w.lock(uIO, id, mark, devicePIN); code != http.StatusNoContent {
		t.Fatalf("lock: %d", code)
	}
	locked := func() bool {
		var out struct{ Locked []string }
		w.json(w.call(uIO, "GET", "/api/drafts/"+id, nil), &out, "read the draft")
		return slices.Contains(out.Locked, mark)
	}
	save := func(list []any) {
		body["items"] = list
		if rec := w.call(uIO, "PUT", "/api/drafts/"+id, body); rec.Code != http.StatusNoContent {
			t.Fatalf("save: %d %q", rec.Code, rec.Body)
		}
	}

	save(items)
	if !locked() {
		t.Fatal("saving the draft again lost the secret of an item that is still there")
	}
	save(items[1:])
	// Another item gets the same mark, and says that it has a lock whose secret was never sent.
	save(items)
	if locked() {
		t.Error("the new item has the lock secret of the removed one")
	}
	w.noPlaintext(devicePIN)
}
