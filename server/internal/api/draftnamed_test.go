package api_test

// The registration names the draft that is being signed, and only the lock secrets of that draft are used
// (FR-CASE-01, FR-ITEM-05): the PIN that is stored belongs to the content that is signed, or nothing is saved.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// lockRef sends a lock PIN and returns the name the server gives to what it now holds.
func (w *world) lockRef(who, draft, mark, value string) string {
	w.t.Helper()
	rec := w.call(who, "PUT", "/api/drafts/"+draft+"/items/"+mark+"/lock", map[string]any{"kind": "pin", "value": value})
	ref := rec.Header().Get("Cms-Lock")
	if rec.Code != http.StatusNoContent || ref == "" {
		w.t.Fatalf("lock: %d, name %q", rec.Code, ref)
	}
	return ref
}

// lockedDraft is a draft of caseA whose item M-1 holds value.
func (w *world) lockedDraft(who, value string) (id, ref string) {
	w.t.Helper()
	body := draftOf(w, caseA)
	body["items"] = w.registration(caseOpts{lock: true})["items"]
	id = w.newDraft(who, body)
	return id, w.lockRef(who, id, "M-1", value)
}

func (w *world) signRegistration() prepared {
	w.t.Helper()
	w.json(w.upload(uIO, "application/pdf", []byte("abc"), nil), &stored{}, "upload")
	return w.prepare(uIO, "case.registered", caseA, w.registration(caseOpts{lock: true}))
}

// commitNaming saves p as the page does: it names the draft and the lock secrets that the form holds. A nil
// draft is a page of an older version, which names none.
func (w *world) commitNaming(p prepared, draft map[string]any) *httptest.ResponseRecorder {
	w.t.Helper()
	body := map[string]any{"actions": []any{w.sig(uIO, p)}}
	if draft != nil {
		body["draft"] = draft
	}
	return w.call(uIO, "POST", "/api/actions/commit", body)
}

func named(id, ref string) map[string]any {
	return map[string]any{"id": id, "locks": map[string]any{"M-1": ref}}
}

func (w *world) revealed() string {
	w.t.Helper()
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	w.receive(caseA, "M-1", uAN)
	var out struct{ Secret []byte }
	w.json(w.reveal(uAN, w.prepare(uAN, "secret.revealed", caseA, revealData)), &out, "reveal")
	return string(out.Secret)
}

func (w *world) notSaved(rec *httptest.ResponseRecorder, what string) {
	w.t.Helper()
	w.wantError(rec, http.StatusConflict, "draft_lock", what)
	if !strings.Contains(rec.Body.String(), "M-1") && !strings.Contains(rec.Body.String(), "draft") {
		w.t.Errorf("%s: %q does not say what is wrong", what, rec.Body)
	}
	cases, drafts := w.count(`SELECT count(*) FROM cases`), w.drafts()
	if cases != 0 || drafts == 0 || w.count(`SELECT count(*) FROM item_secrets`) != 0 {
		w.t.Errorf("%s: %d cases, %d drafts: something was saved or removed", what, cases, drafts)
	}
	noSecretIn(w.t, "a refusal", rec.Body.String(), devicePIN)
}

func TestRegister_TakesTheLockSecretOfTheNamedDraftOnly_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	signed, ref := w.lockedDraft(uIO, devicePIN)
	w.advance(1e9)
	newer, _ := w.lockedDraft(uIO, "9999-other")
	var out struct {
		Blocks []savedBlock
		Other  int `json:"other_drafts"`
	}
	w.json(w.commitNaming(w.signRegistration(), named(signed, ref)), &out, "register")
	if out.Other != 1 {
		t.Errorf("the officer is told of %d other drafts, want 1", out.Other)
	}
	if w.drafts() != 1 || w.count(`SELECT count(*) FROM drafts WHERE id = $1`, newer) != 1 {
		t.Error("the other draft of the case is not kept")
	}
	if got := w.revealed(); got != devicePIN {
		t.Errorf("revealed %q, want the PIN of the signed draft", got)
	}
}

