# ADR-011: Holes found while writing the detailed design

**Status:** Accepted, 2026-12-11. Amends [ADR-006](ADR-006-ledger-is-master-copy.md), [ADR-007](ADR-007-admins-no-case-content.md), [ADR-009](ADR-009-incident-and-hold-release.md) and [ADR-010](ADR-010-twelve-steps-per-item.md).

## Context
Writing the SDS showed ten points that ADR-006 to ADR-010 left open or got wrong. The most serious: a person with full control of the main server can run commands under the **application's own** database account. The command log then shows nothing unusual, so the 60-second claim of ADR-006 did not hold.

## Decision
| # | Hole | Decision |
|---|---|---|
| 1 | A command run as the application's own account raises no live alert | **The Auditor compares the case tables and block codes with its own copy every 30 seconds.** It no longer depends on the log alone. The command log stays: it shows who and how |
| 2 | A difference may belong to no single case: a user record, or the newest block | The **whole ledger** is held: nothing is saved until it is released in the same way |
| 3 | Unplugging the Auditor let work continue on a held case | The main server keeps the last signed list of holds and goes on refusing those cases |
| 4 | The Auditor refuses a receipt for any block of a held case, but the hold, restore and release are themselves such blocks | These three are the only exceptions. Any other block of that case gets its receipt when the hold is released |
| 5 | One case's mismatch stopped the hourly checkpoint for every case | The Auditor signs a checkpoint over **its own copy** every hour, whatever the main server shows |
| 6 | A controlled server could show one thing and have the officer sign another | The signing program on the officer's own computer shows what is about to be signed, and asks for the DSC PIN each time |
| 7 | A revocation list that arrives later may show that a certificate was already withdrawn when it signed | An alert names every such block (P2) |
| 8 | The Auditor server's administrator was not defined | One named person from outside the laboratory's IT staff, with no account in the system. The disk and the backups are encrypted. Replacing the Auditor needs the Super Admin, the Lab Manager **and** this person |
| 9 | Every Database Admin sign-in raised an alert | A sign-in or an allowed upkeep command is shown as a **notice**. Anything refused, or from any other account, is an alert |
| 10 | No rule for changing the analyst after receipt, for keeping an item, or for uploaded files at return | Team Lead reassigns; both analysts sign, or the Team Lead gives the reason if the first is absent. The Lab Manager signs the reason for keeping an item. Uploaded files are not returned |

## Consequences
- A change is found within 60 seconds whichever account made it.
- **What remains:** a person with full control of the main server who also makes it give the Auditor false answers can hide a change for longer. What they cannot do is change the Auditor's copy, or forge a receipt or an officer's signature. The false record therefore fails the check of the court package.
- Point 2 means such a person could stop the laboratory's work. They could do that anyway by switching the server off.
- Comparing every 30 seconds reads every case row. `limit:` about 100,000 blocks; compare one digest for each case beyond that.
