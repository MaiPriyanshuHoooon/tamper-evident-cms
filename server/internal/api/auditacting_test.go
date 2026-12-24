package api_test

// M10 audit S8 (FR-LOG-01, FR-AUTH-06): the audit log names the role acted in when a case is opened, and records
// the use of the figures.

import (
	"net/http"
	"testing"
)

// opened is the audit entry of one successful GET.
func (w *world) opened(who, path string) map[string]string {
	w.t.Helper()
	w.as(who)
	n := len(w.audit())
	if rec := w.call(who, "GET", path, nil); rec.Code != http.StatusOK {
		w.t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body)
	}
	got := w.audit()[n:]
	if len(got) != 1 {
		w.t.Fatalf("%s as %s: audit entries %v, want one", path, who, got)
	}
	return got[0]
}

func TestAuditLog_OpeningACaseNamesTheRoleActedIn_FR_LOG_01_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	w.toTechReview(caseB, uIO)
	if e := w.opened(uTL, "/api/cases/record"+q(caseB)); e["action"] != "GET /api/cases/record" {
		t.Errorf("own role: action %q", e["action"])
	}
	w.appoint(uAN2, uTL)
	from, _ := w.actingTimes(w.now)
	w.at(from)
	for _, path := range []string{"/api/cases/record", "/api/cases/timeline"} {
		e := w.opened(uAN2, path+q(caseB))
		if e["action"] != "GET "+path+" acting as team_lead" || e["role"] != "analyst" || e["target"] != caseB {
			t.Errorf("acting: action %q, role %q, target %q", e["action"], e["role"], e["target"])
		}
	}
}

func TestAuditLog_TheUseOfTheFiguresIsRecorded_FR_LOG_01_FR_DASH_04(t *testing.T) {
	w := newWorld(t)
	e := w.opened(uLM, "/api/figures?month=2026-12")
	if e["action"] != "GET /api/figures" || e["result"] != "ok" || e["user_id"] != uLM {
		t.Errorf("entry %v", e)
	}
}
