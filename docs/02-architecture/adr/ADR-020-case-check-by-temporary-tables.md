# ADR-020: A case is checked by writing its rows again into temporary tables
**Status:** Proposed 2026-12-22

## Context
- Opening a case must show that its table rows equal what its blocks give (FR-AUD-05).
- The Auditor already has one function that writes the expected rows from blocks.
- A second way of working out the rows could disagree with it.

## Decision
- `cms-server` uses the same function. It writes into temporary tables with the form of `cases`, `case_files` and `items`, and compares both ways. The transaction is rolled back.
- `bootstrap` grants `cms_app` the right to make temporary tables in the database.

## Consequences
- One rule for the rows, in one place.
- `cms_app` has one right more. It still cannot make a permanent table, and cannot change the ledger.
- Each opening makes and drops three tables. `limit:` under heavy use this grows the database's own catalogue; the upgrade is to compare in the program instead.
- An installation made before this runs `bootstrap` again.
