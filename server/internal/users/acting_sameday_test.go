package users_test

// Q28 (a) (FR-AUTH-06, ADR-035): an absence may start the same day. The only time before the proposal that an
// appointment may name is the start of that day in India, which is what the pages send for "today".

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestActing_TheFirstDayMayBeTheDayOfTheProposalAndNoEarlier_FR_AUTH_06(t *testing.T) {
	e := actingEnv(t)
	// t0 is 14:30 in India on 15 December, so that day began at 18:30 UTC on the 14th.
	today := time.Date(2026, 12, 14, 18, 30, 0, 0, time.UTC)
	from := func(at time.Time) map[string]any {
		return actingData("u-an", "u-tl2", auth.TeamLead, at, actUntil)
	}
	e.refusedBlock("acting.proposed", saActor, from(today.AddDate(0, 0, -1)), t0, "the day before")
	e.refusedBlock("acting.proposed", saActor, from(today.Add(-time.Second)), t0, "one second before today")
	e.refusedBlock("acting.proposed", saActor, from(today.Add(time.Second)), t0, "a time of today that has passed")
	e.appoint(lm, from(today))
}
