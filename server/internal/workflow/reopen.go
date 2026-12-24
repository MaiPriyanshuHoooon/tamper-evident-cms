package workflow

// A released case reopened for an amended report (FR-WF-16), and what the earlier blocks say of the reports that
// were released.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// parseReopen reads the data of case.reopened: exactly {"items": marks, "reason": text}.
func parseReopen(data json.RawMessage) (marks []string, reason string, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, "", fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", []string{"items", "reason"}, nil)
	if err != nil {
		return nil, "", err
	}
	if marks, err = parseMarks(m["items"]); err != nil {
		return nil, "", err
	}
	reason, err = cases.Text(m["reason"], "reason")
	return marks, reason, err
}

// checkReopen refuses case.reopened unless its data is well formed and every item it names had a report in the
// latest release: an item released as not examined has none to amend.
func checkReopen(c cases.Content, prior *cases.Log) error {
	marks, _, err := parseReopen(c.Data)
	if err != nil {
		return err
	}
	released, err := lastReleased(prior)
	if err != nil {
		return err
	}
	for _, mark := range marks {
		if released[mark] == nil {
			return fmt.Errorf("%w: item %q has no released report", ErrOutOfOrder, mark)
		}
	}
	return checkSelfReview(c, prior)
}

// lastReleased is what the latest report.released block of prior lists; nil when nothing was released.
func lastReleased(prior *cases.Log) (map[string]*[32]byte, error) {
	for _, b := range slices.Backward(prior.Blocks) {
		if b.Content.Action != actionReleased {
			continue
		}
		list, err := parseReleaseList(b.Content.Data)
		if err != nil {
			return nil, damaged(b.N, err)
		}
		return list, nil
	}
	return nil, nil
}

// reopenedMarks are the items of a reopening that is not yet released again.
func reopenedMarks(prior *cases.Log) (marks []string, err error) {
	for _, b := range prior.Blocks {
		switch b.Content.Action {
		case actionReopened:
			if marks, _, err = parseReopen(b.Content.Data); err != nil {
				return nil, damaged(b.N, err)
			}
		case actionReleased:
			marks = nil
		}
	}
	return marks, nil
}

// reportsBeforeReopening are, for each item, the report files that were signed for it before it was last
// reopened. The amended report is none of them.
func reportsBeforeReopening(prior *cases.Log) (map[string]map[[32]byte]bool, error) {
	earlier := map[string]map[[32]byte]bool{}
	since := map[string][][32]byte{} // signed since the last reopening of the item
	for _, b := range prior.Blocks {
		switch b.Content.Action {
		case actionReport:
			_, _, reports, _, err := parseReport(b.Content.Data)
			if err != nil {
				return nil, damaged(b.N, err)
			}
			for mark, sha := range reports {
				since[mark] = append(since[mark], sha)
			}
		case actionReopened:
			marks, _, err := parseReopen(b.Content.Data)
			if err != nil {
				return nil, damaged(b.N, err)
			}
			for _, mark := range marks {
				if earlier[mark] == nil {
					earlier[mark] = map[[32]byte]bool{}
				}
				for _, sha := range since[mark] {
					earlier[mark][sha] = true
				}
				delete(since, mark)
			}
		}
	}
	return earlier, nil
}

// Version is one released report of one item. Changes is what the report says changed; "" for the first.
type Version struct {
	Mark    string
	Number  int // 1 for the first released report of the item
	SHA256  [32]byte
	Changes string
	At      time.Time // of the release that first gave it
}

// Versions lists every report that a release of the case gave, once each, in the order of release and then of the
// item's mark. A report signed and not released is none.
func Versions(blocks []ledger.Block) ([]Version, error) {
	var out []Version
	signed := map[string]Version{} // the latest signed report of each item
	count := map[string]int{}
	last := map[string][32]byte{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", raw.N, err)
		}
		switch b.Content.Action {
		case actionReport:
			_, _, reports, changes, err := parseReport(b.Content.Data)
			if err != nil {
				return nil, damaged(b.N, err)
			}
			for mark, sha := range reports {
				signed[mark] = Version{Mark: mark, SHA256: sha, Changes: changes[mark]}
			}
		case actionReleased:
			list, err := parseReleaseList(b.Content.Data)
			if err != nil {
				return nil, damaged(b.N, err)
			}
			for _, mark := range slices.Sorted(maps.Keys(list)) {
				sha := list[mark]
				if sha == nil || count[mark] > 0 && last[mark] == *sha {
					continue // not examined, or an item that was not reopened
				}
				count[mark], last[mark] = count[mark]+1, *sha
				v := Version{Mark: mark, Number: count[mark], SHA256: *sha, At: b.Envelope.SavedAt}
				if s := signed[mark]; s.SHA256 == *sha {
					v.Changes = s.Changes
				}
				out = append(out, v)
			}
		}
	}
	return out, nil
}
