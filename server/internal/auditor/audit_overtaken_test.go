package auditor_test

// A full check reads the main server first and is written down at its end. A difference that a comparison finds in
// between must not be followed by a row that says the full check, made since, found nothing of it (FR-ALR-04).

import (
	"context"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// checkOvertaken runs a full check that stops after it has read the main server, makes the change, lets one
// comparison find it, and then lets the full check end.
func (s *site) checkOvertaken(t *testing.T, change func()) {
	t.Helper()
	// The audit log is the next thing the full check reads; no comparison reads it.
	stop, err := s.admin.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer stop.Rollback()
	if _, err := stop.Exec(`LOCK TABLE audit_log IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	full := make(chan struct{})
	var fullErr error
	go func() {
		defer close(full)
		_, fullErr = s.aud.Check(context.Background(), s.ro)
	}()
	waits := func(kind string) string {
		return `SELECT EXISTS (SELECT 1 FROM pg_locks l WHERE l.locktype = '` + kind + `' AND NOT l.granted
			AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database()))`
	}
	if !waitFor(t, s.admin, full, waits("relation")) {
		t.Fatalf("the full check did not wait: %v", fullErr)
	}
	change()
	// Compare asks for a full check of its own after a new difference; that one waits for the first, and is
	// given up here.
	ctx, giveUp := context.WithCancel(context.Background())
	defer giveUp()
	quick := make(chan struct{})
	go func() {
		defer close(quick)
		s.aud.Compare(ctx, s.ro)
	}()
	waitFor(t, s.admin, quick, waits("advisory"))
	giveUp()
	<-quick
	if err := stop.Rollback(); err != nil {
		t.Fatal(err)
	}
	<-full
	if fullErr != nil {
		t.Fatalf("Check: %v", fullErr)
	}
}

// refusesRestore fails the test unless the incident of the alert may not be declared restored.
func (s *site) refusesRestore(t *testing.T, alert int64) {
	t.Helper()
	s.writeRecord(t, alert)
	_, err := s.aud.Prepare(context.Background(), alert, "incident.restored", audittest.AU.ID)
	if !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("Prepare incident.restored while the difference is there: %v, want it refused", err)
	}
}

func TestCheck_AFullCheckOvertakenByAFindingDoesNotCountForARelease_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	restore := s.backup(t)
	s.checkOvertaken(t, func() { s.tamper(t, changeSeal, caseA) })
	s.wantHeld(t, caseA)
	alert := s.holds(t)[0].Alert
	s.refusesRestore(t, alert)
	// One incident, one alert: the overtaken check is no match since the alert.
	s.compare(t)
	if got := ofKind(s.alerts(t), auditor.AlertMismatch); len(got) != 1 {
		t.Fatalf("%d alerts of one difference: %+v", len(got), got)
	}
	restore()
	s.clean(t)
	s.check(t)
	s.writeRecord(t, alert)
	s.prepare(t, alert, "incident.restored")
}

// The overtaken check found one difference itself, and not the one that came while it ran.
func TestCheck_AFullCheckWithAFindingOfItsOwnIsOvertakenToo_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.tamper(t, `UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, caseA)
	s.checkOvertaken(t, func() { s.tamper(t, `UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, caseB) })
	s.wantHeld(t, caseA, caseB)
	for _, h := range s.holds(t) {
		if h.CaseRef == caseB {
			s.refusesRestore(t, h.Alert)
		}
	}
}
