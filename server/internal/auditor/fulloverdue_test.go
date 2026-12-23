package auditor_test

// An audit log or a ledger can be made so large, or the database so slow, that no full check finishes. Somebody
// must be told (M7 security audit, A3).

import (
	"testing"
	"time"
)

func TestWatch_AlertsWhenNoFullCheckHasFinishedForThreeHours_NFR_AVL(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clk.advance(3*time.Hour + time.Minute)
	until := watch(t, s, s.ro)
	until("the alert", func() bool { return len(ofKind(s.alerts(t), "no_full_check")) == 1 })
	full := func() (n int) {
		if err := s.admin.QueryRow(`SELECT count(*) FROM public.checks WHERE kind = 'full'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	until("a full check", func() bool { return full() > 0 })
	if n := len(ofKind(s.alerts(t), "no_full_check")); n != 1 {
		t.Fatalf("%d alerts for one silence, want 1", n)
	}
}

func TestWatch_NoFullCheckAlertAtANormalStart_NFR_AVL(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clk.advance(3 * time.Hour)
	until := watch(t, s, s.ro)
	until("a full check", func() bool {
		var n int
		if err := s.admin.QueryRow(`SELECT count(*) FROM public.checks WHERE kind = 'full'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n > 0
	})
	if n := len(ofKind(s.alerts(t), "no_full_check")); n != 0 {
		t.Fatalf("%d alerts, want none within three hours of the start", n)
	}
}
