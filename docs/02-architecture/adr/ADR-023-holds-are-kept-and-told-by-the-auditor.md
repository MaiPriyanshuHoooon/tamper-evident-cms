# ADR-023: A hold is kept on the Auditor and reaches the main server in its signed answers
**Status:** Proposed 2026-12-23

## Context
- A person with full control of the main server can change any table there (FR-ALR-03).
- The main server asks the Auditor about a case before it saves a step.
- The Auditor does not connect to the main server except to read its database.

## Decision
- The hold is a row in the Auditor's database only. No flag on the main server lifts it.
- The holds ride in the Auditor's signed answer about the case, so a step needs no second call.
- The main server stores each changed signed answer. It decides when the Auditor cannot be reached. It has no age limit.
- The Auditor does not push blocks. The main server fetches `hold.placed`, `incident.restored` and `hold.released` and saves them.
- `hold.placed` is signed with the Auditor server's key, because no officer takes that action. It is saved after the restore.
- The main server checks that signature when it saves the block. The Auditor checks it again in check 4 and in every full check.

## Consequences
- A step that made no call before now makes one short call.
- While the Auditor is away, a step waits up to 5 seconds, then the stored list decides.
- A hold placed while the two servers cannot reach each other is not known on the main server. No release or download goes out then, because they need receipts.
- Losing the Auditor server's key stops new hold blocks until a new key is set on both servers.
