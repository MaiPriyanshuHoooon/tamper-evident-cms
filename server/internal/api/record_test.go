package api_test

// What the action screens read (F5.3): GET /api/cases/record, the record of one case as its blocks hold it, and
// an IO's own drafts (GET /api/drafts and /api/drafts/{id}). Roles and other officers are in matrix_test.go.

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

type recordOut struct {
	CaseRef          string `json:"case_ref"`
	Title            string `json:"title"`
	Status           string `json:"status"`
	OnHold           bool   `json:"on_hold"`
	PriorityAsked    string `json:"priority_requested"`
	PriorityReason   string `json:"priority_reason"`
	PriorityApproved string `json:"priority_approved"`
	Returned         []struct{ Mark, Reason string }
	Registration     recordBlock  `json:"registration"`
	Acceptance       *recordBlock `json:"acceptance"`
	Items            []struct {
		Mark, Description, Type, Status, Analyst string
		SealNo                                   string `json:"seal_no"`
		Mine                                     bool
		Report                                   *struct {
			SHA256, Log, Tool, By string
			ToolVersion           string `json:"tool_version"`
		}
	}
}

type recordBlock struct {
	Block int64
	Mine  bool
	Data  json.RawMessage
}

func (w *world) record(who, ref string) (recordOut, string) {
	w.t.Helper()
	var out recordOut
	rec := w.call(who, "GET", "/api/cases/record"+q(ref), nil)
	w.json(rec, &out, "record of "+ref+" for "+who)
	return out, rec.Body.String()
}

func TestRecord_HoldsWhatEachStepIsSignedOn_FR_WF_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	r, body := w.record(uLM, caseA)
	if r.Status != "submitted" || r.PriorityAsked != "urgent" || r.PriorityReason != "Suspect is in custody" || r.Acceptance != nil || r.PriorityApproved != "" {
		t.Errorf("a submitted case: %+v", r)
	}
	if len(r.Items) != 2 || r.Items[0].Mark != "M-1" || r.Items[0].SealNo != "S-1001" || r.Items[0].Type != "mobile" {
		t.Errorf("items %+v", r.Items)
	}
	// The data is what the IO signed: the documents and the condition at seizure among it.
	for _, want := range []string{"Request letter.pdf", "condition_seized", `"case"`} {
		if !strings.Contains(string(r.Registration.Data), want) {
			t.Errorf("the registration lacks %q", want)
		}
	}
	if r.Registration.Mine || !strings.Contains(body, `"returned":[]`) {
		t.Errorf("mine %v: %s", r.Registration.Mine, body)
	}

	w.accept(caseA, "critical")
	w.assign(caseA, uAN, uAN2)
	w.receive(caseA, "M-1", uAN)
	w.apply(caseA, "record.corrected", map[string]any{"block": r.Registration.Block, "reason": "Typing error",
		"changes": []any{map[string]any{"field": "offence", "value": "Forgery"}}}, uIO)
	r, _ = w.record(uIO, caseA)
	if r.PriorityApproved != "critical" || r.Title != "Forgery" || !strings.Contains(string(r.Registration.Data), `"Forgery"`) {
		t.Errorf("after a correction the current value counts: %+v", r)
	}
	if !r.Registration.Mine || r.Acceptance == nil || r.Acceptance.Mine {
		t.Errorf("each officer is told which block he or she signed: %+v %+v", r.Registration, r.Acceptance)
	}
	if lm, _ := w.record(uLM, caseA); !lm.Acceptance.Mine || lm.Registration.Mine {
		t.Error("the Lab Manager signed the acceptance only")
	}
	an, _ := w.record(uAN, caseA)
	if !an.Items[0].Mine || an.Items[1].Mine || an.Items[0].Status != "received" || an.Items[1].Analyst != "Analyst Das" {
		t.Errorf("the analyst's own items: %+v", an.Items)
	}
}

func TestRecord_NamesTheSignedReportAndTheReasonOfAReturn_FR_WF_07(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	r, _ := w.record(uLM, caseA)
	rep := r.Items[0].Report
	if r.Status != "final_review" || rep == nil || rep.SHA256 != shaReport || rep.Log != shaABCD || rep.Tool != "Cellebrite" || rep.ToolVersion != "7.6" || rep.By != "Analyst Rao" {
		t.Fatalf("report %+v of %+v", rep, r.Items[0])
	}
	w.apply(caseA, "final.returned", map[string]any{"items": []any{"M-2"},
		"reasons": []any{map[string]any{"mark": "M-2", "reason": "Times are not in IST"}}}, uLM)
	r, _ = w.record(uAN, caseA)
	if len(r.Returned) != 1 || r.Returned[0].Mark != "M-2" || r.Returned[0].Reason != "Times are not in IST" {
		t.Errorf("returned %+v", r.Returned)
	}
}

