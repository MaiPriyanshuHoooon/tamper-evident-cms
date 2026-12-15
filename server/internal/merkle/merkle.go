// Package merkle computes Merkle tree hashes as defined in RFC 6962 section 2.1.
//
// Leaf hashes and node hashes use different prefixes (0x00 and 0x01), so a
// leaf can never be mistaken for an inner node. All hashes are SHA-256.
package merkle

import (
	"crypto/sha256"
	"math/bits"
)

// LeafHash returns SHA-256(0x00 || leaf).
func LeafHash(leaf []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte{0x00})
	h.Write(leaf)
	var out [32]byte
	h.Sum(out[:0])
	return out
}

// NodeHash returns SHA-256(0x01 || left || right).
func NodeHash(left, right [32]byte) [32]byte {
	h := sha256.New()
	h.Write([]byte{0x01})
	h.Write(left[:])
	h.Write(right[:])
	var out [32]byte
	h.Sum(out[:0])
	return out
}

// Root returns the Merkle Tree Hash of the leaves, in order.
// The root of an empty list is SHA-256 of the empty string.
func Root(leaves [][]byte) [32]byte {
	switch len(leaves) {
	case 0:
		return sha256.Sum256(nil)
	case 1:
		return LeafHash(leaves[0])
	}
	// Split at the largest power of two strictly below n.
	k := 1 << (bits.Len(uint(len(leaves)-1)) - 1)
	return NodeHash(Root(leaves[:k]), Root(leaves[k:]))
}
