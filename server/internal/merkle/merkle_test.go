package merkle_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

// Source: RFC 6962 (Certificate Transparency) §2.1 and the CT reference test
// vectors (certificate-transparency merkle_tree_test / Go transparency-dev
// rfc6962 tests). Leaf inputs and roots below were also recomputed
// independently with a Python hashlib implementation of RFC 6962 MTH.
var rfcLeavesHex = []string{
	"", "00", "10", "2021", "3031", "40414243",
	"5051525354555657", "606162636465666768696a6b6c6d6e6f",
}

// rfcRoots[i] is the Merkle Tree Hash of the first i+1 leaves.
var rfcRoots = []string{
	"6e340b9cffb37a989ca544e6bb780a2c78901d3fb33738768511a30617afa01d",
	"fac54203e7cc696cf0dfcb42c92a1d9dbaf70ad9e621f4bd8d98662f00e3c125",
	"aeb6bcfe274b70a14fb067a5e5578264db0fa9b51af5e0ba159158f329e06e77",
	"d37ee418976dd95753c1c73862b9398fa2a2cf9b4ff0fdfe8b30cd95209614b7",
	"4e3bbb1f7b478dcfe71fb631631519a3bca12c9aefca1612bfce4c13a86264d4",
	"76e67dadbcdf1e10e1b74ddc608abd2f98dfb16fbce75277b5232a127f2087ef",
	"ddb89be403809e325750d3d263cd78929c2942b7942a34b77e122c9594a74c8c",
	"5dc9da79a70659a9ad559cb701ded9a2ab9d823aad2f4960cfe370eff4604328",
}

func rfcLeaves(t *testing.T) [][]byte {
	t.Helper()
	out := make([][]byte, len(rfcLeavesHex))
	for i, h := range rfcLeavesHex {
		b, err := hex.DecodeString(h)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = b
	}
	return out
}

func hexOf(h [32]byte) string { return hex.EncodeToString(h[:]) }

func randLeaves(t *testing.T, n int) [][]byte {
	t.Helper()
	out := make([][]byte, n)
	for i := range out {
		out[i] = make([]byte, 32)
		if _, err := rand.Read(out[i]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestMerkle_RFC6962Vectors_FR_MRK_01(t *testing.T) {
	leaves := rfcLeaves(t)
	for n := 1; n <= len(leaves); n++ {
		got := hexOf(merkle.Root(leaves[:n]))
		if got != rfcRoots[n-1] {
			t.Errorf("root of %d leaves = %s, want %s", n, got, rfcRoots[n-1])
		}
	}
}

func TestMerkle_EmptyTreeRoot_FR_MRK_01(t *testing.T) {
	// SHA-256 of the empty string (RFC 6962 §2.1: MTH({}) = SHA-256()).
	const want = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got := hexOf(merkle.Root(nil)); got != want {
		t.Errorf("Root(nil) = %s, want %s", got, want)
	}
	if got := hexOf(merkle.Root([][]byte{})); got != want {
		t.Errorf("Root(empty) = %s, want %s", got, want)
	}
}

func TestMerkle_LeafAndNodeDomainSeparation_FR_MRK_01(t *testing.T) {
	x := []byte("block code")
	if merkle.LeafHash(x) == sha256.Sum256(x) {
		t.Error("LeafHash(x) equals plain SHA-256(x); 0x00 prefix missing")
	}
	if want := sha256.Sum256(append([]byte{0x00}, x...)); merkle.LeafHash(x) != want {
		t.Error("LeafHash is not SHA-256(0x00 || leaf)")
	}
	a, b := merkle.LeafHash([]byte("a")), merkle.LeafHash([]byte("b"))
	if merkle.NodeHash(a, b) == merkle.NodeHash(b, a) {
		t.Error("NodeHash(a,b) equals NodeHash(b,a)")
	}
	buf := append([]byte{0x01}, a[:]...)
	buf = append(buf, b[:]...)
	if merkle.NodeHash(a, b) != sha256.Sum256(buf) {
		t.Error("NodeHash is not SHA-256(0x01 || left || right)")
	}
}

func TestMerkle_SingleLeafIsLeafHash_FR_MRK_01(t *testing.T) {
	x := []byte("only")
	if merkle.Root([][]byte{x}) != merkle.LeafHash(x) {
		t.Error("one-leaf root must equal LeafHash(leaf)")
	}
}

func TestMerkle_AnyLeafChangeChangesRoot_FR_MRK_01(t *testing.T) {
	leaves := randLeaves(t, 13)
	orig := merkle.Root(leaves)
	for i := range leaves {
		mod := make([][]byte, len(leaves))
		for j := range leaves {
			mod[j] = bytes.Clone(leaves[j])
		}
		mod[i][0] ^= 0x01
		if merkle.Root(mod) == orig {
			t.Errorf("changing leaf %d did not change the root", i)
		}
	}
}

func TestMerkle_ReorderChangesRoot_FR_MRK_01(t *testing.T) {
	leaves := randLeaves(t, 13)
	orig := merkle.Root(leaves)
	swapped := append([][]byte(nil), leaves...)
	swapped[2], swapped[9] = swapped[9], swapped[2]
	if merkle.Root(swapped) == orig {
		t.Error("swapping two leaves did not change the root")
	}
}

func TestMerkle_DeterministicAndAnySize_FR_MRK_01(t *testing.T) {
	big := randLeaves(t, 1000)
	if merkle.Root(big) != merkle.Root(big) {
		t.Error("Root is not deterministic for 1000 leaves")
	}
	for n := 0; n <= 70; n++ {
		leaves := randLeaves(t, n)
		if merkle.Root(leaves) != merkle.Root(leaves) {
			t.Errorf("Root not deterministic for n=%d", n)
		}
	}
}
