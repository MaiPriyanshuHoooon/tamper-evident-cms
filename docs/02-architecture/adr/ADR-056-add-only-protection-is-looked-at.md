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
- It also reports, in the whole database, what could undo the protection without touching those (finding E2 of the security audit of the whole system). The rule is that only what a migration or `bootstrap` makes may be there:
  - a table that is not an ordinary table, has a child or a parent, a rule, row-level security or a policy (the one policy of the Auditor's own sign-ins is known);
  - a view, materialized view, foreign or partitioned table;
  - a trigger that is not one of the migrations', and the numbering of audit events switched off;
  - a column default that is not a constant;
  - a function that is not exactly one of the two of the migrations (name, body, language, owner, settings, and whether it runs as its owner), in any schema; a function of PostgreSQL's own schemas that runs as its owner;
  - an event trigger, an extension other than `plpgsql`, an operator or a cast added later;
  - a setting of the database or of an account that sets `search_path`, `role` or `session_replication_role`, and a schema named `cms_…`.
- A new function or trigger of a migration is added to this check, as a new add-only table is added to the list.
- `cms-server` does not start when something is not there, and names the table. So does the Auditor server for its own database.
- The Auditor server looks at the main database with `cms_auditor_ro` at each comparison and full check. A finding is a difference of the table: an alert and a hold of the whole ledger, and a maintenance window is not closed.
- The restore drill looks at everything but owners and rights, because it restores without them.

## Consequences
- A new add-only table is added to the list. A test compares the lists with the triggers of a freshly migrated database.
- The catalog can be read by every account, so no new right is given.
- Not looked at: what a PostgreSQL superuser changes inside the server (`session_replication_role` for all sessions, a function replaced in `pg_catalog`, the triggers of a reference switched off). A superuser can do anything; the command log is the control.
- Not looked at either: an index, a constraint, a column or its type changed by the owner, a domain, a publication, and a right to add or read rows. The comparison of rows and the command log are the controls.
- An extension that the laboratory wants (for example for monitoring) raises an alert and stops the server. It needs a change of the program.
- A right given and taken back between two comparisons is not seen by them. The command log is the control.
