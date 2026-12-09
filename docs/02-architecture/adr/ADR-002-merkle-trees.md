# ADR-002: Merkle trees over the ledger and per case

**Status:** Accepted, 2026-12-09

## Context
With a hash chain alone, finding *which* block changed means reading the whole ledger. A court that needs to check one case would also need the whole ledger, which is slow and reveals other cases.

## Decision
- **Ledger tree:** every block code is a leaf of one Merkle tree, using RFC 6962 hashing:
  - leaf = SHA-256(0x00 ‖ code)
  - node = SHA-256(0x01 ‖ left ‖ right)
- **Hourly checkpoint:** the Auditor signs (tree size, root) every hour and keeps every checkpoint.
- **Pinpointing:** on a mismatch, the Auditor compares node hashes from the root down, which finds the changed block in ⌈log₂ n⌉ steps.
- **Consistency proof:** each new checkpoint is checked to extend the previous one, i.e. history is only added to.
- **Case tree:** each case's block codes form a separate small tree.
  - The court package carries the case root, every case block and an **inclusion proof** of each block in a signed checkpoint.

## Consequences
- The offline verifier checks one case without the rest of the ledger.
- Extra storage: about 2 × 32 bytes per block. For 100,000 blocks a year that is about 6 MB.
- The hash chain stays: chain plus tree, each catching what the other localises.
- The Merkle code must be tested against RFC 6962 test vectors.
