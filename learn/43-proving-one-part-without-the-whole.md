# Proving one case without showing the ledger

- The ledger holds every case. A court may see one.
- A **Merkle tree** has one top value, the root, made from all the blocks.
- An **inclusion proof** is the few hashes that lead from one block to the root. About 17 hashes are enough among 100,000 blocks.
- Whoever has the block, the proof and a **signed** root can check that the block is in the ledger, and sees no other block.
- A proof does not show that nothing was left out. So the Auditor also signs **how many** blocks the case has, and the root of a small tree of that case alone.
- To make many proofs at once, keep the hash of each part of the tree and use it again. Hashing everything again for each proof is slow.
- Where: `server/internal/merkle/proof.go`, `server/internal/courtpkg/tree.go`.
