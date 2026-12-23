package ledger

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// HoldList is the Auditor's signed list of what is on hold at one moment (SDS §7). The main server keeps the
// last one, so that the holds stay while the Auditor cannot be reached.
type HoldList struct {
	Cases []string // the case numbers; "" is the whole ledger
	Alg   string
	Time  time.Time
	Nonce string // the one the request sent
	Sig   []byte // ECDSA P-256 over SHA-256 of Bytes, ASN.1
}

// Bytes returns the canonical JSON that the Auditor signs: every field except the signature. The key "holds"
// keeps the text apart from a signed count and a receipt.
func (h HoldList) Bytes() ([]byte, error) {
	t, err := formatTime(h.Time)
	if err != nil {
		return nil, fmt.Errorf("ledger: hold list time: %w", err)
	}
	cases := h.Cases
	if cases == nil {
		cases = []string{}
	}
	raw, err := json.Marshal(map[string]any{"alg": h.Alg, "holds": cases, "nonce": h.Nonce, "time": t})
	if err != nil {
		return nil, fmt.Errorf("ledger: hold list: %w", err)
	}
	return Canonical(raw)
}

// ParseHoldList reads the text that was signed, with its signature. It does not verify it.
func ParseHoldList(body, sig []byte) (HoldList, error) {
	var w struct {
		Alg   string   `json:"alg"`
		Holds []string `json:"holds"`
		Nonce string   `json:"nonce"`
		Time  string   `json:"time"`
	}
	if err := json.Unmarshal(body, &w); err != nil {
		return HoldList{}, fmt.Errorf("ledger: hold list: %w", err)
	}
	t, err := time.Parse(timeLayout, w.Time)
	if err != nil {
		return HoldList{}, fmt.Errorf("ledger: hold list time: %w", err)
	}
	return HoldList{Cases: w.Holds, Alg: w.Alg, Time: t, Nonce: w.Nonce, Sig: sig}, nil
}

// Verify checks the signature against the Auditor's public key. The caller compares the nonce.
func (h HoldList) Verify(pub *ecdsa.PublicKey) error {
	if h.Alg != Alg {
		return fmt.Errorf("ledger: hold list algorithm %q is not %s", h.Alg, Alg)
	}
	b, err := h.Bytes()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	if pub == nil || !ecdsa.VerifyASN1(pub, sum[:], h.Sig) {
		return errors.New("ledger: the hold list is not signed by the Auditor")
	}
	return nil
}
