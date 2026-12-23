# ADR-020: A case is checked by writing its rows again into temporary tables
**Status:** Proposed 2026-12-22

## Context
- Opening a case must show that its table rows equal what its blocks give (FR-AUD-05).
- The Auditor already has one function that writes the expected rows from blocks.
- A second way of working out the rows could disagree with it.

## Decision
- `cms-server` uses the same function. It writes into temporary tables with the form of `cases`, `case_files` and `items`, and compares both ways. The transaction is rolled back. Before the tables are made, the transaction puts `pg_temp` first in its search path with one fixed statement, which the Auditor looks for in the command log (SDS §5.1, §6).
- The same comparison is made before an action is saved, under the ledger lock, inside a savepoint that is rolled back (SDS §3.3). The action's own transaction is committed afterwards, so the temporary tables must be undone first: a prepared statement would otherwise keep writing to `public` behind a temporary table of the same name.
- `bootstrap` grants `cms_app` the right to make temporary tables in the database.

## Consequences
- One rule for the rows, in one place.
- `cms_app` has one right more. It still cannot make a permanent table, and cannot change the ledger.
- An action of 100 blocks takes about 10 to 40 ms longer (measured on a shared 4-core machine).
- Each opening and each action makes and drops three tables. `limit:` under heavy use this grows the database's own catalogue; the upgrade is to compare in the program instead.
- An installation made before this runs `bootstrap` again.
