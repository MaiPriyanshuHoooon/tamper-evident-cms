# ADR-022: Audit entries are numbered from one counter row
**Status:** Proposed 2026-12-23

## Context
- The audit log is made on the main server and kept on the Auditor server (FR-LOG-01).
- The Auditor must notice an entry that was removed while it waited to be sent.
- A database's own counter leaves gaps when a change is undone, and can save a later number before an earlier one.

## Decision
- The database gives each entry its number from the one row of `audit_numbering`, in the transaction that queues the entry. `cms_app` cannot set or change the number.
- The Auditor raises an alert for a missing number and for a number used twice with other content.

## Consequences
- Numbers have no gaps, and entries are saved in the order of their numbers.
- Entries are written one at a time. Measured with 20 officers writing without a pause on a 4-core machine with fsync on: median 3 ms and 99th percentile 26 ms for one entry, against 1 ms and 3 ms without numbers.
- A main server in wrong hands can still leave out an entry before it gets a number.
- It can also queue a false entry: the account of the application (`cms_app`) writes the queue, and the database gives such an entry its number like any other. The Auditor keeps and checks what it receives. It cannot tell whether an entry is true.
