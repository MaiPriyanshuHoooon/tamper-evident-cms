# ADR-056: The programs look at the add-only protection, not only at the records

**Status:** Proposed 2026-12-26.

## Context
- The add-only tables are protected twice: no account of the programs holds a right to change them, and a trigger refuses a change even by the owner.
- No program looked whether this was still so. A right given or a trigger switched off stayed unseen until a record was changed.

## Decision
- One function in `server/internal/db` (`Unprotected`) reads PostgreSQL's catalog. It reports every add-only table, from one list for each database, without:
  - an enabled trigger, with no condition, that calls `refuse_change` as the migrations write it, for UPDATE and DELETE and for TRUNCATE;
  - `cms_owner` as its owner;
  - no right of UPDATE, DELETE, TRUNCATE or TRIGGER for anyone but the owner, and none for an account of the programs by a role attribute or a membership.
- `cms-server` does not start when something is not there, and names the table. So does the Auditor server for its own database.
- The Auditor server looks at the main database with `cms_auditor_ro` at each comparison and full check. A finding is a difference of the table: an alert and a hold of the whole ledger, and a maintenance window is not closed.
- The restore drill looks at the triggers only, because it restores without owners and rights.

## Consequences
- A new add-only table is added to the list. A test compares the lists with the triggers of a freshly migrated database.
- The catalog can be read by every account, so no new right is given.
- Not looked at: what a PostgreSQL superuser sets for the sessions (`session_replication_role`). A superuser can do anything; the command log is the control.
- A right given and taken back between two comparisons is not seen by them. The command log is the control.
