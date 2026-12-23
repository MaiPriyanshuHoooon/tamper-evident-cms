package ledger

// What the two blocks of a released report say, read for those who check them without the database: the Auditor,
// when the IO asks for a release, and the IO's signing program (FR-AUD-12, SDS 5.2 step 4). The content has passed
// ReadContent, so its keys are exactly the schema's.

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// Said is the action, the case and the data of signed content.
func Said(content []byte) (action, caseRef string, data json.RawMessage, err error) {
	var m map[string]json.RawMessage
	err = json.Unmarshal(content, &m)
	if err == nil {
		err = json.Unmarshal(m["action"], &action)
	}
	if err == nil && m["case"] != nil {
		err = json.Unmarshal(m["case"], &caseRef)
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("ledger: content: %w", err)
	}
	return action, caseRef, m["data"], nil
}

// ReleasedReports reads the data of report.released: for each item the SHA-256 of its report, or nil for an item
// released as not examined.
func ReleasedReports(data json.RawMessage) (map[string]*[32]byte, error) {
	return reportList(data, "items")
}

// SignedReports reads the data of report.signed: for each item it names, the SHA-256 of the report.
func SignedReports(data json.RawMessage) (map[string][32]byte, error) {
	list, err := reportList(data, "reports")
	if err != nil {
		return nil, err
	}
	out := make(map[string][32]byte, len(list))
	for mark, sha := range list {
		if sha == nil {
			return nil, fmt.Errorf("ledger: item %q has no report", mark)
		}
		out[mark] = *sha
	}
	return out, nil
}

// reportList reads data[key], a list of entries with a mark and, for one with a report, its fingerprint.
func reportList(data json.RawMessage, key string) (map[string]*[32]byte, error) {
	fail := func(err error) (map[string]*[32]byte, error) {
		return nil, fmt.Errorf("ledger: the list of reports: %w", err)
	}
	var whole map[string]json.RawMessage
	if err := json.Unmarshal(data, &whole); err != nil {
		return fail(err)
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(whole[key], &entries); err != nil {
		return fail(err)
	}
	out := make(map[string]*[32]byte, len(entries))
	for _, e := range entries {
		var mark string
		if err := json.Unmarshal(e["mark"], &mark); err != nil || mark == "" {
			return fail(errors.New("an entry has no mark"))
		}
		if _, twice := out[mark]; twice {
			return fail(fmt.Errorf("item %q is named twice", mark))
		}
		out[mark] = nil
		if e["report"] == nil {
			if string(e["not_examined"]) != "true" {
				return fail(fmt.Errorf("item %q has neither a report nor the mark not_examined", mark))
			}
			continue
		}
		var file map[string]string
		if err := json.Unmarshal(e["report"], &file); err != nil {
			return fail(err)
		}
		sum, err := hex.DecodeString(file["sha256"])
		if err != nil || len(sum) != 32 || file["alg"] != Alg {
			return fail(fmt.Errorf("item %q has no %s fingerprint", mark, Alg))
		}
		out[mark] = (*[32]byte)(sum)
	}
	return out, nil
}
