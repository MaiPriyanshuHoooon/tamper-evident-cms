package courtpkg_test

// F8.1 (FR-MRK-03; SDS §4): the case tree is the RFC 6962 tree over the block codes of one case, in case order.
//
// INTERFACE UNDER TEST
//
//	courtpkg.CaseTree(caseRef string, blocks []ledger.Block) (root [32]byte, proofs [][][32]byte, err error)
//	  blocks are ALL blocks of the case in case order (case_seq 1, 2, 3 ...). proofs[i] is the audit path of
//	  blocks[i] (merkle.InclusionProof). No block: the root of the empty tree and no proofs. A block of another
//	  case, a gap, a repeat or a wrong order is an error.
//	Both servers and the verifier call it, so that they cannot differ.

import (
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

// Computed outside Go (Python 3 hashlib, RFC 6962 §2.1) over the codes 32×0x01, 32×0x02, 32×0x03. The one-leaf
// value was checked again with `printf '\0\1\1...\1' | sha256sum` (33 bytes), GNU coreutils.
const (
	rootOfNone  = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	rootOfOne   = "dcffe786ded16d283c663846ad0c4ff26558fccde36ca9d30b2ea19eade9fc0e"
	rootOfThree = "df896896c799531f1fd1e556cea26a6989ab06853bcbfdd3e4f5097a611f658f"
	leafOfTwo   = "cba8c596120bdb69debbd923d92cba948bde7c7d06a465a1bb7d98d3116038fa"
	leafOfThree = "acaa04663a8547a2f70c60cc18f9378796b13c4f9a08f70d6adae662365b30c6"
	nodeOfFirst = "3a066e0f40c6a1981ebfa60d2411625d0517ae22c2fc8c7c1784ff8a75c78565" // leaves one and two
)

// codedBlocks are blocks of one case whose code is 32 bytes of the number of the block (mod 256).
func codedBlocks(ref string, n int) []ledger.Block {
	out := make([]ledger.Block, n)
	for i := range out {
		out[i] = ledger.Block{N: int64(10 + 3*i), CaseRef: ref, CaseSeq: int64(i + 1), Alg: ledger.Alg}
		for j := range out[i].Code {
			out[i].Code[j] = byte(i + 1)
		}
	}
	return out
}

func hexes(p [][32]byte) string {
	s := ""
	for _, h := range p {
		s += hex.EncodeToString(h[:]) + " "
	}
	return s
}

func TestCaseTree_FixedVectors_FR_MRK_03(t *testing.T) {
	for n, want := range map[int]string{0: rootOfNone, 1: rootOfOne, 3: rootOfThree} {
		root, proofs, err := courtpkg.CaseTree(courttest.CaseA, codedBlocks(courttest.CaseA, n))
		if err != nil {
			t.Fatalf("%d blocks: %v", n, err)
		}
		if hex.EncodeToString(root[:]) != want || len(proofs) != n {
			t.Errorf("%d blocks: root %x with %d proofs, want %s with %d", n, root, len(proofs), want, n)
		}
	}
	_, proofs, err := courtpkg.CaseTree(courttest.CaseA, codedBlocks(courttest.CaseA, 3))
	if err != nil || len(proofs) != 3 {
		t.Fatal(len(proofs), err)
	}
	// RFC 6962 §2.1.1: the path of the first of three leaves is the second leaf, then the third; the path of
	// the third is the node over the first two.
	if got, want := hexes(proofs[0]), leafOfTwo+" "+leafOfThree+" "; got != want {
		t.Errorf("path of block 1 = %s, want %s", got, want)
	}
	if got, want := hexes(proofs[2]), nodeOfFirst+" "; got != want {
		t.Errorf("path of block 3 = %s, want %s", got, want)
	}
}

// Leaf and node hashing stay apart: a node's two children, sent as one code, give another root.
func TestCaseTree_ALeafIsNeverANode_FR_MRK_03(t *testing.T) {
	two := codedBlocks(courttest.CaseA, 2)
	root, _, err := courtpkg.CaseTree(courttest.CaseA, two)
	if err != nil {
		t.Fatal(err)
	}
	if root != merkle.NodeHash(merkle.LeafHash(two[0].Code[:]), merkle.LeafHash(two[1].Code[:])) || root == two[0].Code {
		t.Errorf("root %x is not the node of the two leaves", root)
	}
}

func TestCaseTree_EveryProofHoldsForOddAndLargeCases_FR_MRK_03(t *testing.T) {
	for _, n := range []int{1, 2, 5, 7, 8, 9, 63, 65, 1000} {
		blocks := codedBlocks(courttest.CaseA, n)
		for i := range blocks { // distinct codes above 255
			copy(blocks[i].Code[:], fmt.Sprintf("%032d", i))
		}
		root, proofs, err := courtpkg.CaseTree(courttest.CaseA, blocks)
		if err != nil || len(proofs) != n {
			t.Fatalf("%d blocks: %d proofs, %v", n, len(proofs), err)
		}
		for i, b := range blocks {
			if err := merkle.VerifyInclusion(b.Code[:], i, n, proofs[i], root); err != nil {
				t.Fatalf("%d blocks: proof of block %d: %v", n, i+1, err)
			}
		}
		var independent [][32]byte
		for _, b := range blocks {
			independent = append(independent, b.Code)
		}
		if root != courttest.Root(independent) {
			t.Errorf("%d blocks: root differs from RFC 6962", n)
		}
	}
}

func TestCaseTree_RefusesBlocksThatAreNotOneWholeCase_FR_MRK_03(t *testing.T) {
	good := codedBlocks(courttest.CaseA, 4)
	other := codedBlocks(courttest.CaseB, 4)
	for name, blocks := range map[string][]ledger.Block{
		"a gap":              {good[0], good[2], good[3]},
		"the first missing":  {good[1], good[2], good[3]},
		"a repeat":           {good[0], good[1], good[1], good[2]},
		"the wrong order":    {good[1], good[0]},
		"another case's one": {good[0], other[1], good[2]},
	} {
		if _, _, err := courtpkg.CaseTree(courttest.CaseA, blocks); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
