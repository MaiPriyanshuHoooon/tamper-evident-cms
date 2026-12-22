# 11 Signed receipts

**Analogy:** you post a registered letter and get a stamped slip. Later nobody can say the letter was never sent, or that it said something else.

**Technical:**
- When a block is saved, the main server sends the whole block to the Auditor.
- The Auditor first checks the block against its own copy: the chain, the signer, the action and the state of the case. A block that fails is refused and not stored.
- A block that only fails the time check is stored, and its receipt says "late". Its signature has still been checked.
- The Auditor stores it and answers with a **receipt**: a signature over the block code and the time it arrived.
- The Auditor refuses a receipt for any block of a case on hold.
- Each case's blocks are numbered 1, 2, 3…, and the Auditor signs the count, so a missing block is visible.

**In our system:**
- A report or court package is released or exported only when every block of the case has a receipt.
- If a block waits more than 5 minutes for its receipt, an alert is raised.
- If the Auditor cannot be reached, ordinary steps continue but nothing leaves the laboratory.
- The receipt and the signed count go into the court package (P2).
