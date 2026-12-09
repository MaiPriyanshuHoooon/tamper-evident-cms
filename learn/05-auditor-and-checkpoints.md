# 05 Auditor server and checkpoints

**Analogy:** an inspector in another building who gets a copy of each register stamp as it is made, and every hour checks the register against those copies.

**Technical:**
- The main server pushes each new block code to the Auditor.
- Every hour the Auditor recalculates the chain, the Merkle root and the consistency proof from the main database (read-only), and compares them with its own copy.
- **Match:** the Auditor signs a **checkpoint** (size, root, time) with its own key.
- **Mismatch:** it pinpoints the block, alerts the Lab Manager and the Auditor, and puts the case on hold.

**Why separate:** whoever controls the main server could rewrite the ledger and recompute every hash. They can't reach the Auditor's copy, because the Auditor has its own machine, administrator and credentials.

**Limit:** if the Auditor's administrator colludes with a system administrator, the check can be defeated. The upgrade, if ever needed, is to send checkpoints to an outside timestamp authority.
