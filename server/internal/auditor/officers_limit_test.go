package auditor_test

// Anyone who reaches the officers' address can call it, and nothing is removed from the audit log, so the entries
// of calls without a good certificate are limited like those of requests without a session (FR-LOG-01, D-59).

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOfficers_EntriesOfCallsWithoutAGoodCertificateAreLimited_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	door := s.aud.Officers()
	call := func() {
		t.Helper()
		rec := httptest.NewRecorder()
		door.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/releases/318%2F2026?nonce=n", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("a call without a certificate: %d, want 403 as before", rec.Code)
		}
	}
	kinds := func() (got []string) {
		for _, e := range auditLog(t, s.aud) {
			got = append(got, strings.TrimSpace(e.Action+" "+e.Result+" "+e.Target))
		}
		return got
	}
	for range 70 {
		call()
	}
	want := append(slices.Repeat([]string{"GET /releases refused:certificate"}, 60), "audit.limit alert")
	if got := kinds(); !slices.Equal(got, want) {
		t.Fatalf("%d entries, want %d: %q", len(got), len(want), got)
	}
	s.clk.advance(time.Minute)
	call()
	want = append(want, "audit.left_out alert 9 more requests", "GET /releases refused:certificate")
	if got := kinds(); !slices.Equal(got, want) {
		t.Fatalf("%d entries, want %d: %q", len(got), len(want), got)
	}
	if res := s.check(t); inTable(res, "audit_log") {
		t.Fatalf("an honest log: %+v", res.Differences)
	}
}
