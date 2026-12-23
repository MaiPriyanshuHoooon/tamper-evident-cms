package merkle

import (
	"cmp"
	"errors"
	"math/bits"
	"slices"
	"sort"
)

// Errors returned for bad sizes, indices and proofs that do not verify.
var (
	ErrBadSize       = errors.New("merkle: size or index out of range")
	ErrProofMismatch = errors.New("merkle: proof does not match the root")
)

// splitPoint returns the largest power of two strictly below n (n >= 2).
func splitPoint(n int) int {
	return 1 << (bits.Len(uint(n-1)) - 1)
}

// limit: one proof hashes the whole tree again, O(n). For several proofs of one tree use InclusionProofs. The
// upgrade path for a very large ledger is to cache subtree hashes per checkpoint.
//
// InclusionProof returns the audit path for leaves[index] (RFC 6962 section
// 2.1.1, PATH). The proof is empty for a single-leaf tree.
func InclusionProof(leaves [][]byte, index int) ([][32]byte, error) {
	if index < 0 || index >= len(leaves) {
		return nil, ErrBadSize
	}
	return path(leaves, index), nil
}

func path(leaves [][]byte, m int) [][32]byte {
	if len(leaves) == 1 {
		return nil
	}
	k := splitPoint(len(leaves))
	if m < k {
		return append(path(leaves[:k], m), Root(leaves[k:]))
	}
	return append(path(leaves[k:], m-k), Root(leaves[:k]))
}

// InclusionProofs returns Root(leaves) and, for each of the indices, the proof InclusionProof gives. Every
// subtree is hashed once for all of them. The indices may be in any order and may repeat.
func InclusionProofs(leaves [][]byte, indices []int) ([32]byte, [][][32]byte, error) {
	proofs := make([][][32]byte, len(indices))
	wanted := make([]int, len(indices)) // positions in indices, sorted by the leaf they want
	for i, m := range indices {
		if m < 0 || m >= len(leaves) {
			return [32]byte{}, nil, ErrBadSize
		}
		wanted[i] = i
	}
	if len(leaves) == 0 {
		return Root(nil), proofs, nil
	}
	slices.SortStableFunc(wanted, func(a, b int) int { return cmp.Compare(indices[a], indices[b]) })
	var walk func(lo, hi int, wanted []int) [32]byte
	walk = func(lo, hi int, wanted []int) [32]byte {
		if hi-lo == 1 {
			return LeafHash(leaves[lo])
		}
		mid := lo + splitPoint(hi-lo)
		k := sort.Search(len(wanted), func(i int) bool { return indices[wanted[i]] >= mid })
		left, right := walk(lo, mid, wanted[:k]), walk(mid, hi, wanted[k:])
		// Added after the walk below, so that a path runs from the leaf upwards.
		for _, i := range wanted[:k] {
			proofs[i] = append(proofs[i], right)
		}
		for _, i := range wanted[k:] {
			proofs[i] = append(proofs[i], left)
		}
		return NodeHash(left, right)
	}
	return walk(0, len(leaves), wanted), proofs, nil
}

// ConsistencyProof returns the proof that the tree of the first oldSize
// leaves is a prefix of the tree of all leaves (RFC 6962 section 2.1.2,
// PROOF). The proof is empty when oldSize equals len(leaves).
func ConsistencyProof(leaves [][]byte, oldSize int) ([][32]byte, error) {
	if oldSize < 1 || oldSize > len(leaves) {
		return nil, ErrBadSize
	}
	return subProof(leaves, oldSize, true), nil
}

func subProof(leaves [][]byte, m int, complete bool) [][32]byte {
	n := len(leaves)
	if m == n {
		if complete {
			return nil
		}
		return [][32]byte{Root(leaves)}
	}
	k := splitPoint(n)
	if m <= k {
		return append(subProof(leaves[:k], m, complete), Root(leaves[k:]))
	}
	return append(subProof(leaves[k:], m-k, false), Root(leaves[:k]))
}

// VerifyInclusion checks that leaf is at index in the tree of the given size
// with the given root (RFC 9162 section 2.1.3.2).
func VerifyInclusion(leaf []byte, index, size int, proof [][32]byte, root [32]byte) error {
	if size < 1 || index < 0 || index >= size {
		return ErrBadSize
	}
	fn, sn := uint(index), uint(size-1)
	r := LeafHash(leaf)
	for _, p := range proof {
		if sn == 0 {
			return ErrProofMismatch
		}
		if fn&1 == 1 || fn == sn {
			r = NodeHash(p, r)
			if fn&1 == 0 {
				for fn&1 == 0 && fn != 0 {
					fn >>= 1
					sn >>= 1
				}
			}
		} else {
			r = NodeHash(r, p)
		}
		fn >>= 1
		sn >>= 1
	}
	if sn != 0 || r != root {
		return ErrProofMismatch
	}
	return nil
}

// VerifyConsistency checks that the tree with newRoot (newSize leaves)
// extends the tree with oldRoot (oldSize leaves) (RFC 9162 section 2.1.4.2).
func VerifyConsistency(oldSize, newSize int, oldRoot, newRoot [32]byte, proof [][32]byte) error {
	if oldSize < 1 || oldSize > newSize {
		return ErrBadSize
	}
	if oldSize == newSize {
		if len(proof) != 0 || oldRoot != newRoot {
			return ErrProofMismatch
		}
		return nil
	}
	if oldSize&(oldSize-1) == 0 {
		proof = append([][32]byte{oldRoot}, proof...)
	}
	if len(proof) == 0 {
		return ErrProofMismatch
	}
	fn, sn := uint(oldSize-1), uint(newSize-1)
	for fn&1 == 1 {
		fn >>= 1
		sn >>= 1
	}
	fr, sr := proof[0], proof[0]
	for _, c := range proof[1:] {
		if sn == 0 {
			return ErrProofMismatch
		}
		if fn&1 == 1 || fn == sn {
			fr = NodeHash(c, fr)
			sr = NodeHash(c, sr)
			if fn&1 == 0 {
				for fn&1 == 0 && fn != 0 {
					fn >>= 1
					sn >>= 1
				}
			}
		} else {
			sr = NodeHash(sr, c)
		}
		fn >>= 1
		sn >>= 1
	}
	if sn != 0 || fr != oldRoot || sr != newRoot {
		return ErrProofMismatch
	}
	return nil
}
