# ADR-045: A hold for records lost at the end of the ledger ends by itself
**Status:** Proposed 2026-12-25 (decision D-74, approved by the user)

## Context
- After a restore of the main server from a backup, the Auditor holds the whole ledger. `put-back` brings the records back (ADR-043).
- Work then waited for two officers to sign, although every record was back.

## Decision
- **Which hold.** Only one that the Auditor placed when all it found was: records missing at the end of the main ledger, every other block equal to its copy, and the case, item and user rows as those blocks give them. The Auditor judges this from its own checks and stores it. Nothing the main server says counts.
- **When it ends.** The main ledger holds every block again with the first receipts, and a full check made since matches.
- **What stops it for good.** Any other difference found while it stands, a hold for another cause, a hold after a restore of the Auditor (FR-AUD-13), or an alert since then about a restored Auditor, a record saved while held, a refused block, a late block, a file, a report or a case. Then two signatures are needed, as before.
- **The record of the end** is a block `hold.ended`, signed with the Auditor server's key, like `hold.placed`. The main server cannot make one. The main server, the Auditor, `put-back` and `cms-verify` check that key.
- **The incident stays open.** Both officers still write and sign it. That release says that the hold had ended, and it lifts nothing on the main server, so it cannot lift a later hold.
- **Each restore is its own incident.**

## Consequences
- Somebody who removes the newest records by hand and puts them all back gets the same: work goes on. The alert and the open incident stay.
- Records that the Auditor never received are lost, as before. Work now goes on before anybody has looked for them.
- A comparison that reads a half-restored database finds another difference. So the restore is made under another name and renamed (installation guide, section 13).
- Alerts that a restore raises by itself (no comparison, database commands, audit log entries missing, clock) do not stop the end.

## Not chosen
- **The main server saying that it was restored.** Anybody who runs that server could say so.
- **A release with one signature.** It would look like a decision that an officer did not take.
