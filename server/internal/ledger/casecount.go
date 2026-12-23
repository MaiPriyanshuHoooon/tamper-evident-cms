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

// CaseCount is the Auditor's signed answer for one case (SDS §3.6, the signed count).
type CaseCount struct {
	CaseRef  string
	Count    int64    // the blocks of the case that the Auditor holds
	LastCode [32]byte // the code of the newest of them; zeros when Count is 0
	Alg      string
	Time     time.Time
	Nonce    string // the one the request sent, so that an old answer cannot be given again
	Held     bool   // the case, or the whole ledger, is on hold (FR-ALR-01)
	Sig      []byte // ECDSA P-256 over SHA-256 of Bytes, ASN.1
}

// Bytes returns the canonical JSON that the Auditor signs: every field except the signature.
func (c CaseCount) Bytes() ([]byte, error) {
	t, err := formatTime(c.Time)
	if err != nil {
		return nil, fmt.Errorf("ledger: case count time: %w", err)
	}
	raw, err := json.Marshal(map[string]any{"alg": c.Alg, "case": c.CaseRef, "code": hex.EncodeToString(c.LastCode[:]),
		"count": c.Count, "held": c.Held, "nonce": c.Nonce, "time": t})
	if err != nil {
		return nil, fmt.Errorf("ledger: case count: %w", err)
	}
	return Canonical(raw)
}

// Verify checks the signature against the Auditor's public key. It does not check that the answer is the one
// asked for: the caller compares CaseRef and Nonce.
func (c CaseCount) Verify(pub *ecdsa.PublicKey) error {
	if c.Alg != Alg {
		return fmt.Errorf("ledger: case count algorithm %q is not %s", c.Alg, Alg)
	}
	b, err := c.Bytes()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	if !ecdsa.VerifyASN1(pub, sum[:], c.Sig) {
		return errors.New("ledger: case count signature is not the Auditor's")
	}
	return nil
}
