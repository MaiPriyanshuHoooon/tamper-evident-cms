# ADR-034: After a restore of the Auditor the lost blocks are sent again with their receipts
**Status:** Proposed 2026-12-23

## Context
- An Auditor restored from a backup lacks the newest blocks. The main server holds good receipts for them.
- The main server took a good receipt as proof of delivery, and sent nothing again. Every new block was then refused as not following. Under the whole-ledger hold (FR-AUD-13) nothing could be released.
- The Auditor's tables are add-only. The main server is not trusted.

## Decision
- **What the Auditor has:** the refusal of a block that is ahead of its copy names the number it waits for. The main server sends from that number again. Once a minute it also sends its newest block, so no new record is needed to start this.
- **The number is not signed.** It comes over TLS with the pinned certificate. A false number can only make blocks be sent again. An Auditor that has them answers with the receipts it gave.
- **Each block goes with its receipt.** A receipt signed by the Auditor's key proves what that block number held. A block that differs is refused and raises an alert. The same block is stored with the old receipt, unchanged, also during a hold.
- **Times and holds are not judged again** for a block with its receipt. Signatures, permission and state are (changed 2026-12-26, ADR-049): a stolen key that still counts makes such a receipt too, and the receipt alone must not bring in a user, a certificate or a key.
- **A forgotten `restored` command:** a receipt of its own for a block that the Auditor lacks holds the whole ledger, as the command does. A comparison does so at the second look; a lost block that is sent again does so at once.
- **Blocks without a receipt** are new to the Auditor: all checks apply, and the hold keeps them without a receipt until the release.

## Other choices not taken
- A signed statement of the newest number: more code, and nothing is decided on the number.
- New receipts for the lost blocks: two receipts for one block, and old blocks marked late although they were on time.
- No receipt until the release: the main server has receipts for these blocks and would not send them again after the release.

## Consequences
- One block number has one receipt on both servers, so the court package and `cms-verify` are unchanged.
- The Auditor raises one `refused` alert for the first block that was ahead.
- The same signing key must be put back after a restore.
- A block whose receipt was removed on the main server is judged as new. The comparison of receipts and the checkpoint on removable media are what shows a change then.
- The audit log entries sent after the backup are not covered: the main server no longer has them.
- A release of the whole ledger is not prepared while the last comparison found a receipt for a record that the Auditor still lacks. The number of records in a release is that of the newest signed check.
