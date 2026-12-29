package api_test

// POST /api/drafts, PUT /api/drafts/{id} and PUT .../items/{mark}/lock
// (FR-CASE-01, FR-ITEM-05, D-35, SDS 9): only the owner; a draft is not
// evidence; the lock secret goes in, is encrypted and never comes back.
//
// "Goes in once" is read as: in one direction only. The IO may replace it while
// the case is a draft; no answer ever holds it.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func (w *world) lock(who, draft, mark, value string) int {
	w.t.Helper()
	rec := w.call(who, "PUT", "/api/drafts/"+draft+"/items/"+mark+"/lock", map[string]any{"kind": "pin", "value": value})
	noSecretIn(w.t, "the answer to a lock PIN", rec.Body.String(), value)
	return rec.Code
}

func (w *world) drafts() int { return w.count(`SELECT count(*) FROM drafts`) }

func TestDraft_IsNotEvidenceAndMayBeIncomplete_FR_CASE_01(t *testing.T) {
	w := newWorld(t)
	blocks, cases := w.blocks(), w.count(`SELECT count(*) FROM cases`)
	id := w.newDraft(uIO, map[string]any{"case_ref": "", "case": map[string]any{}, "documents": []any{}, "items": []any{}})
	if rec := w.call(uIO, "PUT", "/api/drafts/"+id, draftOf(w, caseA)); rec.Code != http.StatusNoContent {
		t.Fatalf("save: %d %q", rec.Code, rec.Body)
	}
	if other := w.newDraft(uIO, draftOf(w, caseB)); other == id {
		t.Error("two drafts have one ID")
	}
	if w.blocks() != blocks || w.count(`SELECT count(*) FROM cases`) != cases {
		t.Error("a draft wrote to the ledger or to the case tables")
	}
}

// Each step of New case hears what the signature would refuse, so no officer is sent back from the last step.
func TestDraft_CheckRefusesWhatTheSignatureWould_FR_CASE_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO2, caseOpts{})
	w.json(w.upload(uIO, "application/pdf", []byte("abc"), nil), &stored{}, "upload") // the file that the form names
	blocks := w.blocks()
	check := func(ref string, items bool, change func(c, item map[string]any)) *httptest.ResponseRecorder {
		t.Helper()
		body := draftOf(w, ref)
		change(body["case"].(map[string]any), body["items"].([]any)[0].(map[string]any))
		if !items {
			delete(body, "items")
		}
		return w.call(uIO, "POST", "/api/drafts/check", body)
	}
	asIs := func(_, _ map[string]any) {}
	noUnit := func(c, _ map[string]any) { c["unit"] = "-" }
	badSeal := func(_, item map[string]any) { item["seal_no"] = "S 1" }
	for _, items := range []bool{false, true} {
		if rec := check(caseB, items, asIs); rec.Code != http.StatusOK {
			t.Errorf("a right form, items %v: %d %q", items, rec.Code, rec.Body)
		}
		w.wantError(check(caseA, items, asIs), http.StatusConflict, "case_exists", "a reference that a case has")
		w.wantError(check("0/2026", items, asIs), http.StatusUnprocessableEntity, "invalid", "a reference of another form")
		w.wantError(check(caseB, items, noUnit), http.StatusUnprocessableEntity, "invalid", "a unit of one sign")
	}
	if rec := check(caseB, false, badSeal); rec.Code != http.StatusOK {
		t.Errorf("the items are not judged with the case details: %d %q", rec.Code, rec.Body)
	}
	if rec := check(caseB, true, badSeal); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Seal number") {
		t.Errorf("a wrong seal number: %d %q", rec.Code, rec.Body)
	}
	if w.blocks() != blocks || w.drafts() != 0 {
		t.Error("the check saved something")
	}
}

func TestDraft_OnlyItsOwnerMayTouchIt_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	id := w.newDraft(uIO, draftOf(w, caseA))
	theirs := w.call(uIO2, "PUT", "/api/drafts/"+id, draftOf(w, caseB))
	none := w.call(uIO2, "PUT", "/api/drafts/00000000000000000000000000000000", draftOf(w, caseB))
	w.wantError(theirs, http.StatusNotFound, "not_found", "another's draft")
	if theirs.Body.String() != none.Body.String() {
		t.Errorf("another's %q, unknown %q", theirs.Body, none.Body)
	}
	if w.lock(uIO2, id, "M-1", devicePIN) != http.StatusNotFound {
		t.Error("another IO set a lock PIN")
	}
	w.noPlaintext(devicePIN)
}

