package workflow

// The file of a report or a tool log that is about to be given out: to the reviewers of steps 8 and 9 (FR-WF-07,
// FR-WF-10) and, after release, to the IO of the case (FR-AUD-12). Both fail as every other check of a case does:
// the Auditor is told and the refusal is recorded.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// ErrNoFile means that the case has no such report or tool log.
var ErrNoFile = errors.New("workflow: the case has no such file")

// ReleasedReport gives the fingerprint of the released report of one item, after every check of a download
// (CheckDownload). The IO is not checked here: the caller knows whose case it is.
func (g Guard) ReleasedReport(ctx context.Context, caseRef, mark string) ([32]byte, error) {
	var none [32]byte
	c, err := g.ready(ctx, caseRef, rules[actionDownloaded].cases, true)
	if err != nil {
		return none, g.refused(ctx, caseRef, err)
	}
	// The last release counts, as in checkDownload.
	for _, b := range slices.Backward(c.log.Blocks) {
		if b.Content.Action != actionReleased {
			continue
		}
		list, err := parseReleaseList(b.Content.Data)
		if err != nil {
			return none, damaged(b.N, err)
		}
		if sha := list[mark]; sha != nil {
			return *sha, nil
		}
		break
	}
	return none, ErrNoFile
}

// ReviewFile gives the fingerprint of the latest signed report (log false) or tool log (log true) of one item,
// after the check of the case and of the stored file itself. state is the only case state that allows it: the
// review step of the officer who asks.
func (g Guard) ReviewFile(ctx context.Context, caseRef, mark string, log bool, state CaseState) ([32]byte, error) {
	var none [32]byte
	c, err := g.check(ctx, caseRef, true)
	if err == nil {
		switch {
		case c.Held:
			err = fmt.Errorf("%w: case %s", ErrHeld, caseRef)
		case c.state.Case != state:
			err = fmt.Errorf("%w: case %s is not at this review", ErrOutOfOrder, caseRef)
		}
	}
	if err != nil {
		return none, g.refused(ctx, caseRef, err)
	}
	sha, err := latestFile(c.log, mark, log)
	if err != nil {
		return none, err
	}
	if err := g.checkFile(ctx, sha); err != nil {
		return none, g.refused(ctx, caseRef, err)
	}
	return sha, nil
}

// latestFile is the report or tool log that the latest report.signed block naming the item holds.
func latestFile(prior *cases.Log, mark string, log bool) ([32]byte, error) {
	var none [32]byte
	for _, b := range slices.Backward(prior.Blocks) {
		if b.Content.Action != actionReport {
			continue
		}
		var d struct {
			Reports []struct {
				Mark   string          `json:"mark"`
				Report json.RawMessage `json:"report"`
				Log    json.RawMessage `json:"log"`
			} `json:"reports"`
		}
		if err := json.Unmarshal(b.Content.Data, &d); err != nil {
			return none, damaged(b.N, err)
		}
		for _, r := range d.Reports {
			if r.Mark != mark {
				continue
			}
			raw := r.Report
			if log {
				raw = r.Log
			}
			sha, err := cases.ReadHash(raw, "file")
			if err != nil {
				return none, damaged(b.N, err)
			}
			return sha, nil
		}
	}
	return none, ErrNoFile
}
