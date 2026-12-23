package feed

// The alerts, as the Lab Manager is shown them (FR-ALR-01).

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Alert is one alert of the Auditor server. The main server passes the differences to the page and does not
// read them.
type Alert struct {
	No          int64           `json:"no"`
	Time        time.Time       `json:"time"`
	Kind        string          `json:"kind"`
	CaseRef     string          `json:"case_ref"`
	Differences json.RawMessage `json:"differences"`
	More        int             `json:"more_differences,omitempty"`
	Reason      string          `json:"reason"`
}

// Alerts asks for the newest alerts.
func (s *Sender) Alerts(ctx context.Context) ([]Alert, error) {
	var out []Alert
	if err := s.get(ctx, &out, "alerts"); err != nil {
		return nil, fmt.Errorf("feed: alerts: %w", err)
	}
	return out, nil
}
