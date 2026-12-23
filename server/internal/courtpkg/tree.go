package courtpkg

import (
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

// CaseTree builds the tree of one case (FR-MRK-03, SDS §4): the RFC 6962 tree over the block codes, in case
// order. blocks are all blocks of the case, numbered 1, 2, 3 in the case; anything else is an error. proofs[i] is
// the audit path of blocks[i]. The main server, the Auditor and the verifier all call it.
func CaseTree(caseRef string, blocks []ledger.Block) (root [32]byte, proofs [][][32]byte, err error) {
	leaves := make([][]byte, len(blocks))
	indices := make([]int, len(blocks))
	for i, b := range blocks {
		if b.CaseRef != caseRef || b.CaseSeq != int64(i+1) {
			return root, nil, fmt.Errorf("courtpkg: case %s: block %d is block %d of case %q, not block %d of the case",
				caseRef, b.N, b.CaseSeq, b.CaseRef, i+1)
		}
		leaves[i], indices[i] = b.Code[:], i
	}
	return merkle.InclusionProofs(leaves, indices)
}
