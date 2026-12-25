package api_test

// Q28 (a) (FR-AUTH-06): an absence may start the same day.

import (
	"net/http"
	"testing"
)

func TestActing_AnAbsenceMayStartTodayFromTheConfirmation_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	p := w.prepareUser(uSA, appointment(uAN2, uTL, w.istDate(0), w.istDate(1)))
	w.userSaved(uSA, p)
	if a := w.me(uAN2).Acting; a != nil {
		t.Errorf("before the second person confirms: %+v", a)
	}
	w.userSaved(uLM, w.prepareUser(uLM, confirm(p.ID)))
	if a := w.me(uAN2).Acting; a == nil || a.For != uTL {
		t.Fatalf("after the confirmation: %+v", a)
	}
	if rec := w.assignCall(uAN2, uAN, uAN); rec.Code != http.StatusOK {
		t.Errorf("assign today: %d %s", rec.Code, rec.Body)
	}
}
