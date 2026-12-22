package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const actionReport = "report.signed"

var (
	reportKeys      = []string{"items", "reports"}
	reportEntryKeys = []string{"mark", "report", "log", "tool", "tool_version"}
)

// checkReport refuses the data of report.signed (FR-WF-06) unless it is exactly
// {"items": marks, "reports": [{"mark", "report", "log", "tool", "tool_version"}, ...]} with one entry for each
// mark, a report file and a different log file, a non-blank tool and version, and the analyst of every item as the actor. The report file and the log
// file of every entry must be stored files. The order is: shape (ErrInvalid), analyst (ErrNotAssigned), stored
// files (ErrInvalid). prior are the blocks of the case before this one. Apply and Rebuild both call it.
func checkReport(ctx context.Context, tx *sql.Tx, c content, prior []ledger.Block) error {
	marks, files, _, err := parseReport(c.Data)
	if err != nil {
		return err
	}
	if err := checkAnalyst(c.Actor, marks, prior); err != nil {
		return err
	}
	return invalid(cases.CheckStored(ctx, tx, files))
}

// parseReport reads the data of report.signed and returns the marks, the report and log files named, and the
// report file of each mark.
func parseReport(data json.RawMessage) (marks []string, files []cases.Document, reports map[string][32]byte, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, nil, nil, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", reportKeys, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	if marks, err = parseMarks(m["items"]); err != nil {
		return nil, nil, nil, err
	}
	elems, err := cases.ReadList(m["reports"], "reports")
	if err != nil {
		return nil, nil, nil, err
	}
	if len(elems) != len(marks) {
		return nil, nil, nil, fmt.Errorf("%w: reports needs exactly one report for each item", ErrInvalid)
	}
	seen := map[string]bool{}
	reports = make(map[string][32]byte, len(elems))
	for i, el := range elems {
		name := fmt.Sprintf("reports[%d]", i)
		r, err := cases.ReadObject(el, name, reportEntryKeys, nil)
		if err != nil {
			return nil, nil, nil, err
		}
		mark, err := cases.Text(r["mark"], name+".mark")
		if err != nil {
			return nil, nil, nil, err
		}
		if !slices.Contains(marks, mark) {
			return nil, nil, nil, fmt.Errorf("%w: %s: %q is not in items", ErrInvalid, name, mark)
		}
		if seen[mark] {
			return nil, nil, nil, fmt.Errorf("%w: %s: mark %q appears twice", ErrInvalid, name, mark)
		}
		seen[mark] = true
		for _, k := range []string{"tool", "tool_version"} {
			if _, err := cases.Text(r[k], name+"."+k); err != nil {
				return nil, nil, nil, err
			}
		}
		var logFile [32]byte
		for _, k := range []string{"report", "log"} {
			h, err := cases.ReadHash(r[k], name+"."+k)
			if err != nil {
				return nil, nil, nil, err
			}
			files = append(files, cases.Document{SHA256: h})
			if k == "report" {
				reports[mark] = h
			} else {
				logFile = h
			}
		}
		if logFile == reports[mark] {
			return nil, nil, nil, fmt.Errorf("%w: %s: the report and the log are the same file", ErrInvalid, name)
		}
	}
	return marks, files, reports, nil
}