func TestDraft_TheLockSecretIsEncryptedAndNeverComesBack_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	log := captureLog(t)
	id := w.newDraft(uIO, draftOf(w, caseA))
	if code := w.lock(uIO, id, "M-1", devicePIN); code != http.StatusNoContent {
		t.Fatalf("lock: %d", code)
	}
	if code := w.lock(uIO, id, "M-1", devicePIN); code != http.StatusNoContent {
		t.Errorf("sent again: %d", code)
	}
	if code := w.lock(uIO, id, "M-9", devicePIN); code != http.StatusNotFound {
		t.Errorf("a mark that the draft does not have: %d", code)
	}
	for name, v := range map[string]string{"empty": "", "too long": strings.Repeat("9", 257)} {
		rec := w.call(uIO, "PUT", "/api/drafts/"+id+"/items/M-1/lock", map[string]any{"kind": "pin", "value": v})
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s value: %d", name, rec.Code)
		}
		if v != "" {
			noSecretIn(t, "a refusal", rec.Body.String(), v)
		}
	}
	// A request the server cannot read must not be quoted back.
	rec := w.call(uIO, "PUT", "/api/drafts/"+id+"/items/M-1/lock", []byte(`{"kind":"pin","value":"`+devicePIN+`",`))
	w.wantError(rec, http.StatusBadRequest, "bad_request", "broken body")
	noSecretIn(t, "a refusal", rec.Body.String(), devicePIN)
	// Saving the draft again does not put it anywhere in clear.
	if rec := w.call(uIO, "PUT", "/api/drafts/"+id, draftOf(w, caseA)); rec.Code != http.StatusNoContent {
		t.Fatalf("save: %d", rec.Code)
	}
	noSecretIn(t, "the server's log", log.String(), devicePIN)
	w.noPlaintext(devicePIN)
}

func TestDraft_RegisteringTheCaseDeletesItAndMovesTheLockSecret_D_35(t *testing.T) {
	w := newWorld(t)
	mine := w.newDraft(uIO, draftOf(w, caseA))
	if w.lock(uIO, mine, "M-1", devicePIN) != http.StatusNoContent {
		t.Fatal("lock")
	}
	other := w.newDraft(uIO2, draftOf(w, caseA))
	elsewhere := w.newDraft(uIO, draftOf(w, caseB))
	data := w.registration(caseOpts{lock: true})
	// The IO uploads the file that the registration names (SHA-256 of "abc").
	w.json(w.upload(uIO, "application/pdf", []byte("abc"), nil), &stored{}, "upload")

	// A commit that is refused keeps the draft.
	p := w.prepare(uIO, "case.registered", caseA, data)
	bad := w.sig(uIO, p)
	bad["signature"] = w.signature(uTL, p.Content)
	w.wantError(w.commit(uIO, bad), http.StatusUnprocessableEntity, "signature", "a wrong signature")
	if w.drafts() != 3 {
		t.Fatalf("%d drafts after a refusal", w.drafts())
	}

	w.saved(w.commit(uIO, w.sig(uIO, p)), 1, "register")
	if w.drafts() != 2 {
		t.Errorf("%d drafts, want the one of the registered case gone", w.drafts())
	}
	for name, c := range map[string]struct{ who, id string }{"another IO's draft": {uIO2, other}, "another case": {uIO, elsewhere}} {
		if rec := w.call(c.who, "PUT", "/api/drafts/"+c.id, draftOf(w, caseB)); rec.Code != http.StatusNoContent {
			t.Errorf("%s is gone: %d", name, rec.Code)
		}
	}
	w.wantError(w.call(uIO, "PUT", "/api/drafts/"+mine, draftOf(w, caseA)), http.StatusNotFound, "not_found", "the registered draft")
	w.noPlaintext(devicePIN)

	// The analyst gets the secret that the IO typed.
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	w.receive(caseA, "M-1", uAN)
	var out struct{ Secret []byte }
	w.json(w.reveal(uAN, w.prepare(uAN, "secret.revealed", caseA, revealData)), &out, "reveal")
	if string(out.Secret) != devicePIN {
		t.Errorf("revealed %q", out.Secret)
	}
}
