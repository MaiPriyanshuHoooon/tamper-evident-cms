package workflow

// The Lab Manager's figures of a month (FR-DASH-04), worked out from the blocks alone: how long a case took to
// its first release, how long it stayed at each step, and which units had cases sent back.

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Figures are the figures of one month. Averages are whole seconds, rounded down.
type Figures struct {
	Turnaround struct {
		Cases   int   `json:"cases"`
		Average int64 `json:"average_seconds"`
	} `json:"turnaround"`
	Steps      []StepFigure     `json:"steps"`
	Rejections []UnitRejections `json:"rejections"`
}

// StepFigure is the stays in one state that ended in the month.
type StepFigure struct {
	State   CaseState `json:"state"`
	Count   int       `json:"count"`
	Average int64     `json:"average_seconds"`
}

// UnitRejections are the cases of one unit that were sent back in the month.
type UnitRejections struct {
	Unit  string         `json:"unit"`
	Count int            `json:"count"`
	Cases []RejectedCase `json:"cases"`
}

// RejectedCase is one case.rejected block.
type RejectedCase struct {
	CaseRef string `json:"case_ref"`
	Reason  string `json:"reason"`
	At      string `json:"at"`
	block   int64
}

// stepStates are the states a case can stay in while there is work to do. A case that was sent back is with its
// unit, and a closed case is finished.
var stepStates = []CaseState{CaseSubmitted, CaseAccepted, CaseAssigned, CaseInExamination, CaseTechReview,
	CaseFinalReview, CaseReleased, CaseResealed}

// MonthFigures works out the figures of the time from "from" up to "to". blocks holds every block of each case
// that has one in that time, the blocks of one case in case order; other cases add nothing. A block that cannot
// be read or replayed is damaged.
func MonthFigures(blocks []ledger.Block, from, to time.Time) (Figures, error) {
	type progress struct {
		state            State
		since, submitted time.Time
		unit             string
		released         bool
	}
	var out Figures
	var turnaround time.Duration
	stays := map[CaseState][]time.Duration{}
	rejected := map[string][]RejectedCase{}
	byCase := map[string]*progress{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return Figures{}, damaged(raw.N, err)
		}
		c := byCase[b.CaseRef]
		if c == nil {
			c = &progress{}
			byCase[b.CaseRef] = c
		}
		before := c.state.Case
		if c.state, _, err = advance(c.state, b); err != nil {
			return Figures{}, damaged(raw.N, err)
		}
		saved := b.Envelope.SavedAt
		counts := !saved.Before(from) && saved.Before(to)
		var d struct {
			Case   struct{ Unit string }
			Reason string
		}
		switch b.Content.Action {
		case actionRegistered, actionResubmitted:
			if err := json.Unmarshal(b.Content.Data, &d); err != nil {
				return Figures{}, damaged(raw.N, err)
			}
			c.submitted, c.unit = saved, d.Case.Unit
		case actionRejected:
			if err := json.Unmarshal(b.Content.Data, &d); err != nil {
				return Figures{}, damaged(raw.N, err)
			}
			if counts {
				rejected[c.unit] = append(rejected[c.unit],
					RejectedCase{CaseRef: b.CaseRef, Reason: d.Reason, At: saved.UTC().Format(time.RFC3339), block: b.N})
			}
		case actionReleased:
			// The first release only: a case reopened for an amended report is not counted again.
			if !c.released && counts {
				out.Turnaround.Cases++
				turnaround += saved.Sub(c.submitted)
			}
			c.released = true
		}
		if c.state.Case == before {
			continue
		}
		if counts && slices.Contains(stepStates, before) {
			stays[before] = append(stays[before], saved.Sub(c.since))
		}
		c.since = saved
	}

	average := func(total time.Duration, n int) int64 {
		if n == 0 {
			return 0
		}
		return int64(total/time.Second) / int64(n)
	}
	out.Turnaround.Average = average(turnaround, out.Turnaround.Cases)
	for _, state := range stepStates {
		var total time.Duration
		for _, d := range stays[state] {
			total += d
		}
		out.Steps = append(out.Steps, StepFigure{state, len(stays[state]), average(total, len(stays[state]))})
	}
	out.Rejections = []UnitRejections{}
	for unit, list := range rejected {
		slices.SortFunc(list, func(a, b RejectedCase) int { return int(a.block - b.block) })
		out.Rejections = append(out.Rejections, UnitRejections{unit, len(list), list})
	}
	slices.SortFunc(out.Rejections, func(a, b UnitRejections) int { return strings.Compare(a.Unit, b.Unit) })
	return out, nil
}
