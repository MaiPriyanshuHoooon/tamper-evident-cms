# ADR-051: A broken seal is recorded in the receipt and waits for the Lab Manager

**Status:** Proposed 2026-12-25

## Context
A seal with the right number can be broken when the analyst receives the item. The analyst has the item in hand, so the handover happened and must be recorded. Whether it may be examined is not for the analyst alone to decide (D-77).

## Decision
- The receipt `items.received` records it: seal not intact, a note and at least one photograph, under the analyst's one signature.
- The item gets the state `seal_broken`. No other step on it is in order.
- The Lab Manager signs, with a reason, either `item.seal_accepted` (work goes on) or `item.not_examined` (the item goes back, as after a wrong seal).
- Who recorded the broken seal cannot decide on it.

## Consequences
- No migration.
- A receipt that records a broken seal without a note and a photograph is refused, also by the Auditor. Nothing is in use yet, so no stored record is affected.
- Ledgers from versions before 1.0 are not supported, and from the first real ledger on, a new stricter rule needs a mark in the record or a starting point.

## Alternatives rejected
- Recording it as a mismatch: a mismatch means the handover is refused, and no decision could let work go on.
- A second block by the analyst for the note and photograph: two records for one act.
