# ADR-046: The check of one case uses the running checks' rules and is not written down as a check

**Status:** Proposed 2026-12-25

## Context
The mockups have a page on which the Auditor verifies one case (F6.19). The system already checks the whole ledger every hour and compares the main database every 30 seconds. A release of a hold counts on a full check of the whole ledger.

## Decision
- The check of one case calls the same code as the running checks for each rule. It adds only the choice of the case and the Merkle proof of its blocks.
- A difference raises an alert and places a hold exactly as a running check does. A full check is then asked for.
- It is not stored in the table of checks. So it can never count as the check after a restore.
- The running watch does it, because the pages hold no connection to the main database.
- One runs at a time. Its result is kept in the memory of the program. That it was made, and how many differences it found, is in the audit log.

## Consequences
- No migration.
- The result is lost when the Auditor server is started again. Alerts, holds and the audit entry stay.
- The hourly full check waits while the case tables are compared.

## Alternatives rejected
- A second set of checking code for one case: two rules that can drift apart.
- Storing each result: a new table for something that the alerts and the audit log already record.
