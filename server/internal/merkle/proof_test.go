package merkle_test

import (
	"encoding/hex"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

// Reference vectors below were computed independently with a Python (hashlib
// only) implementation of RFC 6962 section 2.1.1 PATH(m, D[n]) and section
// 2.1.2 PROOF(m, D[n]), over the 8 reference leaves in merkle_test.go.
// Verification follows RFC 9162 sections 2.1.3.2 and 2.1.4.2.

func mustHash(t *testing.T, s string) [32]byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		t.Fatalf("bad hash literal %q", s)
	}
	var h [32]byte
	copy(h[:], b)
	return h
}

func mustHashes(t *testing.T, ss ...string) [][32]byte {
	t.Helper()
	out := make([][32]byte, len(ss))
	for i, s := range ss {
		out[i] = mustHash(t, s)
	}
	return out
}

func equalProofs(a, b [][32]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func copyProof(p [][32]byte) [][32]byte { return append([][32]byte(nil), p...) }

func TestProof_InclusionVectors_FR_MRK_02(t *testing.T) {
	leaves := rfcLeaves(t)
	cases := []struct {
		index, size int
		want        []string
	}{
		{0, 8, []string{
			"96a296d224f285c67bee93c30f8a309157f0daa35dc5b87e410b78630a09cfc7",
			"5f083f0a1a33ca076a95279832580db3e0ef4584bdff1f54c8a360f50de3031e",
			"6b47aaf29ee3c2af9af889bc1fb9254dabd31177f16232dd6aab035ca39bf6e4"}},
		{5, 8, []string{
			"bc1a0643b12e4d2d7c77918f44e0f4f79a838b6cf9ec5b5c283e1f4d88599e6b",
			"ca854ea128ed050b41b35ffc1b87b8eb2bde461e9e3b5596ece6b9d5975a0ae0",
			"d37ee418976dd95753c1c73862b9398fa2a2cf9b4ff0fdfe8b30cd95209614b7"}},
		{2, 3, []string{
			"fac54203e7cc696cf0dfcb42c92a1d9dbaf70ad9e621f4bd8d98662f00e3c125"}},
		{6, 7, []string{
			"0ebc5d3437fbe2db158b9f126a1d118e308181031d0a949f8dededebc558ef6a",
			"d37ee418976dd95753c1c73862b9398fa2a2cf9b4ff0fdfe8b30cd95209614b7"}},
	}
	for _, c := range cases {
		got, err := merkle.InclusionProof(leaves[:c.size], c.index)
		if err != nil {
			t.Fatalf("InclusionProof(%d of %d): %v", c.index, c.size, err)
		}
		want := mustHashes(t, c.want...)
		if !equalProofs(got, want) {
			t.Errorf("InclusionProof(%d of %d) mismatch", c.index, c.size)
		}
		root := merkle.Root(leaves[:c.size])
		if err := merkle.VerifyInclusion(leaves[c.index], c.index, c.size, want, root); err != nil {
			t.Errorf("VerifyInclusion(%d of %d) on vector: %v", c.index, c.size, err)
		}
	}
}

func TestProof_ConsistencyVectors_FR_MRK_02(t *testing.T) {
	leaves := rfcLeaves(t)
	cases := []struct {
		m, n int
		want []string
	}{
		{1, 8, []string{
			"96a296d224f285c67bee93c30f8a309157f0daa35dc5b87e410b78630a09cfc7",
			"5f083f0a1a33ca076a95279832580db3e0ef4584bdff1f54c8a360f50de3031e",
			"6b47aaf29ee3c2af9af889bc1fb9254dabd31177f16232dd6aab035ca39bf6e4"}},
		{4, 8, []string{
			"6b47aaf29ee3c2af9af889bc1fb9254dabd31177f16232dd6aab035ca39bf6e4"}},
		{6, 8, []string{
			"0ebc5d3437fbe2db158b9f126a1d118e308181031d0a949f8dededebc558ef6a",
			"ca854ea128ed050b41b35ffc1b87b8eb2bde461e9e3b5596ece6b9d5975a0ae0",
			"d37ee418976dd95753c1c73862b9398fa2a2cf9b4ff0fdfe8b30cd95209614b7"}},
		{2, 5, []string{
			"5f083f0a1a33ca076a95279832580db3e0ef4584bdff1f54c8a360f50de3031e",
			"bc1a0643b12e4d2d7c77918f44e0f4f79a838b6cf9ec5b5c283e1f4d88599e6b"}},
		{3, 7, []string{
			"0298d122906dcfc10892cb53a73992fc5b9f493ea4c9badb27b791b4127a7fe7",
			"07506a85fd9dd2f120eb694f86011e5bb4662e5c415a62917033d4a9624487e7",
			"fac54203e7cc696cf0dfcb42c92a1d9dbaf70ad9e621f4bd8d98662f00e3c125",
			"837dbb152e9b079010717e84e865da4ebc0fa198a806d59d31bf15accef22d0e"}},
	}
	for _, c := range cases {
		got, err := merkle.ConsistencyProof(leaves[:c.n], c.m)
		if err != nil {
			t.Fatalf("ConsistencyProof(%d->%d): %v", c.m, c.n, err)
		}
		want := mustHashes(t, c.want...)
		if !equalProofs(got, want) {
			t.Errorf("ConsistencyProof(%d->%d) mismatch", c.m, c.n)
		}
		oldRoot, newRoot := merkle.Root(leaves[:c.m]), merkle.Root(leaves[:c.n])
		if err := merkle.VerifyConsistency(c.m, c.n, oldRoot, newRoot, want); err != nil {
			t.Errorf("VerifyConsistency(%d->%d) on vector: %v", c.m, c.n, err)
		}
	}
}

func TestProof_InclusionProperty_FR_MRK_02(t *testing.T) {
	all := randLeaves(t, 40)
	for n := 1; n <= 40; n++ {
		root := merkle.Root(all[:n])
		for i := 0; i < n; i++ {
			p, err := merkle.InclusionProof(all[:n], i)
			if err != nil {
				t.Fatalf("InclusionProof(%d of %d): %v", i, n, err)
			}
			if err := merkle.VerifyInclusion(all[i], i, n, p, root); err != nil {
				t.Fatalf("VerifyInclusion(%d of %d): %v", i, n, err)
			}
		}
	}
}

func TestProof_ConsistencyProperty_FR_MRK_02(t *testing.T) {
	all := randLeaves(t, 40)
	for n := 1; n <= 40; n++ {
		newRoot := merkle.Root(all[:n])
		for m := 1; m <= n; m++ {
			p, err := merkle.ConsistencyProof(all[:n], m)
			if err != nil {
				t.Fatalf("ConsistencyProof(%d->%d): %v", m, n, err)
			}
			if m == n && len(p) != 0 {
				t.Errorf("ConsistencyProof(%d->%d) should be empty, got %d elements", m, n, len(p))
			}
			if err := merkle.VerifyConsistency(m, n, merkle.Root(all[:m]), newRoot, p); err != nil {
				t.Fatalf("VerifyConsistency(%d->%d): %v", m, n, err)
			}
		}
	}
}

func TestProof_InclusionTamperFails_FR_MRK_02(t *testing.T) {
	const n, idx = 11, 6
	leaves := randLeaves(t, n)
	root := merkle.Root(leaves)
	proof, err := merkle.InclusionProof(leaves, idx)
	if err != nil {
		t.Fatal(err)
	}
	if err := merkle.VerifyInclusion(leaves[idx], idx, n, proof, root); err != nil {
		t.Fatalf("honest proof must verify: %v", err)
	}

	t.Run("changed leaf", func(t *testing.T) {
		bad := append([]byte(nil), leaves[idx]...)
		bad[0] ^= 0x01
		if merkle.VerifyInclusion(bad, idx, n, proof, root) == nil {
			t.Error("changed leaf verified")
		}
	})
	t.Run("flipped bit in each proof element", func(t *testing.T) {
		for i := range proof {
			bad := copyProof(proof)
			bad[i][5] ^= 0x01
			if merkle.VerifyInclusion(leaves[idx], idx, n, bad, root) == nil {
				t.Errorf("flipped bit in element %d verified", i)
			}
		}
	})
	t.Run("wrong index", func(t *testing.T) {
		for _, wi := range []int{idx - 1, idx + 1, 0, n - 1} {
			if wi == idx {
				continue
			}
			if merkle.VerifyInclusion(leaves[idx], wi, n, proof, root) == nil {
				t.Errorf("index %d verified", wi)
			}
		}
	})
	// A proof binds the tree size only through the shape of its path: sizes
	// whose path has the same shape verify alike (RFC 9162 §2.1.3.2). The size
	// itself is bound by the Auditor's signed checkpoint (size, root), not here.
	// So: every size whose proof has another length must be refused.
	t.Run("wrong size", func(t *testing.T) {
		refusedOne := false
		for ws := idx + 1; ws <= 64; ws++ {
			other, err := merkle.InclusionProof(randLeaves(t, ws), idx)
			if err != nil {
				t.Fatal(err)
			}
			if ws == n || len(other) == len(proof) {
				continue
			}
			refusedOne = true
			if merkle.VerifyInclusion(leaves[idx], idx, ws, proof, root) == nil {
				t.Errorf("size %d verified", ws)
			}
		}
		if !refusedOne {
			t.Fatal("no size with another proof length was tried")
		}
	})
	t.Run("extra element", func(t *testing.T) {
		bad := append(copyProof(proof), proof[0])
		if merkle.VerifyInclusion(leaves[idx], idx, n, bad, root) == nil {
			t.Error("proof with extra element verified")
		}
	})
	t.Run("missing element", func(t *testing.T) {
		if merkle.VerifyInclusion(leaves[idx], idx, n, proof[:len(proof)-1], root) == nil {
			t.Error("proof with missing element verified")
		}
		if merkle.VerifyInclusion(leaves[idx], idx, n, nil, root) == nil {
			t.Error("empty proof verified for a multi-leaf tree")
		}
	})
	t.Run("wrong root", func(t *testing.T) {
		badRoot := root
		badRoot[0] ^= 0x01
		if merkle.VerifyInclusion(leaves[idx], idx, n, proof, badRoot) == nil {
			t.Error("wrong root verified")
		}
	})
}

func TestProof_ConsistencyTamperFails_FR_MRK_02(t *testing.T) {
	const m, n = 5, 13
	leaves := randLeaves(t, n)
	oldRoot, newRoot := merkle.Root(leaves[:m]), merkle.Root(leaves)
	proof, err := merkle.ConsistencyProof(leaves, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := merkle.VerifyConsistency(m, n, oldRoot, newRoot, proof); err != nil {
		t.Fatalf("honest proof must verify: %v", err)
	}

	t.Run("flipped bit in each proof element", func(t *testing.T) {
		for i := range proof {
			bad := copyProof(proof)
			bad[i][7] ^= 0x01
			if merkle.VerifyConsistency(m, n, oldRoot, newRoot, bad) == nil {
				t.Errorf("flipped bit in element %d verified", i)
			}
		}
	})
	t.Run("extra element", func(t *testing.T) {
		bad := append(copyProof(proof), proof[0])
		if merkle.VerifyConsistency(m, n, oldRoot, newRoot, bad) == nil {
			t.Error("proof with extra element verified")
		}
	})
	t.Run("missing element", func(t *testing.T) {
		if merkle.VerifyConsistency(m, n, oldRoot, newRoot, proof[:len(proof)-1]) == nil {
			t.Error("proof with missing element verified")
		}
	})
	t.Run("wrong old root", func(t *testing.T) {
		bad := oldRoot
		bad[0] ^= 0x01
		if merkle.VerifyConsistency(m, n, bad, newRoot, proof) == nil {
			t.Error("wrong old root verified")
		}
	})
	t.Run("wrong new root", func(t *testing.T) {
		bad := newRoot
		bad[0] ^= 0x01
		if merkle.VerifyConsistency(m, n, oldRoot, bad, proof) == nil {
			t.Error("wrong new root verified")
		}
	})
	// As for inclusion: sizes are bound by the signed checkpoint; here every
	// pair of sizes whose proof has another length must be refused.
	t.Run("wrong sizes", func(t *testing.T) {
		refusedOne := false
		for wm := 1; wm <= 32; wm++ {
			for wn := wm; wn <= 32; wn++ {
				other, err := merkle.ConsistencyProof(randLeaves(t, wn), wm)
				if err != nil {
					t.Fatal(err)
				}
				if (wm == m && wn == n) || len(other) == len(proof) {
					continue
				}
				refusedOne = true
				if merkle.VerifyConsistency(wm, wn, oldRoot, newRoot, proof) == nil {
					t.Errorf("sizes %d→%d verified", wm, wn)
				}
			}
		}
		if !refusedOne {
			t.Fatal("no size pair with another proof length was tried")
		}
	})
	t.Run("equal sizes with different roots", func(t *testing.T) {
		if merkle.VerifyConsistency(n, n, oldRoot, newRoot, nil) == nil {
			t.Error("same size, different roots, empty proof verified")
		}
	})
}

// A history rewrite: a block inside the first m leaves is changed, so the new
// tree no longer extends the tree the Auditor saw at size m.
func TestProof_RewrittenHistoryDetected_FR_MRK_02(t *testing.T) {
	const m, n = 6, 14
	honest := randLeaves(t, n)
	oldRoot := merkle.Root(honest[:m])
	for changed := 0; changed < m; changed++ {
		tampered := make([][]byte, n)
		copy(tampered, honest)
		tampered[changed] = append([]byte(nil), honest[changed]...)
		tampered[changed][0] ^= 0x01
		tamperedRoot := merkle.Root(tampered)

		proof, err := merkle.ConsistencyProof(tampered, m)
		if err != nil {
			t.Fatal(err)
		}
		if merkle.VerifyConsistency(m, n, oldRoot, tamperedRoot, proof) == nil {
			t.Errorf("rewrite of block %d not detected (proof from tampered tree)", changed)
		}
		// Replaying the honest proof against the tampered new root also fails.
		honestProof, err := merkle.ConsistencyProof(honest, m)
		if err != nil {
			t.Fatal(err)
		}
		if merkle.VerifyConsistency(m, n, oldRoot, tamperedRoot, honestProof) == nil {
			t.Errorf("rewrite of block %d not detected (honest proof replayed)", changed)
		}
	}
}

func TestProof_Errors_FR_MRK_02(t *testing.T) {
	leaves := randLeaves(t, 5)
	root := merkle.Root(leaves)

	for _, idx := range []int{-1, 5, 100} {
		if _, err := merkle.InclusionProof(leaves, idx); err == nil {
			t.Errorf("InclusionProof index %d: want error", idx)
		}
	}
	if _, err := merkle.InclusionProof(nil, 0); err == nil {
		t.Error("InclusionProof of empty tree: want error")
	}
	for _, old := range []int{0, -1, 6} {
		if _, err := merkle.ConsistencyProof(leaves, old); err == nil {
			t.Errorf("ConsistencyProof oldSize %d: want error", old)
		}
	}
	if err := merkle.VerifyInclusion(leaves[0], 0, 0, nil, root); err == nil {
		t.Error("VerifyInclusion with size 0: want error")
	}
	if err := merkle.VerifyInclusion(leaves[0], -1, 5, nil, root); err == nil {
		t.Error("VerifyInclusion with negative index: want error")
	}
	if err := merkle.VerifyInclusion(leaves[0], 5, 5, nil, root); err == nil {
		t.Error("VerifyInclusion with index >= size: want error")
	}
	if err := merkle.VerifyConsistency(0, 5, root, root, nil); err == nil {
		t.Error("VerifyConsistency with oldSize 0: want error")
	}
	if err := merkle.VerifyConsistency(6, 5, root, root, nil); err == nil {
		t.Error("VerifyConsistency with oldSize > newSize: want error")
	}
}

func TestProof_SingleLeafAndEqualSizes_FR_MRK_02(t *testing.T) {
	leaves := randLeaves(t, 1)
	root := merkle.Root(leaves)
	p, err := merkle.InclusionProof(leaves, 0)
	if err != nil || len(p) != 0 {
		t.Fatalf("single-leaf inclusion proof: %v, len %d", err, len(p))
	}
	if err := merkle.VerifyInclusion(leaves[0], 0, 1, p, root); err != nil {
		t.Errorf("single-leaf verify: %v", err)
	}
	cp, err := merkle.ConsistencyProof(leaves, 1)
	if err != nil || len(cp) != 0 {
		t.Fatalf("1->1 consistency proof: %v, len %d", err, len(cp))
	}
	if err := merkle.VerifyConsistency(1, 1, root, root, cp); err != nil {
		t.Errorf("1->1 verify: %v", err)
	}
}
