package courttest

// RFC 6962 §2.1 written a second time, so that the package is not compared with the code that made it.

import "crypto/sha256"

func leaf(code [32]byte) [32]byte { return sha256.Sum256(append([]byte{0}, code[:]...)) }

func split(n int) int {
	k := 1
	for k*2 < n {
		k *= 2
	}
	return k
}

// Root is the tree hash over the codes.
func Root(codes [][32]byte) [32]byte {
	switch len(codes) {
	case 0:
		return sha256.Sum256(nil)
	case 1:
		return leaf(codes[0])
	}
	k := split(len(codes))
	l, r := Root(codes[:k]), Root(codes[k:])
	return sha256.Sum256(append(append([]byte{1}, l[:]...), r[:]...))
}

// Path is the audit path of codes[m] (§2.1.1).
func Path(codes [][32]byte, m int) [][32]byte {
	if len(codes) == 1 {
		return nil
	}
	k := split(len(codes))
	if m < k {
		return append(Path(codes[:k], m), Root(codes[k:]))
	}
	return append(Path(codes[k:], m-k), Root(codes[:k]))
}
