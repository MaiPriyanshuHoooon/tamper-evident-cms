package signer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// signed is one content to be signed: the exact bytes and what they say.
type signed struct {
	raw                              []byte
	action, actor, role, caseRef, id string
	actingFor                        string // whom an acting officer signs for (FR-AUTH-06)
	when                             time.Time
	data                             map[string]any
	// fingerprints must each match a picked file before this is signed.
	fingerprints []string
}

// assignment is the one action where one click signs several cases (FR-WF-04).
const assignment = "items.assigned"

// fileActions record fingerprints of files the officer holds, so each one must
// be of a file this program read itself (SDS 11). Other actions repeat
// fingerprints of files that are with the server; they are shown only.
var fileActions = []string{"case.registered", "case.resubmitted", "case.accepted",
	"items.received", "item.imaged", "report.signed", "items.resealed"}

// mismatch records a fingerprint that differs from the registered one. The files that gave the values of
// computedKeys are with the officer and must be picked. The registered value is of a file that the officer need not
// hold, so it is shown as not checked.
const mismatch = "item.mismatch"

var computedKeys = []string{"computed", "imaged", "verified"}

var fingerprintForm = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// severalSigners reports whether other officers sign the content after its actor (SDS 10.3): their token is in
// another computer, and the content names the first officer, not them.
func (c signed) severalSigners() bool {
	switch c.action {
	case "case.io_changed", "item.reassigned", "hold.released", "revocation.imported", "erasure.ordered",
		"maintenance.opened", "maintenance.closed",
		"auditor.key_changed":
		return true
	case "record.corrected":
		manager, _ := c.data["lab_manager"].(string)
		return manager != ""
	}
	return false
}

// readContents accepts only ledger content, and several of them only for the
// assignments of one officer.
func readContents(all [][]byte) ([]signed, error) {
	if len(all) == 0 {
		return nil, errors.New("there is nothing to sign")
	}
	out := make([]signed, len(all))
	for i, raw := range all {
		s, err := readSigned(raw)
		if err != nil {
			return nil, err
		}
		if len(all) > 1 && (s.action != assignment || i > 0 && s.actor != out[0].actor) {
			return nil, errors.New("one click signs several contents only for the assignments of one officer")
		}
		out[i] = s
	}
	return out, nil
}

func readSigned(raw []byte) (signed, error) {
	// The ledger's own reader: canonical form and the exact keys, so that what
	// is read below is what every other reader of these bytes sees.
	caseRef, id, err := ledger.ReadContent(raw)
	if err != nil {
		return signed{}, err
	}
	var c struct {
		Action, Actor, Role, Time, For string
		Data                           map[string]any
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&c); err != nil {
		return signed{}, fmt.Errorf("read the content: %w", err)
	}
	// A confirmation that names the proposal alone would be signed without seeing what it confirms (D-46, M6 A1).
	if _, ok := c.Data["proposal"]; c.Action == "user.confirmed" && ok && len(c.Data) == 1 {
		return signed{}, errors.New("this confirmation does not show what it confirms, so it is not signed")
	}
	// Without words for it the officer cannot tell what is signed, nor the program which files to ask for.
	if _, known := actionNames[c.Action]; !known {
		return signed{}, fmt.Errorf("the action %q is not known to this program, so it is not signed", c.Action)
	}
	when, err := time.Parse(time.RFC3339, c.Time)
	if err != nil {
		return signed{}, fmt.Errorf("read the content time: %w", err)
	}
	s := signed{raw: raw, action: c.Action, actor: c.Actor, role: c.Role, actingFor: c.For, caseRef: caseRef, id: id, when: when, data: c.Data}
	if slices.Contains(fileActions, s.action) {
		s.fingerprints = fingerprints(nil, c.Data)
	}
	if s.action == mismatch {
		s.fingerprints = computed(nil, c.Data)
	}
	return s, nil
}

// fingerprints adds every value in v that has the form of a SHA-256 hash,
// wherever it stands, so that no new field can carry one past the check.
func fingerprints(found []string, v any) []string {
	switch v := v.(type) {
	case string:
		if fingerprintForm.MatchString(v) && !slices.Contains(found, v) {
			found = append(found, v)
		}
	case []any:
		for _, e := range v {
			found = fingerprints(found, e)
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			found = fingerprints(found, v[k])
		}
	}
	return found
}

// computed adds the fingerprints that stand under one of computedKeys.
func computed(found []string, v any) []string {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			found = computed(found, e)
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			if slices.Contains(computedKeys, k) {
				found = fingerprints(found, v[k])
			} else {
				found = computed(found, v[k])
			}
		}
	}
	return found
}

// actionNames are the words for the actions of SDS 10.3.
var actionNames = map[string]string{
	"case.registered": "Case registered", "case.resubmitted": "Case submitted again",
	"case.rejected": "Case rejected", "case.accepted": "Case accepted",
	"items.assigned": "Items assigned", "item.reassigned": "Change of analyst",
	"items.received": "Items received", "item.imaged": "Item imaged",
	"item.mismatch": "Fingerprint mismatch", "item.not_examined": "Item not examined",
	"item.seal_accepted": "Work allowed on an item with a broken seal",
	"report.signed":      "Report signed", "review.approved": "Review approved",
	"review.returned": "Review returned", "report.released": "Report released",
	"final.returned": "Returned at final review", "item.reseal_assigned": "Re-sealing assigned",
	"items.resealed": "Items re-sealed", "item.kept": "Item kept",
	"items.returned": "Items returned", "case.io_changed": "Change of Investigating Officer",
	"secret.revealed": "Lock PIN revealed", "record.corrected": "Correction of a record",
	"user.proposed": "Proposal of a user change", "user.confirmed": "Confirmation of a user change",
	"incident.restored": "Original restored", "hold.released": "Hold released",
	"maintenance.opened": "Opening of a maintenance window", "maintenance.closed": "Closing of a maintenance window",
	"auditor.key_changed": "Change of the Auditor server's key",
	"clock.compared":      "Comparison of the server clock with Indian Standard Time",
	"revocation.imported": "Import of a list of cancelled certificates",
	"case.reopened":       "Reopening of a released case for an amended report",
	"case.retention_set":  "Retention period of a case",
	"erasure.ordered":     "Erasure of the files of a case",
	"acting.proposed":     "Proposal of an acting officer",
	"account.renewed":     "A new password or authenticator of your own account",
}

func actionName(action string) string {
	if n, ok := actionNames[action]; ok {
		return n
	}
	return strings.ReplaceAll(action, ".", " ")
}
