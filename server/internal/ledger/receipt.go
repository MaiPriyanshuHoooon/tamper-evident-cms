package ledger

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Receipt is the Auditor's signed answer for one block it has stored (SDS §3.6).
type Receipt struct {
	N       int64
	Code    [32]byte // SHA-256 of the envelope the Auditor received
	Alg     string
	CaseRef string // empty for blocks that belong to no case
	CaseSeq int64  // 0 for blocks that belong to no case
	Time    time.Time
	Late    bool
	Sig     []byte // ECDSA P-256 over SHA-256 of Bytes, ASN.1
}

// Bytes returns the canonical JSON that the Auditor signs. It holds every field
// of the receipt except the signature.
func (r Receipt) Bytes() ([]byte, error) {
	// Half a case would leave one of the two fields outside the signature.
	if (r.CaseRef == "") != (r.CaseSeq == 0) {
		return nil, errors.New("ledger: receipt needs both case and case_seq, or neither")
	}
	t, err := formatTime(r.Time)
	if err != nil {
		return nil, fmt.Errorf("ledger: receipt time: %w", err)
	}
	m := map[string]any{"alg": r.Alg, "code": hex.EncodeToString(r.Code[:]), "late": r.Late, "n": r.N, "time": t}
	if r.CaseRef != "" {
		m["case"], m["case_seq"] = r.CaseRef, r.CaseSeq
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("ledger: receipt: %w", err)
	}
	return Canonical(raw)
}

// Verify checks the signature against the Auditor's public key. It does not
// check that the receipt belongs to a particular block: the caller compares that.
func (r Receipt) Verify(pub *ecdsa.PublicKey) error {
	if r.Alg != Alg {
		return fmt.Errorf("ledger: receipt algorithm %q is not %s", r.Alg, Alg)
	}
	b, err := r.Bytes()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	if !ecdsa.VerifyASN1(pub, sum[:], r.Sig) {
		return errors.New("ledger: receipt signature is not the Auditor's")
	}
	return nil
}
