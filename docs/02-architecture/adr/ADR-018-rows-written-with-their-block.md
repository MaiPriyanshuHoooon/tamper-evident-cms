# ADR-018: Working-copy rows are written in the same transaction as their block

**Status:** Accepted, 2026-12-15 (orchestrator; small, easy to undo).

## Context
SDS §3.3 and §3.4: the rule checks and the working-copy rows must agree with the ledger. If a block were saved first and its rows later, a crash between the two would leave the tables behind the ledger. Two people confirming the same change at once could also both pass a check made before the ledger lock.

## Decision
- `ledger.AppendChecked` runs a check function inside the append transaction, after the ledger lock and before the block is inserted. The check sees the block about to be saved, refuses it or writes the rows it changes. Block and rows commit together or not at all.
- Foreign keys from a working-copy row to its block (`users.last_block`) are checked at commit (`DEFERRABLE INITIALLY DEFERRED`, migration 0006), because the row is written just before the block.

## Consequences
- No partial saves; checks under the lock see every earlier block.
- All saves are in one queue (the single ledger lock), already accepted in SDS §3.3.
