package feed

// The Auditor server is the clock (FR-AUD-08, SDS §12). The operating system's time service sets the clocks; here
// the difference is measured and told to the Auditor, which raises the alert.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// CheckClock measures this server's clock minus the Auditor's and has the Auditor record it. The Auditor's time
// is taken to be that of the middle of the question and its answer, so a slow line is not a wrong clock. An error
// wrapping ErrNoAnswer means that the Auditor did not answer.
//
// limit: a line that is slow in one direction only shows as a difference of half the delay.
func (s *Sender) CheckClock(ctx context.Context) (time.Duration, error) {
	fail := func(err error) (time.Duration, error) { return 0, fmt.Errorf("feed: compare the clocks: %w", err) }
	asked := s.now()
	status, body, err := s.ask(ctx, http.MethodGet, "", nil, "clock")
	answered := s.now()
	if err != nil {
		return fail(err)
	}
	var auditor struct {
		Time time.Time `json:"time"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &auditor) != nil || auditor.Time.IsZero() {
		return fail(fmt.Errorf("the Auditor answered status %d without its time: %.300q", status, body))
	}
	difference := asked.Add(answered.Sub(asked) / 2).Sub(auditor.Time)
	report, err := json.Marshal(map[string]int64{"difference_ms": difference.Milliseconds()})
	if err != nil {
		return fail(err)
	}
	status, body, err = s.ask(ctx, http.MethodPost, "", report, "clock")
	if err != nil {
		return fail(err)
	}
	if status != http.StatusNoContent {
		return fail(fmt.Errorf("the Auditor answered status %d: %.300q", status, body))
	}
	s.clock.Store(&clockCheck{answered, difference})
	return difference, nil
}

type clockCheck struct {
	at         time.Time
	difference time.Duration
}

// LastClock is when the Auditor last answered CheckClock and what the difference was. ok is false when it has not
// answered since this Sender was made.
func (s *Sender) LastClock() (at time.Time, difference time.Duration, ok bool) {
	c := s.clock.Load()
	if c == nil {
		return time.Time{}, 0, false
	}
	return c.at, c.difference, true
}
