package ledger

// What the Auditor states about one case for a court package (FR-CRT-01, FR-CRT-05, FR-ALR-05), and what it
// sends the main server with it. The main server, the Auditor and the offline verifier read the same types.

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// CaseStatement is statement.json of a court package. The Auditor signs exactly its Bytes.
type CaseStatement struct {
	Alg       string     `json:"alg"`
	Case      string     `json:"case"`
	Code      string     `json:"code"`  // the code of the newest block of the case, hex
	Count     int64      `json:"count"` // the blocks of the case
	Root      string     `json:"root"`  // the root of the case tree, hex
	Time      string     `json:"time"`  // UTC
	Incidents []Incident `json:"incidents"`
	// Users are the ledger numbers, rising, of the user blocks that register the officers who signed a block of
	// the case, each as registered at that block. A package holds exactly these, so no older record of an officer
	// can take the place of the one that was in force.
	Users []int64 `json:"users"`
}

// Incident is one hold that touched the case: its own, or one of the whole ledger (Case "").
type Incident struct {
	Alert       int64                `json:"alert_no"`
	Case        string               `json:"case"`
	Since       string               `json:"since"`
	Released    string               `json:"released"`        // by the two officers; empty while their signatures are missing
	Ended       string               `json:"ended,omitempty"` // when the hold ended by itself (D-74)
	Account     string               `json:"account"`
	Session     string               `json:"session"`
	Cause       string               `json:"cause"`
	Restoration string               `json:"restoration"`
	Differences []IncidentDifference `json:"differences,omitempty"`
}

// IncidentDifference is one difference the Auditor found, of this case or of no case.
type IncidentDifference struct {
	Table string `json:"table,omitempty"`
	Block int64  `json:"block,omitempty"`
	What  string `json:"what,omitempty"`
	Field string `json:"field,omitempty"`
	Right string `json:"right,omitempty"` // the values are given for this case only
	Found string `json:"found,omitempty"`
}

// Bytes returns the canonical JSON that the Auditor signs.
func (s CaseStatement) Bytes() ([]byte, error) {
	if s.Incidents == nil {
		s.Incidents = []Incident{}
	}
	if s.Users == nil {
		s.Users = []int64{}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("ledger: case statement: %w", err)
	}
	return Canonical(raw)
}

// CourtAnswer is the Auditor's answer to the main server for one export: the statement and its newest signed
// checkpoint, each exactly as signed, and for each block asked about its audit path in the tree of that
// checkpoint, in the order asked.
type CourtAnswer struct {
	Statement     []byte     `json:"statement"`
	StatementSig  []byte     `json:"statement_sig"`
	Checkpoint    []byte     `json:"checkpoint"`
	CheckpointSig []byte     `json:"checkpoint_sig"`
	LedgerProofs  [][]string `json:"ledger_proofs"` // hex
}

// CheckpointBody is the signed content of a checkpoint.
type CheckpointBody struct {
	Alg string `json:"alg"`
	// The Auditor's audit log when the checkpoint was signed: how many entries and the code of the newest (hex).
	// Absent while the log was empty.
	AuditCode    string `json:"audit_code,omitempty"`
	AuditEntries int64  `json:"audit_entries,omitempty"`
	Root         string `json:"root"`
	Size         int64  `json:"size"`
	Time         string `json:"time"`
}

// VerifyECDSA tells whether sig is the signature, ASN.1, of the key over SHA-256 of msg: the form of every
// signature of the Auditor.
func VerifyECDSA(pub *ecdsa.PublicKey, msg, sig []byte) bool {
	sum := sha256.Sum256(msg)
	return pub != nil && ecdsa.VerifyASN1(pub, sum[:], sig)
}

// SignedWith tells whether s is the signature of the key over content, as on a hold.placed block.
func SignedWith(pub *ecdsa.PublicKey, content []byte, s Signature) bool {
	raw, err := base64.StdEncoding.DecodeString(s.Sig)
	return err == nil && VerifyECDSA(pub, content, raw)
}
