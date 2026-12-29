package signer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
}

// assignment is the one action where one click signs several cases (FR-WF-04).
const assignment = "items.assigned"

// namesFiles reports whether the fingerprint of a file stands anywhere in v: a group with the field sha256. That of
// a certificate has a field of another name.
func namesFiles(v any) bool {
	switch v := v.(type) {
	case []any:
		return slices.ContainsFunc(v, namesFiles)
	case map[string]any:
		return v["sha256"] != nil || slices.ContainsFunc(slices.Collect(maps.Values(v)), namesFiles)
	}
	return false
}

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
	// Without words for it the officer cannot tell what is signed.
	if _, known := actionNames[c.Action]; !known {
		return signed{}, fmt.Errorf("the action %q is not known to this program, so it is not signed", c.Action)
	}
	when, err := time.Parse(time.RFC3339, c.Time)
	if err != nil {
		return signed{}, fmt.Errorf("read the content time: %w", err)
	}
	return signed{raw: raw, action: c.Action, actor: c.Actor, role: c.Role, actingFor: c.For, caseRef: caseRef, id: id, when: when, data: c.Data}, nil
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
