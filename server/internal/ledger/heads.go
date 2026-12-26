package ledger

// The Auditor's hourly statement of the newest heads of its audit log and of its alerts (FR-AUD-13). The main server
// keeps it, so that a log that is later put back or rewritten on the Auditor server is seen.

import (
	"encoding/json"
	"fmt"
)

// HeadsKind is the kind the statement states, so that it cannot be taken for anything else that the Auditor signs.
const HeadsKind = "auditor heads"

// Head is one place in a chain: the number of an entry, and its code in hex. Both are empty where there is none.
type Head struct {
	Number int64  `json:"number"`
	Code   string `json:"code"`
}

// HeadsStatement is what the Auditor signs. Kept are the places that the main server asked about, each with the code
// that the Auditor has there now.
type HeadsStatement struct {
	Kind       string `json:"kind"`
	Alg        string `json:"alg"`
	Audit      Head   `json:"audit_log"`
	Alerts     Head   `json:"alerts"`
	KeptAudit  Head   `json:"kept_audit_log"`
	KeptAlerts Head   `json:"kept_alerts"`
	Time       string `json:"time"` // UTC
}

// Bytes returns the canonical JSON that the Auditor signs.
func (s HeadsStatement) Bytes() ([]byte, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("ledger: statement of the heads: %w", err)
	}
	return Canonical(raw)
}

// HeadsAnswer is the answer of GET /heads: the statement exactly as signed.
type HeadsAnswer struct {
	Statement []byte `json:"statement"`
	Sig       []byte `json:"sig"`
}