func TestRecord_ARejectedCaseShowsWhy_AndAChangedRowIsNotShown_FR_AUD_05(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.apply(caseA, "case.rejected", map[string]any{"reason": "Seal photograph missing"}, uLM)
	r, _ := w.record(uIO, caseA)
	if r.Status != "rejected" || len(r.Returned) != 1 || r.Returned[0].Mark != "" || r.Returned[0].Reason != "Seal photograph missing" {
		t.Errorf("rejected %+v", r)
	}
	if _, err := w.super.Exec(`UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, caseA); err != nil {
		t.Fatal(err)
	}
	w.wantError(w.call(uIO, "GET", "/api/cases/record"+q(caseA), nil), http.StatusConflict, "check_failed", "a changed row")
}

func TestDrafts_TheOwnerReadsThemAndNeverASecret_FR_CASE_01_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	id := w.newDraft(uIO, draftOf(w, caseA))
	if w.lock(uIO, id, "M-1", devicePIN) != http.StatusNoContent {
		t.Fatal("lock")
	}
	theirs := w.newDraft(uIO2, draftOf(w, caseB))

	var list struct {
		Drafts []struct {
			ID      string `json:"id"`
			CaseRef string `json:"case_ref"`
			SavedAt string `json:"saved_at"`
		}
	}
	rec := w.call(uIO, "GET", "/api/drafts", nil)
	w.json(rec, &list, "the list")
	if len(list.Drafts) != 1 || list.Drafts[0].ID != id || list.Drafts[0].CaseRef != caseA || list.Drafts[0].SavedAt == "" {
		t.Fatalf("own drafts only: %+v", list.Drafts)
	}
	var one struct {
		ID        string          `json:"id"`
		CaseRef   string          `json:"case_ref"`
		Case      json.RawMessage `json:"case"`
		Documents []struct{ Name string }
		Items     []struct{ Mark string }
		Locked    []string
	}
	rec = w.call(uIO, "GET", "/api/drafts/"+id, nil)
	w.json(rec, &one, "the draft")
	if one.ID != id || one.CaseRef != caseA || len(one.Items) != 2 || len(one.Documents) != 1 || !slices.Equal(one.Locked, []string{"M-1"}) || len(one.Case) == 0 {
		t.Errorf("draft %+v", one)
	}
	noSecretIn(t, "a draft read back", rec.Body.String(), devicePIN)
	for _, word := range []string{"nonce", "ciphertext", "key_id"} {
		if strings.Contains(rec.Body.String(), word) {
			t.Errorf("the answer holds the sealed secret (%q)", word)
		}
	}

	other := w.call(uIO, "GET", "/api/drafts/"+theirs, nil)
	none := w.call(uIO, "GET", "/api/drafts/00000000000000000000000000000000", nil)
	w.wantError(other, http.StatusNotFound, "not_found", "another IO's draft")
	if other.Body.String() != none.Body.String() {
		t.Errorf("another's %q, unknown %q", other.Body, none.Body)
	}
	empty := w.call(uIO2, "GET", "/api/drafts/"+theirs, nil)
	if !strings.Contains(empty.Body.String(), `"locked":[]`) {
		t.Errorf("no lock is an empty list: %s", empty.Body)
	}
}

func TestReceive_GivesTheRegisteredFingerprintOfAnUploadedFile_FR_WF_05(t *testing.T) {
	w := newWorld(t)
	data := w.registration(caseOpts{})
	items := data["items"].([]any)
	up := items[1].(map[string]any)
	up["type"] = "digital_files"
	delete(up, "make")
	delete(up, "model")
	delete(up, "serial_no")
	data["documents"] = append(data["documents"].([]any),
		map[string]any{"kind": "other", "name": "clips.mp4", "sha256": shaABCD, "alg": "SHA-256", "mark": "M-2"})
	w.registerData(caseA, uIO, data)
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	var out struct {
		Items []struct {
			Mark   string
			Upload bool
			SHA256 string `json:"sha256"`
		}
	}
	w.json(w.call(uAN, "GET", "/api/cases/receive"+q(caseA), nil), &out, "receive")
	if len(out.Items) != 2 || out.Items[0].SHA256 != "" || !out.Items[1].Upload || out.Items[1].SHA256 != shaABCD {
		t.Errorf("items %+v", out.Items)
	}
}

func TestDashboard_TeamLeadSeesTheCasesWaitingForReview_FR_WF_07(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	var out struct {
		Review []struct {
			CaseRef string `json:"case_ref"`
			Title   string
		}
	}
	body := w.call(uTL, "GET", "/api/dashboard", nil)
	w.json(body, &out, "before")
	if len(out.Review) != 0 || !strings.Contains(body.Body.String(), `"review":[]`) {
		t.Errorf("nothing to review yet: %s", body.Body)
	}
	w.examine(caseA, "M-1", uAN)
	w.examine(caseA, "M-2", uAN)
	w.json(w.call(uTL, "GET", "/api/dashboard", nil), &out, "after")
	if len(out.Review) != 1 || out.Review[0].CaseRef != caseA || out.Review[0].Title != offenceA {
		t.Errorf("review %+v", out.Review)
	}
}

// registerData registers a case with the data given.
func (w *world) registerData(ref, io string, data map[string]any) {
	w.t.Helper()
	if _, err := cases.Register(w.ctx, w.app, w.signed(ref, "case.registered", data, io), w.now, w.roots, w.lists); err != nil {
		w.t.Fatalf("register %s: %v", ref, err)
	}
}

// An analyst named only for re-sealing is not in the working row of the item; the ledger says whose it is (FR-WF-18).
func TestRecord_TheAnalystNamedForResealingHasTheItem_FR_WF_18(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.apply(caseA, "item.reseal_assigned", map[string]any{"items": []any{"M-1"}, "analyst": uAN2,
		"reasons": []any{map[string]any{"mark": "M-1", "reason": "Analyst on leave"}}}, uTL)
	r, _ := w.record(uAN2, caseA)
	if !r.Items[0].Mine || r.Items[1].Mine || r.Items[0].Analyst != "Analyst Das" {
		t.Errorf("items %+v", r.Items)
	}
}

// Whom an action of several signers may name: another IO for the Lab Manager, a Lab Manager for the IO, and
// nobody for the others (FR-WF-09, FR-WF-18, FR-LED-05).
func TestRecord_ListsTheOfficersAnActionMayName_FR_WF_09(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	named := func(who string) []string {
		var out struct {
			Officers []struct {
				UserID string `json:"user_id"`
				Name   string `json:"name"`
			} `json:"officers"`
		}
		w.json(w.call(who, "GET", "/api/cases/record"+q(caseA), nil), &out, "record for "+who)
		ids := []string{}
		for _, o := range out.Officers {
			if o.Name == "" {
				t.Errorf("officer %s has no name", o.UserID)
			}
			ids = append(ids, o.UserID)
		}
		return ids
	}
	if got := named(uLM); !slices.Contains(got, uIO2) || slices.Contains(got, uIO) || slices.Contains(got, uAN) {
		t.Errorf("for the Lab Manager: %v", got)
	}
	if got := named(uIO); !slices.Contains(got, uLM) || slices.Contains(got, uIO2) {
		t.Errorf("for the IO: %v", got)
	}
	if got := named(uTL); len(got) != 0 {
		t.Errorf("for the Team Lead: %v", got)
	}
}

// The Team Lead changes the analyst of a case from the list of cases whose items have one (FR-WF-04).
func TestDashboard_TeamLeadListsCasesWhoseAnalystCanChange_FR_WF_04(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	refs := func() []string {
		var out struct {
			Reassign []struct {
				CaseRef string `json:"case_ref"`
				Title   string `json:"title"`
			} `json:"reassign"`
		}
		w.json(w.call(uTL, "GET", "/api/dashboard", nil), &out, "dashboard")
		list := []string{}
		for _, c := range out.Reassign {
			list = append(list, c.CaseRef)
		}
		return list
	}
	if got := refs(); len(got) != 0 {
		t.Errorf("before assignment: %v", got)
	}
	w.assign(caseA, uAN, uAN2)
	if got := refs(); !slices.Equal(got, []string{caseA}) {
		t.Errorf("after assignment: %v", got)
	}
}
