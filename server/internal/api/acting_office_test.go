package api_test

// Q28 (d) (FR-AUTH-06, FR-LED-05): the Lab Manager corrects an acceptance that an acting officer signed, after the
// dates.

import (
	"net/http"
	"strings"
	"testing"
)

func TestActing_TheLabManagersPageOffersTheCorrectionAfterTheDates_FR_AUTH_06_FR_LED_05(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.appoint(uTL, uLM)
	_, until := w.during()
	accepted := acceptance("urgent", shaABC)
	accepted["checks"].(map[string]any)["notes"] = "Seals see"
	accept := w.prepare(uTL, "case.accepted", caseA, accepted)
	w.saved(w.commit(uTL, w.sig(uTL, accept)), 1, "accept as acting Lab Manager")
	n := int64(w.count(`SELECT max(n) FROM ledger_blocks WHERE case_ref = $1`, caseA))
	notes := map[string]any{"block": n, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "notes", "value": "Seals seen"}}}

	offered := func(when string) bool {
		t.Helper()
		var record struct {
			Acceptance struct {
				Mine       bool `json:"mine"`
				MayCorrect bool `json:"may_correct"`
			} `json:"acceptance"`
		}
		w.get(uLM, "/api/cases/record"+q(caseA), when, &record)
		if record.Acceptance.Mine {
			t.Errorf("%s: the page says the Lab Manager signed it", when)
		}
		return record.Acceptance.MayCorrect
	}
	if offered("during") {
		t.Error("during the dates: the correction is offered")
	}
	w.wantError(w.tryPrepare(uLM, "record.corrected", caseA, notes), http.StatusUnprocessableEntity, "signature", "during the dates")

	w.at(until)
	if !offered("after") {
		t.Error("after the dates: the correction is not offered")
	}
	p := w.prepare(uLM, "record.corrected", caseA, notes)
	w.saved(w.commit(uLM, w.sig(uLM, p)), 1, "the Lab Manager corrects")
	body := w.call(uLM, "GET", "/api/cases/timeline"+q(caseA), nil).Body.String()
	for _, want := range []string{"Seals see", "Seals seen", "Typing mistake"} {
		if !strings.Contains(body, want) {
			t.Errorf("the timeline does not show %q", want)
		}
	}
}
