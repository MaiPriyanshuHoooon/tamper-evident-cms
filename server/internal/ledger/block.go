package ledger

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// Alg names the hash algorithm; it is stored next to every hash (NFR-INT-01).
const Alg = "SHA-256"

// Block is one ledger row: the exact envelope bytes, their code, and the
// fields copied out of the envelope so the database can index them.
type Block struct {
	N        int64
	CaseRef  string // empty for blocks that belong to no case
	CaseSeq  int64  // 0 for blocks that belong to no case
	ActionID string // the content's one-time ID
	Alg      string
	Code     [32]byte
	Envelope []byte
}

// Code returns the SHA-256 of the envelope bytes. It is the block's code and
// the next block's prev.
func Code(envelope []byte) [32]byte {
	return sha256.Sum256(envelope)
}

// NewBlock builds the canonical envelope bytes and the block that holds them.
func NewBlock(e Envelope) (Block, error) {
	raw, err := e.Bytes()
	if err != nil {
		return Block{}, err
	}
	var c struct {
		Case string `json:"case"`
		ID   string `json:"id"`
	}
	if err := json.Unmarshal(e.Content, &c); err != nil {
		return Block{}, fmt.Errorf("ledger: block content: %w", err)
	}
	return Block{
		N: e.N, CaseRef: c.Case, CaseSeq: e.CaseSeq, ActionID: c.ID,
		Alg: Alg, Code: Code(raw), Envelope: raw,
	}, nil
}

// FromEnvelope rebuilds a block from stored envelope bytes. It refuses any
// bytes that are not exactly the canonical form of a valid envelope.
func FromEnvelope(b []byte) (Block, error) {
	e, err := ParseEnvelope(b)
	if err != nil {
		return Block{}, err
	}
	return NewBlock(e)
}
