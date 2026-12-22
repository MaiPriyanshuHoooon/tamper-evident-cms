package merkle

// Diff compares two lists of leaves as trees, from the root down, and returns in order every index whose leaf
// differs or is in only one of the lists (SDS §4 "Pinpointing"). It returns nil when they are equal. A side
// whose root is the same is not walked.
//
// limit: the roots are worked out again at each level, O(n log n) hashes for a list that differs. Upgrade
// path: keep the subtree hashes.
func Diff(right, found [][]byte) []int {
	n := min(len(right), len(found))
	var out []int
	var walk func(lo, hi int)
	walk = func(lo, hi int) {
		if Root(right[lo:hi]) == Root(found[lo:hi]) {
			return
		}
		if hi-lo == 1 {
			out = append(out, lo)
			return
		}
		k := lo + splitPoint(hi-lo)
		walk(lo, k)
		walk(k, hi)
	}
	if n > 0 {
		walk(0, n)
	}
	for i := n; i < max(len(right), len(found)); i++ {
		out = append(out, i)
	}
	return out
}
