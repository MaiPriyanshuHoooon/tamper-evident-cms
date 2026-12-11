# 05 Auditor server and checkpoints

**Analogy:** an inspector in another building who gets a full photocopy of each register page as it is made, stamps a receipt for it, watches the strong-room door log as it is written, and every hour checks the register against the copies.

**Technical:**
- The main server sends each **whole block** to the Auditor, which stores it and returns a signed **receipt**. Nothing is released or exported without receipts.
- The database's command log streams to the Auditor. A command that is not from a service account raises an alert within 60 seconds and starts a check.
- Every hour the Auditor recalculates the chain, the Merkle root and every new signature, compares the case tables with the ledger, and compares all with its own copy.
- **Match:** it signs a **checkpoint** (size, root, time) with its own key.
- **Mismatch:** it pinpoints the block and record, alerts the Lab Manager and the Auditor, and **holds** the case. The hold lives on the Auditor, so flipping a flag in the main database does not lift it.

**Why separate:** whoever controls the main server could rewrite the ledger and recompute every hash. They can't reach the Auditor's copy, because the Auditor has its own machine, administrator and credentials. Because it holds whole blocks, it can also restore the original (ADR-006, ADR-009).

**Limit:** if the Auditor's administrator colludes with a system administrator, the checks can be defeated. The upgrade, if ever needed, is to carry a checkpoint by hand to an outside timestamping service.
