# ADR-021: Signatures are collected in an add-only table before the block is made
**Status:** Proposed 2026-12-22

## Context
- Some actions need two or three officers (FR-WF-09, FR-WF-18). Each works on his or her own computer.
- A block in the ledger is complete when it is made. It cannot get a signature later.
- `cms_app` has no right to change a row of `pending_actions`.

## Decision
- Each signature but the last is one new row in `pending_signatures`. The application may add and read rows, not change them.
- The last signature saves the block and removes the waiting action in one transaction. The signatures go with it.
- All signatures are given within 10 minutes of prepare (D-49). The limits on the signed time are not changed.

## Consequences
- No new right to change rows.
- Nothing is in the ledger until everyone has signed. A refusal or a time-out leaves only an audit log entry.
- The officers must arrange to sign at about the same time. `limit:` a longer wait needs a new limit on the signed time, on the main server and on the Auditor.
