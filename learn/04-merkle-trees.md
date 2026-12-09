# 04 Merkle trees and proofs

**Analogy:** a sports bracket of hashes. Pair up the block codes, hash each pair, pair up those results and keep going until one value is left: the **root**. Change any block, and every value on its path to the root changes.

**Technical (RFC 6962):**
```
                 root
           /            \
       h(AB)            h(CD)
       /   \            /   \
   leaf A leaf B    leaf C leaf D      leaf = SHA-256(0x00 ‖ block code)
                                       node = SHA-256(0x01 ‖ left ‖ right)
```
- **Pinpointing:** compare the two roots, then go into the child that differs, and repeat. The changed block is found in about log₂ n steps (17 for 100,000 blocks) instead of reading everything.
- **Inclusion proof:** to prove block C is in the tree, give leaf D and h(AB). The checker rebuilds the root from those few hashes.
- **Consistency proof:** a few hashes prove the tree of 1,000 blocks is the first 1,000 blocks of the tree of 1,100, i.e. history was only added to.
- The 0x00 and 0x01 prefixes stop a leaf being passed off as a node.

**In our system:**
- **Ledger tree:** all block codes, checked hourly by the Auditor and used for pinpointing.
- **Case tree:** one case's blocks. Its root plus the inclusion proofs go into the court package, so the court verifies one case without the rest of the ledger.
