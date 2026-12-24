package api_test

// F11.1 (FR-RET-02): the retention period of a case is shown and is in the block. The rules are in
// workflow/retention_test.go; here is what the pages are given.
//
// INTERFACE UNDER TEST (no new address: case.retention_set goes through prepare and commit, Lab Manager only)
//
//	GET /api/cases/record     "retention": {"keep_until": "YYYY-MM-DD", "reason"}, the latest; absent while unset
//	GET /api/cases/timeline   the case.retention_set step has "reason"

import "testing"

const retentionWhy = "Retention rule of the laboratory for this class of case."

func TestRetention_ThePeriodIsSignedShownAndOnTheTimeline_FR_RET_02(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	type record struct {
		Retention *struct {
			KeepUntil string `json:"keep_until"`
			Reason    string
		}
	}
	read := func(who string) (r record) {
		w.get(who, "/api/cases/record"+q(caseA), "record", &r)
		return r
	}
	if r := read(uLM); r.Retention != nil {
		t.Errorf("a period that nobody set: %+v", r.Retention)
	}

	data := map[string]any{"keep_until": "2036-12-31", "reason": retentionWhy}
	w.wantError(w.tryPrepare(uTL, "case.retention_set", caseA, data), 403, "not_allowed", "a Team Lead")
	p := w.prepare(uLM, "case.retention_set", caseA, data)
	if rec := w.commit(uLM, w.sig(uLM, p)); rec.Code != 200 {
		t.Fatalf("commit: %d %s", rec.Code, rec.Body)
	}
	for _, who := range []string{uLM, uIO, uTL} {
		if r := read(who); r.Retention == nil || r.Retention.KeepUntil != "2036-12-31" || r.Retention.Reason != retentionWhy {
			t.Errorf("record for %s: %+v", who, r.Retention)
		}
	}
	var tl struct {
		Steps []struct{ Action, Reason string }
	}
	w.get(uLM, "/api/cases/timeline"+q(caseA), "timeline", &tl)
	if last := tl.Steps[len(tl.Steps)-1]; last.Action != "Retention period set" || last.Reason != retentionWhy {
		t.Errorf("last step: %+v", last)
	}
}
