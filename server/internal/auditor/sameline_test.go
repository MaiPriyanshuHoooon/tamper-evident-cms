package auditor_test

// Finding M5 of the security audit of M9: a line posted beforehand does not hide the real line of the same session
// and number.

import (
	"net/http"
	"strings"
	"testing"
)

func TestM5_ALineThatArrivesAgainWithOtherContentIsAlerted_FR_ALR_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	post := func(body string) {
		t.Helper()
		if code := s.call(t, "/dblog", body, true); code != http.StatusNoContent {
			t.Fatalf("POST /dblog: %d", code)
		}
	}
	real := byHandRecord("h.1", 1)
	harmless := strings.Replace(real, "UPDATE items SET seal_no = 'S-9999'", "SELECT 1", 1)
	post(harmless)
	post(harmless)
	if n := s.countRows(t, `alerts WHERE kind = 'log'`); n != 0 {
		t.Fatalf("%d alerts for a line sent twice", n)
	}
	post(real)
	post(real) // said once
	if n := s.countRows(t, `alerts WHERE kind = 'log' AND reason LIKE '%line 1 of session h.1%UPDATE items%'`); n != 1 {
		t.Fatalf("%d alerts, want one that names the line and what arrived", n)
	}
	if n := s.countRows(t, `db_log WHERE session = 'h.1' AND command LIKE 'SELECT%'`); n != 1 {
		t.Errorf("the line that was kept is changed")
	}
	if n := s.countRows(t, `alerts WHERE reason LIKE '%S-9999%'`); n != 0 {
		t.Error("a value of the command is in an alert")
	}
}
