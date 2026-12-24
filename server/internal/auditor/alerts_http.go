package auditor

// What the main server is told so that the Lab Manager sees alerts in the app (FR-ALR-01, SDS §11).

import (
	"log"
	"net/http"
	"time"
)

const (
	// limit: the Lab Manager's page shows the newest alerts and the first differences of each; the Auditor's own
	// pages show every difference. So the answer stays well under what the main server reads.
	linkListed      = 100
	linkDifferences = 20
)

// linkAlert is an alert as the main server is told of it. The lines of the command log stay here: a logged
// statement can hold anything that an operator typed.
type linkAlert struct {
	No          int64        `json:"no"`
	Time        time.Time    `json:"time"`
	Kind        string       `json:"kind"`
	CaseRef     string       `json:"case_ref"`
	Differences []Difference `json:"differences"`
	More        int          `json:"more_differences,omitempty"`
	Reason      string       `json:"reason"`
}

func (a *Auditor) getAlerts(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	all, err := a.alertViews(r.Context(), noLimit, linkListed)
	if err != nil {
		log.Print(err)
		http.Error(w, "the alerts could not be read", http.StatusInternalServerError)
		return
	}
	out := []linkAlert{}
	for _, v := range all {
		diffs := v.Differences[:min(len(v.Differences), linkDifferences)]
		for i := range diffs {
			diffs[i].Key, diffs[i].Right, diffs[i].Found = cut(diffs[i].Key), cut(diffs[i].Right), cut(diffs[i].Found)
		}
		out = append(out, linkAlert{No: v.No, Time: v.Time, Kind: v.Kind, CaseRef: v.CaseRef, Differences: diffs,
			More: len(v.Differences) - len(diffs), Reason: cut(v.Reason)})
	}
	answerJSON(w, "the alerts", fitting(out, answerBudget))
}
