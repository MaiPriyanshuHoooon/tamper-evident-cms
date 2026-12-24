package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

const actionReport = "report.signed"

var (
	reportKeys      = []string{"items", "reports"}
	reportEntryKeys = []string{"mark", "report", "log", "tool", "tool_version"}
)

// checkReport refuses the data of report.signed (FR-WF-06) unless it is exactly
// {"items": marks, "reports": [{"mark", "report", "log", "tool", "tool_version"}, ...]} with one entry for each
// mark, a report file and a different log file, a non-blank tool and version, and the analyst of every item as the actor. The report file and the log
// file of every entry must be stored files. The entry of a reopened item has also "changes", a text that says what
// changed, and a report file that no report.signed block of the case named, as report or log, before the
// reopening (FR-WF-16); no other entry has "changes". No log file is a report of before the reopening. The order is: shape (ErrInvalid), analyst (ErrNotAssigned), the amendment (ErrInvalid), stored files
// (ErrInvalid). cur and prior are the state and the blocks of the case before this one. Apply and Rebuild both
// call it.
func checkReport(ctx context.Context, files fileStore, c cases.Content, cur State, prior *cases.Log) error {
	marks, named, reports, changes, err := parseReport(c.Data)
	if err != nil {
		return err
	}
	if err := checkAnalyst(c.Actor, marks, prior); err != nil {
		return err
	}
	var oldReports, oldFiles map[[32]byte]bool // read once, and only for a reopened item
	for _, mark := range marks {
		_, again := cur.Reopened[mark]
		if _, said := changes[mark]; said != again {
			return fmt.Errorf("%w: item %q: what changed is stated exactly in a report of a reopened item", ErrInvalid, mark)
		}
		if !again {
			continue
		}
		if oldFiles == nil {
			if oldReports, oldFiles, err = filesBeforeReopening(prior); err != nil {
				return err
			}
		}
		if oldFiles[reports[mark]] {
			return fmt.Errorf("%w: item %q: the report file was signed before the reopening", ErrInvalid, mark)
		}
	}
	// limit: a tool log may be named again as a log; only an earlier report is refused in its place (M10 audit S1).
	for _, f := range named {
		if oldReports[f.SHA256] {
			return fmt.Errorf("%w: a file of the report is a report that was signed before the reopening", ErrInvalid)
		}
	}
	return invalid(files.check(ctx, named))
}

// parseReport reads the data of report.signed and returns the marks, the report and log files named, the report
// file of each mark and, for the marks that state it, what changed.
func parseReport(data json.RawMessage) (marks []string, files []cases.Document, reports map[string][32]byte,
	changes map[string]string, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, nil, nil, nil, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", reportKeys, nil)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if marks, err = parseMarks(m["items"]); err != nil {
		return nil, nil, nil, nil, err
	}
	elems, err := cases.ReadList(m["reports"], "reports")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if len(elems) != len(marks) {
		return nil, nil, nil, nil, fmt.Errorf("%w: reports needs exactly one report for each item", ErrInvalid)
	}
	seen := map[string]bool{}
	reports = make(map[string][32]byte, len(elems))
	changes = map[string]string{}
	for i, el := range elems {
		name := fmt.Sprintf("reports[%d]", i)
		r, err := cases.ReadObject(el, name, reportEntryKeys, []string{"changes"})
		if err != nil {
			return nil, nil, nil, nil, err
		}
		mark, err := cases.Text(r["mark"], name+".mark")
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if !slices.Contains(marks, mark) {
			return nil, nil, nil, nil, fmt.Errorf("%w: %s: %q is not in items", ErrInvalid, name, mark)
		}
		if seen[mark] {
			return nil, nil, nil, nil, fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, mark)
		}
		seen[mark] = true
		for _, k := range []string{"tool", "tool_version"} {
			if _, err := cases.Text(r[k], name+"."+k); err != nil {
				return nil, nil, nil, nil, err
			}
		}
		if raw, ok := r["changes"]; ok {
			if changes[mark], err = cases.Text(raw, name+".changes"); err != nil {
				return nil, nil, nil, nil, err
			}
		}
		var logFile [32]byte
		for _, k := range []string{"report", "log"} {
			h, err := cases.ReadHash(r[k], name+"."+k)
			if err != nil {
				return nil, nil, nil, nil, err
			}
			files = append(files, cases.Document{SHA256: h})
			if k == "report" {
				reports[mark] = h
			} else {
				logFile = h
			}
		}
		if logFile == reports[mark] {
			return nil, nil, nil, nil, fmt.Errorf("%w: %s: the report and the log are the same file", ErrInvalid, name)
		}
	}
	return marks, files, reports, changes, nil
}