func TestRegister_RefusesALockSecretThatTheFormDidNotSave_FR_ITEM_05(t *testing.T) {
	for name, change := range map[string]func(w *world, id string){
		"changed in another tab": func(w *world, id string) { w.lockRef(uIO, id, "M-1", "9999-other") },
		"item removed in another tab": func(w *world, id string) {
			body := draftOf(w, caseA)
			body["items"] = body["items"].([]any)[1:]
			if rec := w.call(uIO, "PUT", "/api/drafts/"+id, body); rec.Code != http.StatusNoContent {
				w.t.Fatalf("save: %d", rec.Code)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id, ref := w.lockedDraft(uIO, devicePIN)
			p := w.signRegistration()
			change(w, id)
			w.notSaved(w.commitNaming(p, named(id, ref)), name)
		})
	}
	t.Run("the draft of another IO", func(t *testing.T) {
		w := newWorld(t)
		theirs, ref := w.lockedDraft(uIO2, devicePIN)
		w.notSaved(w.commitNaming(w.signRegistration(), named(theirs, ref)), "another IO's draft")
	})
	t.Run("the form names no draft", func(t *testing.T) {
		w := newWorld(t)
		w.lockedDraft(uIO, devicePIN)
		w.notSaved(w.commitNaming(w.signRegistration(), map[string]any{"id": ""}), "no draft named")
	})
}

func TestRegister_AnOlderPageNamesNoDraft_FR_ITEM_05(t *testing.T) {
	t.Run("two drafts of the case", func(t *testing.T) {
		w := newWorld(t)
		w.lockedDraft(uIO, devicePIN)
		w.lockedDraft(uIO, "9999-other")
		w.notSaved(w.commitNaming(w.signRegistration(), nil), "two drafts")
	})
	t.Run("the one draft lists another item", func(t *testing.T) {
		w := newWorld(t)
		id, _ := w.lockedDraft(uIO, devicePIN)
		body := draftOf(w, caseA)
		items := w.registration(caseOpts{lock: true})["items"].([]any)
		items[0].(map[string]any)["seal_no"] = "S-9999"
		body["items"] = items
		if rec := w.call(uIO, "PUT", "/api/drafts/"+id, body); rec.Code != http.StatusNoContent {
			t.Fatalf("save: %d", rec.Code)
		}
		w.notSaved(w.commitNaming(w.signRegistration(), nil), "another item")
	})
}

func TestDraft_GivesTheNamesOfTheLockSecretsItHolds_FR_CASE_01(t *testing.T) {
	w := newWorld(t)
	id, ref := w.lockedDraft(uIO, devicePIN)
	var out struct {
		Locks map[string]string `json:"lock_ids"`
	}
	w.get(uIO, "/api/drafts/"+id, "the draft", &out)
	if out.Locks["M-1"] != ref {
		t.Errorf("lock_ids %v, want M-1 %s", out.Locks, ref)
	}
}

// A resubmission names its draft in the same way, and an earlier draft of the case is left alone.
func TestResubmit_TakesTheLockSecretOfTheNamedDraft_FR_ITEM_05_FR_WF_02(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.apply(caseA, "case.rejected", map[string]any{"reason": "Seal photograph missing"}, uLM)
	w.lockedDraft(uIO, "9999-other")
	id, ref := w.lockedDraft(uIO, devicePIN)
	w.json(w.upload(uIO, "application/pdf", []byte("abc"), nil), &stored{}, "upload")
	p := w.prepare(uIO, "case.resubmitted", caseA, w.registration(caseOpts{lock: true}))
	w.saved(w.commitNaming(p, named(id, ref)), 1, "resubmit")
	if w.drafts() != 1 {
		t.Errorf("%d drafts, want the other one kept", w.drafts())
	}
	if got := w.revealed(); got != devicePIN {
		t.Errorf("revealed %q", got)
	}
}
