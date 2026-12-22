package merkle_test

// F6.5 (FR-AUD-03, SDS §4 "Pinpointing"): the two trees are compared from the
// root down and the walk ends at the changed leaves.
//
// Interface: merkle.Diff(right, found [][]byte) []int returns, in order, every
// index whose leaf differs or is in only one of the two lists; nil when they are equal.

import (
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

func diffLeaves(n int) [][]byte {
	out := make([][]byte, n)
	for i := range out {
		h := sha256.Sum256(binary.BigEndian.AppendUint64(nil, uint64(i)))
		out[i] = h[:]
	}
	return out
}

func TestDiff_NamesExactlyTheChangedLeaves_FR_AUD_03(t *testing.T) {
	changed := func(n int, at ...int) [][]byte {
		l := diffLeaves(n)
		for _, i := range at {
			h := sha256.Sum256(l[i])
			l[i] = h[:]
		}
		return l
	}
	swapped := diffLeaves(8)
	swapped[2], swapped[5] = swapped[5], swapped[2]
	for name, v := range map[string]struct {
		right, found [][]byte
		want         []int
	}{
		"equal":                 {diffLeaves(13), diffLeaves(13), nil},
		"both empty":            {nil, nil, nil},
		"one among 10,000":      {diffLeaves(10000), changed(10000, 7321), []int{7321}},
		"first and last":        {diffLeaves(10000), changed(10000, 0, 9999), []int{0, 9999}},
		"several":               {diffLeaves(37), changed(37, 3, 4, 31, 32), []int{3, 4, 31, 32}},
		"two swapped":           {diffLeaves(8), swapped, []int{2, 5}},
		"one leaf":              {diffLeaves(1), changed(1, 0), []int{0}},
		"leaves added":          {diffLeaves(5), diffLeaves(8), []int{5, 6, 7}},
		"leaves removed":        {diffLeaves(9), diffLeaves(7), []int{7, 8}},
		"changed and shortened": {diffLeaves(9), changed(7, 1), []int{1, 7, 8}},
		"everything removed":    {diffLeaves(2), nil, []int{0, 1}},
	} {
		if got := merkle.Diff(v.right, v.found); !slices.Equal(got, v.want) {
			t.Errorf("%s: Diff = %v, want %v", name, got, v.want)
		}
	}
}
