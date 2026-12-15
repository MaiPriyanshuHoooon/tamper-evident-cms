package ledger

import (
	"errors"
	"fmt"
)

// ErrChain means the blocks do not form a sound chain.
var ErrChain = errors.New("ledger: broken chain")

// CheckChain checks every block against its own envelope and its place in the chain: the envelope is the
// canonical form of a valid envelope, n runs 1, 2, 3 with no gap and equals the n column, prev is the
// previous block's code (all zeros for the first, as Append leaves it), alg and code are those of the
// envelope bytes, and the action_id, case_ref and case_seq columns are those of the envelope and its
// content. blocks must be ALL blocks in order. It is pure; a refusal wraps ErrChain.
//
// limit: the whole ledger is read and hashed on each call, so the cost grows with it. Upgrade path:
// check from a trusted checkpoint block.
func CheckChain(blocks []Block) error {
	var prev [32]byte // the previous code; zeros before the first block
	for i, b := range blocks {
		want := int64(i + 1)
		e, err := ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("%w: block %d: %w", ErrChain, b.N, err)
		}
		if b.N != want || e.N != want {
			return fmt.Errorf("%w: block %d: position %d needs n column and envelope n to be %d (envelope n %d)", ErrChain, b.N, i+1, want, e.N)
		}
		if e.Prev != prev {
			return fmt.Errorf("%w: block %d: prev is not the previous block's code", ErrChain, b.N)
		}
		d, err := NewBlock(e) // the columns the envelope implies
		if err != nil {
			return fmt.Errorf("%w: block %d: %w", ErrChain, b.N, err)
		}
		if b.Alg != d.Alg || b.Code != d.Code {
			return fmt.Errorf("%w: block %d: alg or code is not that of the envelope", ErrChain, b.N)
		}
		if b.ActionID != d.ActionID {
			return fmt.Errorf("%w: block %d: action_id is not the content id", ErrChain, b.N)
		}
		if b.CaseRef != d.CaseRef || b.CaseSeq != d.CaseSeq {
			return fmt.Errorf("%w: block %d: case_ref and case_seq differ from the envelope", ErrChain, b.N)
		}
		prev = d.Code
	}
	return nil
}
